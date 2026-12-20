package operations

// The pages' connections, protocol webapps.operations.v1. Each message is a
// JSON line of at most 8 KiB, a newline, and a body of at most 1 MiB that
// passes through unread: a call's MCP request, its answer, a state event or
// stream bytes.
//
// The page's first line is hello, with its token and, to resume, its session
// and how many numbered messages it got. The host answers welcome, with the
// session and how many it got. Every other message but ack is numbered with
// n, from 1 in each direction. Each side keeps what it sent until the other
// acknowledges it, so a connection that comes back within the grace resumes
// where it was; a session that is away longer ends, and its calls are lost.
//
// A page says which of its app's operations it holds (serve, the whole
// list). A call to one is offered to the page that said so last; a page
// that doesn't take it within 5 seconds is passed over. Calls a page makes
// go through indre's local broker with its grant (x/local, x/call), and so
// do the app's state events it follows.

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/matapao/indre/x/call"
	"github.com/matapao/indre/x/local"

	"github.com/matapao/ytre/internal/jsonutil"
)

// Protocol is the WebSocket subprotocol of a page's connection.
const Protocol = "webapps.operations.v1"

var (
	appName         = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`) // an app's ID, as the shell gives it
	callID          = regexp.MustCompile(`^p[A-Za-z0-9_-]{1,63}$`)    // the page's own calls; the host's start with h
	protocolVersion = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
)

// MaxMessage is the largest message either way: a line and a body.
const MaxMessage = maxHead + 1 + maxBody

const (
	maxHead     = 8 << 10
	maxBody     = 1 << 20
	maxKept     = 1024      // numbered messages waiting to be acknowledged
	maxKeptSize = 16 << 20  // and their bytes
	maxAllKept  = 256 << 20 // and those of every session together
	chunk       = 64 << 10  // stream bytes in one message
	window      = 256 << 10
	maxSessions = 256
	appSessions = 64
	maxPageOps  = 64 // calls a page has waiting for it at once
	maxDeadline = int64(time.Hour / time.Millisecond)
)

// The times a session lives by.
const (
	ackWait   = 250 * time.Millisecond
	keepAlive = 25 * time.Second
	writeWait = 10 * time.Second
)

// Conn is a page's connection: a WebSocket, or a stream (internal/stream).
type Conn interface {
	Read(context.Context) (websocket.MessageType, []byte, error)
	Write(context.Context, websocket.MessageType, []byte) error
	Ping(context.Context) error
	Close(websocket.StatusCode, string) error
	CloseNow() error
}

// Identity is who a page is, as the server found from its token.
type Identity struct {
	App     string      // the app whose page it is
	From    string      // its stamp on what it sends
	Key     string      // the same for every connection of the same page's identity: a session resumes only under it
	Current func() bool // whether it may still be used; nil for always
}

func (id Identity) current() bool { return id.Current == nil || id.Current() }

// Pages serves the pages' connections to their app's operations.
type Pages struct {
	broker *local.Broker
	state  func(app string) []byte
	mu     sync.Mutex
	apps   map[string]*appOps
	byID   map[string]*session
	closed bool
	port   *call.Port    // publishes state events
	kept   atomic.Int64  // bytes every session keeps until acknowledged
	serves atomic.Uint64 // counts serve messages, so the latest holder goes first

	grace    time.Duration // a session away this long ends
	takeWait time.Duration // a page that doesn't take an offer is passed over
}

type appOps struct {
	id       string
	ops      map[string]*Operation
	declared []byte // the tools, as the pages get them
	port     *call.Port
	held     map[string]func() // what stops answering each operation
	sessions int
}

// New serves pages on b. state is the app's current state event, which a
// page that follows gets first.
func New(b *local.Broker, state func(app string) []byte) (*Pages, error) {
	port, err := call.Open(b, call.Grant{From: "host", Publish: []string{"webapps.state.*"}})
	if err != nil {
		return nil, err
	}
	return &Pages{broker: b, state: state, apps: map[string]*appOps{}, byID: map[string]*session{}, port: port,
		grace: 60 * time.Second, takeWait: 5 * time.Second}, nil
}

// Close ends every session.
func (p *Pages) Close() {
	p.mu.Lock()
	p.closed = true
	sessions := slices.Collect(maps.Values(p.byID))
	p.mu.Unlock()
	for _, s := range sessions {
		s.end()
	}
	p.mu.Lock()
	apps := p.apps
	p.apps = map[string]*appOps{}
	p.mu.Unlock()
	for _, a := range apps {
		a.port.Close()
	}
	p.port.Close()
}

// Declare sets app's operations, as its app.json declares them now. Pages
// open to it get the new list, and an operation that is gone is no longer
// answered.
func (p *Pages) Declare(app string, ops []Operation) error {
	declared := []json.RawMessage{}
	byName := map[string]*Operation{}
	for i := range ops {
		byName[ops[i].Name] = &ops[i]
		declared = append(declared, ops[i].Tool(app))
	}
	b, _ := json.Marshal(declared)
	p.mu.Lock()
	a, err := p.appLocked(app)
	if err != nil {
		p.mu.Unlock()
		return err
	}
	a.ops, a.declared = byName, b
	var open []*session
	for _, s := range p.byID {
		if s.who.App == app {
			open = append(open, s)
		}
	}
	p.mu.Unlock()
	p.reconcile(app)
	for _, s := range open {
		s.send(head{Op: "declared"}, b)
	}
	return nil
}

func (p *Pages) appLocked(app string) (*appOps, error) {
	if a := p.apps[app]; a != nil {
		return a, nil
	}
	if p.closed {
		return nil, call.ErrClosed
	}
	port, err := call.Open(p.broker, call.Grant{From: "host", Subscribe: []string{"webapps.op." + app + ".*"}})
	if err != nil {
		return nil, err
	}
	a := &appOps{id: app, ops: map[string]*Operation{}, declared: []byte("[]"), port: port, held: map[string]func(){}}
	p.apps[app] = a
	return a, nil
}

// Forget ends the sessions of app, and its operations, as it is removed or
// replaced.
func (p *Pages) Forget(app string) {
	p.mu.Lock()
	a := p.apps[app]
	delete(p.apps, app)
	var open []*session
	for _, s := range p.byID {
		if s.who.App == app {
			open = append(open, s)
		}
	}
	p.mu.Unlock()
	for _, s := range open {
		s.end()
	}
	if a != nil {
		a.port.Close()
	}
}

// Changed publishes app's state event: the bytes of a CloudEvent.
func (p *Pages) Changed(app string, event []byte) {
	_ = p.port.Publish(call.Message{Name: "webapps.state." + app, Body: event})
}

// head is a message's JSON line.
type head struct {
	N        uint64   `json:"n,omitempty"`
	Op       string   `json:"op"`
	ID       string   `json:"id,omitempty"`
	Name     string   `json:"name,omitempty"`
	Names    []string `json:"names,omitempty"`
	Code     string   `json:"code,omitempty"`
	Text     string   `json:"text,omitempty"`
	From     string   `json:"from,omitempty"`
	Deadline int64    `json:"deadline,omitempty"` // milliseconds left
	Version  string   `json:"version,omitempty"`
	Streams  []string `json:"streams,omitempty"`
	Stream   string   `json:"stream,omitempty"`
	Bytes    int64    `json:"bytes,omitempty"` // stream bytes read so far
	Got      *uint64  `json:"got,omitempty"`
	Session  string   `json:"session,omitempty"`
	Token    string   `json:"token,omitempty"`
}

func encode(h head, body []byte) []byte {
	line, _ := json.Marshal(h)
	return append(append(line, '\n'), body...)
}

func decode(b []byte) (head, []byte, error) {
	line, body, ok := bytes.Cut(b, []byte{'\n'})
	var h head
	if !ok || len(line) > maxHead || len(body) > maxBody || jsonutil.DecodeCommand(line, &h) != nil {
		return h, nil, errors.New("invalid message")
	}
	return h, body, nil
}

type kept struct {
	n uint64
	b []byte
}

// session is one page's, across its connections.
type session struct {
	p    *Pages
	id   string
	who  Identity
	port *call.Port

	mu       sync.Mutex
	wake     chan struct{}
	conn     Conn
	gen      int // which connection is current
	lost     *time.Timer
	sent     uint64 // numbered messages made
	got      uint64 // numbered messages received
	acked    uint64 // what the page has acknowledged
	ackedOut uint64 // the last acknowledgment sent
	out      []kept // sent and not acknowledged
	outSize  int
	written  int // of out, on the current connection
	control  [][]byte
	ackTimer *time.Timer
	serving  []string
	servedAt uint64 // when the page last said what it serves
	follow   func()
	calls    map[string]*pageCall // calls the page made
	offers   map[string]*offer    // calls offered to the page
	streams  map[string]*inbound  // what the page streams, by call id and stream
	credit   map[string]*outbound // what is streamed to it
	nextID   uint64
	done     chan struct{}
	ended    bool
}

type pageCall struct{ cancel context.CancelFunc }

type offer struct {
	took   chan struct{}
	answer chan []byte
}

// Serve runs a page's connection until it ends. verify finds who a token is.
func (p *Pages) Serve(ctx context.Context, c Conn, verify func(token string) (Identity, bool)) {
	defer func() { _ = c.CloseNow() }()
	hctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	typ, b, err := c.Read(hctx)
	cancel()
	if err != nil || typ != websocket.MessageBinary {
		return
	}
	h, _, err := decode(b)
	if err != nil || h.Op != "hello" {
		_ = c.Close(websocket.StatusPolicyViolation, "hello first")
		return
	}
	who, ok := verify(h.Token)
	if !ok || !who.current() {
		_ = c.Close(websocket.StatusPolicyViolation, "not allowed")
		return
	}
	s, err := p.session(h.Session, who)
	if err != nil {
		_ = c.Close(websocket.StatusTryAgainLater, err.Error())
		return
	}
	resumed := h.Session != "" && h.Session == s.id
	var peerGot uint64
	if resumed && h.Got != nil {
		peerGot = *h.Got
	}
	gen, ok := s.attach(c, peerGot)
	if !ok {
		_ = c.Close(websocket.StatusPolicyViolation, "out of step")
		return
	}
	if !resumed {
		s.send(head{Op: "declared"}, p.declared(who.App))
	}
	ctx, stop := context.WithCancel(context.WithoutCancel(ctx))
	defer stop()
	go s.writer(ctx, c, gen)
	s.reader(ctx, c)
	s.detach(gen)
}

func (p *Pages) declared(app string) []byte {
	p.mu.Lock()
	defer p.mu.Unlock()
	if a := p.apps[app]; a != nil {
		return a.declared
	}
	return []byte("[]")
}

func newSecret() string { return rand.Text() }

// session is the one id names, when it is who's; else a new one.
func (p *Pages) session(id string, who Identity) (*session, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if s := p.byID[id]; s != nil && id != "" && subtle.ConstantTimeCompare([]byte(s.who.Key), []byte(who.Key)) == 1 && s.who.App == who.App {
		return s, nil
	}
	a, err := p.appLocked(who.App)
	if err != nil {
		return nil, err
	}
	if len(p.byID) >= maxSessions || a.sessions >= appSessions {
		return nil, errors.New("too many connections")
	}
	port, err := call.Open(p.broker, call.Grant{From: who.From,
		Publish:   []string{"webapps.op." + who.App + ".*"},
		Subscribe: []string{"webapps.state." + who.App}})
	if err != nil {
		return nil, err
	}
	s := &session{p: p, id: newSecret(), who: who, port: port, wake: make(chan struct{}, 1), calls: map[string]*pageCall{},
		offers: map[string]*offer{}, streams: map[string]*inbound{}, credit: map[string]*outbound{}, done: make(chan struct{})}
	p.byID[s.id] = s
	a.sessions++
	return s, nil
}

// attach makes c the session's connection. The page got peerGot of its
// numbered messages; the rest are sent again.
func (s *session) attach(c Conn, peerGot uint64) (int, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended || peerGot > s.sent || peerGot < s.acked {
		return 0, false
	}
	if old := s.conn; old != nil {
		go func() { _ = old.Close(4001, "connected again") }()
	}
	if s.lost != nil {
		s.lost.Stop()
	}
	s.ackLocked(peerGot)
	s.conn, s.written = c, 0
	s.gen++
	got := s.got
	s.ackedOut = got
	s.control = [][]byte{encode(head{Op: "welcome", Session: s.id, Got: &got}, nil)}
	s.ringLocked()
	return s.gen, true
}

// detach: connection gen ended. The session waits for the page to come back.
func (s *session) detach(gen int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gen != gen || s.ended {
		return
	}
	s.conn = nil
	s.lost = time.AfterFunc(s.p.grace, s.end)
}

func (s *session) ringLocked() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *session) ackLocked(n uint64) {
	drop, freed := 0, 0
	for drop < len(s.out) && s.out[drop].n <= n {
		freed += len(s.out[drop].b)
		drop++
	}
	s.outSize -= freed
	s.out = s.out[drop:]
	s.written = max(0, s.written-drop)
	s.p.kept.Add(-int64(freed))
	s.acked = max(s.acked, n)
}

// send queues a numbered message. A page that leaves too much unacknowledged
// ends its session.
func (s *session) send(h head, body []byte) {
	s.mu.Lock()
	if s.ended {
		s.mu.Unlock()
		return
	}
	s.sent++
	h.N = s.sent
	b := encode(h, body)
	s.out = append(s.out, kept{n: h.N, b: b})
	s.outSize += len(b)
	all := s.p.kept.Add(int64(len(b)))
	over := len(s.out) > maxKept || s.outSize > maxKeptSize || all > maxAllKept
	s.ringLocked()
	s.mu.Unlock()
	if over {
		s.end()
	}
}

func (s *session) writer(ctx context.Context, c Conn, gen int) {
	ping := time.NewTicker(keepAlive)
	defer ping.Stop()
	for {
		s.mu.Lock()
		if s.gen != gen || s.ended {
			s.mu.Unlock()
			return
		}
		var next []byte
		if len(s.control) > 0 {
			next, s.control = s.control[0], s.control[1:]
		} else if s.written < len(s.out) {
			next = s.out[s.written].b
			s.written++
		}
		s.mu.Unlock()
		if next != nil {
			wctx, cancel := context.WithTimeout(ctx, writeWait)
			err := c.Write(wctx, websocket.MessageBinary, next)
			cancel()
			if err != nil {
				_ = c.CloseNow()
				return
			}
			continue
		}
		select {
		case <-s.wake:
		case <-ping.C:
			pctx, cancel := context.WithTimeout(ctx, writeWait)
			err := c.Ping(pctx)
			cancel()
			if err != nil {
				_ = c.CloseNow()
				return
			}
		case <-ctx.Done():
			return
		case <-s.done:
			_ = c.Close(websocket.StatusNormalClosure, "session ended")
			return
		}
	}
}

func (s *session) reader(ctx context.Context, c Conn) {
	for {
		typ, b, err := c.Read(ctx)
		if err != nil {
			return
		}
		h, body, err := decode(b)
		if err != nil || typ != websocket.MessageBinary {
			_ = c.Close(websocket.StatusPolicyViolation, "invalid message")
			return
		}
		if h.Op == "ack" {
			if h.Got == nil || !s.peerAck(*h.Got) {
				_ = c.Close(websocket.StatusPolicyViolation, "out of step")
				return
			}
			continue
		}
		s.mu.Lock()
		switch {
		case h.N <= s.got:
			s.mu.Unlock()
			continue // sent again across a reconnect
		case h.N != s.got+1:
			s.mu.Unlock()
			_ = c.Close(websocket.StatusPolicyViolation, "out of step")
			return
		}
		s.got++
		s.scheduleAckLocked()
		s.mu.Unlock()
		if !s.who.current() {
			s.end()
			return
		}
		if !s.handle(h, body) { //nolint:contextcheck // a page's calls belong to its session, which outlives this connection
			_ = c.Close(websocket.StatusPolicyViolation, "invalid "+h.Op)
			return
		}
	}
}

func (s *session) peerAck(n uint64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if n > s.sent || n < s.acked {
		return false
	}
	s.ackLocked(n)
	return true
}

func (s *session) scheduleAckLocked() {
	if s.got-s.ackedOut >= 32 {
		s.ackNowLocked()
		return
	}
	if s.ackTimer == nil {
		s.ackTimer = time.AfterFunc(ackWait, func() {
			s.mu.Lock()
			s.ackNowLocked()
			s.mu.Unlock()
		})
	}
}

func (s *session) ackNowLocked() {
	if s.ackTimer != nil {
		s.ackTimer.Stop()
		s.ackTimer = nil
	}
	if s.got == s.ackedOut || s.conn == nil {
		return
	}
	got := s.got
	s.ackedOut = got
	s.control = append(s.control, encode(head{Op: "ack", Got: &got}, nil))
	s.ringLocked()
}

// end ends the session: its calls are cancelled or lost, and it holds
// nothing.
func (s *session) end() {
	s.mu.Lock()
	if s.ended {
		s.mu.Unlock()
		return
	}
	s.ended = true
	close(s.done)
	if s.lost != nil {
		s.lost.Stop()
	}
	if s.follow != nil {
		s.follow()
	}
	for _, c := range s.calls {
		c.cancel()
	}
	for _, in := range s.streams {
		in.fail(errors.New("the page went away"))
	}
	for _, o := range s.credit {
		o.fail()
	}
	s.serving = nil
	s.p.kept.Add(-int64(s.outSize))
	s.out, s.outSize = nil, 0
	conn := s.conn
	s.mu.Unlock()
	if conn != nil {
		_ = conn.Close(websocket.StatusNormalClosure, "session ended")
	}
	s.p.mu.Lock()
	delete(s.p.byID, s.id)
	if a := s.p.apps[s.who.App]; a != nil {
		a.sessions--
	}
	s.p.mu.Unlock()
	s.p.reconcile(s.who.App)
	s.port.Close()
}

// handle carries out one numbered message from the page.
func (s *session) handle(h head, body []byte) bool {
	switch h.Op {
	case "serve":
		if len(h.Names) > MaxOperations || slices.ContainsFunc(h.Names, func(n string) bool { return !operationName.MatchString(n) }) {
			return false
		}
		s.mu.Lock()
		s.serving = slices.Clone(h.Names)
		s.servedAt = s.p.serves.Add(1)
		s.mu.Unlock()
		// Once the page hears which it serves, calls to them reach it.
		s.p.reconcile(s.who.App)
		s.send(head{Op: "serving", Names: s.served()}, nil)
	case "follow":
		s.startFollowing()
	case "call":
		return s.pageCalls(h, body)
	case "cancel":
		s.mu.Lock()
		if c := s.calls[h.ID]; c != nil {
			c.cancel()
		}
		s.mu.Unlock()
	case "take", "result":
		s.mu.Lock()
		o := s.offers[h.ID]
		s.mu.Unlock()
		if o == nil {
			return true // withdrawn, or already over
		}
		if h.Op == "take" {
			select {
			case o.took <- struct{}{}:
			default:
			}
		} else {
			select {
			case o.answer <- body:
			default:
			}
		}
	case "data", "end":
		s.mu.Lock()
		in := s.streams[h.ID+"."+h.Stream]
		s.mu.Unlock()
		if in == nil {
			return true
		}
		if h.Op == "end" {
			in.finish(h.Text)
		} else if !in.put(body) {
			return false
		}
	case "read":
		s.mu.Lock()
		o := s.credit[h.ID+"."+h.Stream]
		s.mu.Unlock()
		if o != nil {
			o.read(h.Bytes)
		}
	default:
		return false
	}
	return true
}

func (s *session) startFollowing() {
	s.mu.Lock()
	if s.follow != nil || s.ended {
		s.mu.Unlock()
		return
	}
	s.follow = func() {}
	s.mu.Unlock()
	stop, err := s.port.Follow("webapps.state."+s.who.App, func(m call.Message, err error) {
		if errors.Is(err, call.ErrMissed) {
			if st := s.p.state(s.who.App); st != nil {
				s.send(head{Op: "state"}, st)
			}
			return
		}
		s.send(head{Op: "state"}, m.Body)
	})
	if err == nil {
		s.mu.Lock()
		s.follow = stop
		s.mu.Unlock()
	}
	if st := s.p.state(s.who.App); st != nil {
		s.send(head{Op: "state"}, st)
	}
}

// reconcile makes app's port answer exactly the operations some open page
// holds.
func (p *Pages) reconcile(app string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	a := p.apps[app]
	if a == nil {
		return
	}
	held := map[string]bool{}
	for _, other := range p.byID {
		if other.who.App != a.id {
			continue
		}
		other.mu.Lock()
		for _, n := range other.serving {
			if a.ops[n] != nil {
				held[n] = true
			}
		}
		other.mu.Unlock()
	}
	for n, stop := range a.held {
		if !held[n] {
			stop()
			delete(a.held, n)
		}
	}
	for n := range held {
		if a.held[n] != nil {
			continue
		}
		name := n
		stop, err := a.port.Serve("webapps.op."+a.id+"."+name, a.id, func(ctx context.Context, r *call.Request) (call.Message, error) {
			return p.offer(ctx, a.id, name, r)
		})
		if err == nil {
			a.held[name] = stop
		}
	}
}

// served is what the session holds of what its app's port answers.
func (s *session) served() []string {
	s.p.mu.Lock()
	defer s.p.mu.Unlock()
	a := s.p.apps[s.who.App]
	s.mu.Lock()
	defer s.mu.Unlock()
	if a == nil {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(s.serving), func(n string) bool { return a.held[n] == nil })
}

// holders are the sessions that hold app's operation, the one that said so
// last first, and those that are away after those that aren't.
func (p *Pages) holders(app, name string) []*session {
	p.mu.Lock()
	defer p.mu.Unlock()
	type held struct {
		s    *session
		away bool
		at   uint64
	}
	var list []held
	for _, s := range p.byID {
		if s.who.App != app {
			continue
		}
		s.mu.Lock()
		if slices.Contains(s.serving, name) && !s.ended {
			list = append(list, held{s, s.conn == nil, s.servedAt})
		}
		s.mu.Unlock()
	}
	slices.SortFunc(list, func(a, b held) int {
		if a.away != b.away {
			if a.away {
				return 1
			}
			return -1
		}
		return cmp.Compare(b.at, a.at)
	})
	out := make([]*session, len(list))
	for i, h := range list {
		out[i] = h.s
	}
	return out
}

var errNotTaken = errors.New("not taken")

// offer is a call to app's operation, from the broker, offered to each page
// that holds it until one takes it.
func (p *Pages) offer(ctx context.Context, app, name string, r *call.Request) (call.Message, error) {
	for _, s := range p.holders(app, name) {
		answer, err := s.offer(ctx, app, name, r)
		if errors.Is(err, errNotTaken) {
			continue
		}
		if err != nil {
			return call.Message{}, err
		}
		return call.Message{Body: answer}, nil
	}
	return call.Message{}, errors.New("unavailable: no page took the call")
}

func (s *session) offer(ctx context.Context, app, name string, r *call.Request) ([]byte, error) {
	s.mu.Lock()
	if s.ended || len(s.offers) >= maxPageOps {
		s.mu.Unlock()
		return nil, errNotTaken
	}
	s.nextID++
	id := "h" + strconv.FormatUint(s.nextID, 10)
	o := &offer{took: make(chan struct{}, 1), answer: make(chan []byte, 1)}
	s.offers[id] = o
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.offers, id)
		delete(s.streams, id+".out")
		delete(s.credit, id+".in")
		s.mu.Unlock()
	}()
	s.send(head{Op: "offer", ID: id, Name: name}, nil)
	wait := time.NewTimer(s.p.takeWait)
	defer wait.Stop()
	select {
	case <-o.took:
	case <-wait.C:
		s.send(head{Op: "cancel", ID: id}, nil)
		return nil, errNotTaken
	case <-s.done:
		return nil, errNotTaken
	case <-ctx.Done():
		s.send(head{Op: "cancel", ID: id}, nil)
		return nil, ctx.Err()
	}
	h := head{Op: "run", ID: id, Name: app + "." + name, From: r.From}
	if d, ok := ctx.Deadline(); ok {
		h.Deadline = max(1, time.Until(d).Milliseconds())
	}
	var in *outbound
	var out *inbound
	s.mu.Lock()
	if r.In != nil {
		h.Streams = append(h.Streams, "in")
		in = s.outbound(id + ".in")
	}
	if r.Out != nil {
		h.Streams = append(h.Streams, "out")
		out = s.inbound(id + ".out")
	}
	s.mu.Unlock()
	s.send(h, r.Body)
	if in != nil {
		go func() {
			_, err := io.Copy(in, r.In)
			in.close(err)
		}()
	}
	copied := make(chan struct{})
	if out != nil {
		go func() {
			defer close(copied)
			_, _ = io.Copy(r.Out, out)
		}()
	} else {
		close(copied)
	}
	select {
	case b := <-o.answer:
		// The output ends before the answer: all of it, as the page sent it.
		select {
		case <-copied:
		case <-ctx.Done():
		case <-s.done:
		}
		return b, nil
	case <-s.done:
		return nil, errors.New("lost: the page that held it went away")
	case <-ctx.Done():
		s.send(head{Op: "cancel", ID: id}, nil)
		return nil, ctx.Err()
	}
}

// pageCalls carries out a call the page makes.
func (s *session) pageCalls(h head, body []byte) bool {
	app, op, ok := strings.Cut(h.Name, ".")
	if !ok || !appName.MatchString(app) || !operationName.MatchString(op) || !callID.MatchString(h.ID) ||
		!protocolVersion.MatchString(h.Version) || h.Deadline < 0 || len(h.Streams) > 2 {
		return false
	}
	wantIn, wantOut := false, false
	for _, st := range h.Streams {
		switch {
		case st == "in" && !wantIn:
			wantIn = true
		case st == "out" && !wantOut:
			wantOut = true
		default:
			return false
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	if h.Deadline > 0 {
		ctx, cancel = context.WithTimeout(context.Background(), time.Duration(min(h.Deadline, maxDeadline))*time.Millisecond)
	}
	s.mu.Lock()
	if s.ended || s.calls[h.ID] != nil || len(s.calls) >= maxPageOps {
		s.mu.Unlock()
		cancel()
		s.send(head{Op: "failed", ID: h.ID, Code: "busy", Text: "too many calls at once"}, nil)
		return true
	}
	s.calls[h.ID] = &pageCall{cancel: cancel}
	var streams call.Streams
	if wantIn {
		streams.In = s.inbound(h.ID + ".in")
	}
	if wantOut {
		streams.Out = s.outbound(h.ID + ".out")
	}
	s.mu.Unlock()
	go func() {
		defer cancel()
		defer func() {
			s.mu.Lock()
			delete(s.calls, h.ID)
			delete(s.streams, h.ID+".in")
			delete(s.credit, h.ID+".out")
			s.mu.Unlock()
		}()
		res, err := s.port.Call(ctx, call.Message{Name: "webapps.op." + h.Name, Body: body, Header: map[string]string{
			"Mcp-Method": "tools/call", "Mcp-Name": h.Name, "MCP-Protocol-Version": h.Version,
		}}, streams)
		if o, ok := streams.Out.(*outbound); ok {
			o.close(nil)
		}
		if err != nil {
			code, text := failure(err)
			s.send(head{Op: "failed", ID: h.ID, Code: code, Text: text}, nil)
			return
		}
		s.send(head{Op: "result", ID: h.ID}, res.Body)
	}()
	return true
}

// failure is a call's error as a code and words for the page.
func failure(err error) (string, string) {
	var f *call.Failure
	switch {
	case errors.Is(err, call.ErrNobody):
		return "nobody", "no page holds this operation now"
	case errors.Is(err, call.ErrRefused):
		return "refused", "this page may not call it"
	case errors.Is(err, call.ErrLost):
		return "lost", "the answer stopped coming; whether it was carried out is unknown"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout", "no answer in time"
	case errors.Is(err, context.Canceled):
		return "cancelled", "cancelled"
	case errors.Is(err, call.ErrBusy), errors.Is(err, call.ErrRate):
		return "busy", "too many calls"
	case errors.Is(err, call.ErrTooLarge):
		return "invalid", "too large"
	case errors.As(err, &f):
		if code, text, ok := strings.Cut(f.Text, ": "); ok && (code == "unavailable" || code == "lost") {
			return code, text
		}
		if f.Text == "busy" {
			return "busy", "too many calls"
		}
		return "failed", f.Text
	}
	return "failed", err.Error()
}

// inbound is bytes the page streams to the host, read as an io.Reader. The
// page may send a window ahead of what was read.
type inbound struct {
	s    *session
	key  string
	mu   sync.Mutex
	more chan struct{}
	buf  []byte
	read int64
	told int64
	err  error
}

func (s *session) inbound(key string) *inbound {
	in := &inbound{s: s, key: key, more: make(chan struct{}, 1)}
	if s.ended {
		in.err = io.ErrUnexpectedEOF
	}
	s.streams[key] = in
	return in
}

// put takes bytes the page sent. It is false when the page sent more than
// it was given room for.
func (in *inbound) put(b []byte) bool {
	in.mu.Lock()
	defer in.mu.Unlock()
	if in.err != nil {
		return true // over: what was on its way is dropped
	}
	if len(b) > chunk || len(in.buf)+len(b) > window {
		return false
	}
	in.buf = append(in.buf, b...)
	select {
	case in.more <- struct{}{}:
	default:
	}
	return true
}

func (in *inbound) finish(text string) {
	if text != "" {
		in.fail(errors.New(text))
		return
	}
	in.fail(io.EOF)
}

func (in *inbound) fail(err error) {
	in.mu.Lock()
	if in.err == nil {
		in.err = err
	}
	in.mu.Unlock()
	select {
	case in.more <- struct{}{}:
	default:
	}
}

func (in *inbound) Read(p []byte) (int, error) {
	for {
		in.mu.Lock()
		if len(in.buf) > 0 {
			n := copy(p, in.buf)
			in.buf = in.buf[n:]
			in.read += int64(n)
			tell := in.read-in.told >= window/4 || len(in.buf) == 0
			read := in.read
			if tell {
				in.told = read
			}
			in.mu.Unlock()
			if tell {
				id, stream, _ := strings.Cut(in.key, ".")
				in.s.send(head{Op: "read", ID: id, Stream: stream, Bytes: read}, nil)
			}
			return n, nil
		}
		if in.err != nil {
			err := in.err
			in.mu.Unlock()
			return 0, err
		}
		in.mu.Unlock()
		select {
		case <-in.more:
		case <-in.s.done:
			return 0, io.ErrUnexpectedEOF
		}
	}
}

// outbound is bytes the host streams to the page, written as an io.Writer
// that waits while the page is a window behind.
type outbound struct {
	s       *session
	key     string
	mu      sync.Mutex
	more    chan struct{}
	sent    int64
	seen    int64 // what the page has read
	failed  bool
	closing sync.Once
}

func (s *session) outbound(key string) *outbound {
	o := &outbound{s: s, key: key, more: make(chan struct{}, 1)}
	s.credit[key] = o
	return o
}

func (o *outbound) read(n int64) {
	o.mu.Lock()
	if n > o.seen && n <= o.sent {
		o.seen = n
	}
	o.mu.Unlock()
	select {
	case o.more <- struct{}{}:
	default:
	}
}

func (o *outbound) fail() {
	o.mu.Lock()
	o.failed = true
	o.mu.Unlock()
	select {
	case o.more <- struct{}{}:
	default:
	}
}

func (o *outbound) Write(p []byte) (int, error) {
	id, stream, _ := strings.Cut(o.key, ".")
	n := 0
	for len(p) > 0 {
		o.mu.Lock()
		if o.failed {
			o.mu.Unlock()
			return n, io.ErrClosedPipe
		}
		room := window - int(o.sent-o.seen)
		if room <= 0 {
			o.mu.Unlock()
			select {
			case <-o.more:
			case <-o.s.done:
				return n, io.ErrClosedPipe
			}
			continue
		}
		k := min(len(p), room, chunk)
		o.sent += int64(k)
		o.mu.Unlock()
		o.s.send(head{Op: "data", ID: id, Stream: stream}, bytes.Clone(p[:k]))
		p, n = p[k:], n+k
	}
	return n, nil
}

func (o *outbound) close(err error) {
	o.closing.Do(func() {
		id, stream, _ := strings.Cut(o.key, ".")
		h := head{Op: "end", ID: id, Stream: stream}
		if err != nil {
			h.Text = "the stream failed"
		}
		o.s.send(h, nil)
	})
}
