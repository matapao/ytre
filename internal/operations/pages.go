package operations

// The pages' connections, protocol webapps.operations.v1. Each message is a
// JSON line of at most 16 KiB, a newline, and a body of at most 1 MiB that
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
// that doesn't take it within 5 seconds is passed over. What a page may
// call, serve and follow is its identity's grant (grants.go).
//
// A page that seals its call names a key in it, of that call alone, and sends
// no request yet. The offer carries the key on, and take answers with one of
// the page that took it. The caller hears it (taken) and sends its request,
// sealed to both, which goes to that page as any request does. A page that
// can't seal takes the call with no key, and the request comes as it is.
// What is sealed, and how, is between the pages (ui/operations.ts).

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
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

	"github.com/matapao/ytre/internal/jsonutil"
	"github.com/matapao/ytre/internal/stream"
)

// Protocol is the WebSocket subprotocol of a page's connection.
const Protocol = "webapps.operations.v1"

var (
	callID          = regexp.MustCompile(`^p[A-Za-z0-9_-]{1,63}$`) // the page's own calls; the host's start with h
	protocolVersion = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
)

// The halves of what seals a call, in bytes: a P-256 point, and the caller's
// ML-KEM-768 key or what the other page answers it with.
const (
	callerHalf = 65 + 1184
	holderHalf = 65 + 1088
)

func isHalf(key string, size int) bool {
	b, err := base64.RawURLEncoding.Strict().DecodeString(key)
	return err == nil && len(b) == size
}

// MaxMessage is the largest message either way: a line and a body.
const MaxMessage = maxHead + 1 + maxBody + sealSize

const (
	maxHead        = 16 << 10 // more than the names of MaxOperations take
	maxBody        = 1 << 20
	sealSize       = 16        // what sealing adds to a body
	maxUnacked     = 1024      // numbered messages waiting to be acknowledged
	maxUnackedSize = 16 << 20  // and their bytes
	maxAppUnacked  = 256 << 20 // and those of one app's sessions together
	maxAllUnacked  = 512 << 20 // and of every session
	chunk          = 64 << 10  // stream bytes in one message
	window         = 256 << 10
	maxSessions    = 256
	appSessions    = 64
	callerSessions = 48               // of an app's, one identity's, by its stamp
	maxCallerOps   = 64               // calls one identity has under way at once, by its stamp
	maxPageOps     = 4 * maxCallerOps // calls a page has waiting for it at once: more than one caller can have
	maxDeadline    = int64(time.Hour / time.Millisecond)
)

// ackWait is how long a session waits to acknowledge what it got.
const ackWait = 250 * time.Millisecond

// Identity is who a page is, as the server found from its token.
type Identity struct {
	App     string      // the app whose page it is
	Grant   Grant       // what it may call, serve and follow
	From    string      // its stamp on what it sends
	Key     string      // the same for every connection of the same page's identity: a session resumes only under it
	Current func() bool // whether it may still be used; nil for always
}

func (id Identity) current() bool { return id.Current == nil || id.Current() }

// Pages serves the pages' connections to their app's operations.
type Pages struct {
	state   func(app string) []byte
	mu      sync.Mutex
	apps    map[string]*appOps
	byID    map[string]*session
	closed  bool
	unacked atomic.Int64   // bytes every session keeps until acknowledged
	serves  atomic.Uint64  // counts serve messages, so the latest holder goes first
	calling map[string]int // calls under way, by the caller's stamp

	grace    time.Duration // a session away this long ends
	takeWait time.Duration // a page that doesn't take an offer is passed over
}

// appOps is an app as it is installed now. Its sessions keep theirs, so one
// that ends after the app was replaced counts for nothing in the new one's limits.
type appOps struct {
	id       string
	ops      map[string]*Operation
	declared []byte // the tools, as the pages get them
	sessions int
	unacked  atomic.Int64 // bytes its sessions keep until acknowledged
}

// New serves pages. state is the app's current state event, which a page
// that follows gets first.
func New(state func(app string) []byte) *Pages {
	return &Pages{state: state, apps: map[string]*appOps{}, byID: map[string]*session{}, calling: map[string]int{},
		grace: 60 * time.Second, takeWait: 5 * time.Second}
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
	p.apps = map[string]*appOps{}
	p.mu.Unlock()
}

// Declare sets app's operations, as its app.json declares them now: none,
// and an error, when the list is larger than a message's body. Pages open to
// it get the new list, and an operation that is gone is no longer answered.
func (p *Pages) Declare(app string, ops []Operation) error {
	declared := []json.RawMessage{}
	byName := map[string]*Operation{}
	for i := range ops {
		byName[ops[i].Name] = &ops[i]
		declared = append(declared, ops[i].Tool(app))
	}
	b, _ := json.Marshal(declared)
	if len(b) > maxBody { // no page could be told of them
		return errors.Join(errors.New("app.json's operations are over 1 MiB together"), p.Declare(app, nil))
	}
	p.mu.Lock()
	a, err := p.appLocked(app)
	if err != nil {
		p.mu.Unlock()
		return err
	}
	a.ops, a.declared = byName, b
	open := p.sessionsLocked(app, nil)
	p.mu.Unlock()
	for _, s := range open {
		s.send(head{Op: "declared"}, b)
	}
	return nil
}

// sessionsLocked are app's sessions, those keep says yes to when it isn't
// nil. p.mu is held.
func (p *Pages) sessionsLocked(app string, keep func(*session) bool) []*session {
	var out []*session
	for _, s := range p.byID {
		if s.who.App == app && (keep == nil || keep(s)) {
			out = append(out, s)
		}
	}
	return out
}

func (p *Pages) appLocked(app string) (*appOps, error) {
	if a := p.apps[app]; a != nil {
		return a, nil
	}
	if p.closed {
		return nil, errors.New("closed")
	}
	a := &appOps{id: app, ops: map[string]*Operation{}, declared: []byte("[]")}
	p.apps[app] = a
	return a, nil
}

// Forget ends the sessions of app, and its operations, as it is removed or
// replaced.
func (p *Pages) Forget(app string) {
	p.mu.Lock()
	delete(p.apps, app)
	open := p.sessionsLocked(app, nil)
	p.mu.Unlock()
	for _, s := range open {
		s.end()
	}
}

// Changed sends app's state event, the bytes of a CloudEvent, to the pages
// that follow the app.
func (p *Pages) Changed(app string, event []byte) {
	p.mu.Lock()
	following := p.sessionsLocked(app, func(s *session) bool { return s.who.Grant.MayFollow(app) })
	p.mu.Unlock()
	for _, s := range following {
		s.mu.Lock()
		on := s.following
		s.mu.Unlock()
		if on {
			s.send(head{Op: "state"}, event)
		}
	}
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
	Key      string   `json:"key,omitempty"` // a page's half of what seals a call
}

func encode(h head, body []byte) []byte {
	line, _ := json.Marshal(h)
	return append(append(line, '\n'), body...)
}

func decode(b []byte) (head, []byte, error) {
	line, body, ok := bytes.Cut(b, []byte{'\n'})
	var h head
	if !ok || len(line) > maxHead || len(body) > maxBody+sealSize || jsonutil.DecodeCommand(line, &h) != nil {
		return h, nil, errors.New("invalid message")
	}
	return h, body, nil
}

type unacked struct {
	n uint64
	b []byte
}

// session is one page's, across its connections.
type session struct {
	p   *Pages
	app *appOps
	id  string
	who Identity

	mu        sync.Mutex
	wake      chan struct{}
	conn      stream.Socket
	gen       int // which connection is current
	lost      *time.Timer
	sent      uint64    // numbered messages made
	got       uint64    // numbered messages received
	acked     uint64    // what the page has acknowledged
	ackedOut  uint64    // the last acknowledgment sent
	out       []unacked // sent and not acknowledged
	outSize   int
	written   int // of out, on the current connection
	control   [][]byte
	ackTimer  *time.Timer
	serving   []string
	servedAt  uint64 // when the page last said what it serves
	following bool
	calls     map[string]*pageCall // calls the page made
	offers    map[string]*offer    // calls offered to the page
	streams   map[string]*inbound  // what the page streams, by call id and stream
	credit    map[string]*outbound // what is streamed to it
	nextID    uint64
	done      chan struct{}
	ended     bool
}

type pageCall struct {
	cancel  context.CancelFunc
	request chan []byte // of a sealed call, once a page took it
}

type offer struct {
	took   chan string // the key of the page that took it, or none
	answer chan []byte
}

// Serve runs a page's connection until it ends. verify finds who a token is.
func (p *Pages) Serve(ctx context.Context, c stream.Socket, verify func(token string) (Identity, bool)) {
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
	callers := p.sessionsLocked(who.App, func(s *session) bool { return s.who.From == who.From })
	if len(p.byID) >= maxSessions || a.sessions >= appSessions || len(callers) >= callerSessions {
		return nil, errors.New("too many connections")
	}
	s := &session{p: p, app: a, id: newSecret(), who: who, wake: make(chan struct{}, 1), calls: map[string]*pageCall{},
		offers: map[string]*offer{}, streams: map[string]*inbound{}, credit: map[string]*outbound{}, done: make(chan struct{})}
	p.byID[s.id] = s
	a.sessions++
	return s, nil
}

// attach makes c the session's connection. The page got peerGot of its
// numbered messages; the rest are sent again.
func (s *session) attach(c stream.Socket, peerGot uint64) (int, bool) {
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
	s.holdLocked(-freed)
	clear(s.out[:drop]) // the array behind it lives on
	s.out = s.out[drop:]
	s.written = max(0, s.written-drop)
	s.acked = max(s.acked, n)
}

// holdLocked counts n more bytes that the session keeps, or fewer, and says
// whether it, its app's sessions or all of them together keep too many.
func (s *session) holdLocked(n int) (over bool) {
	s.outSize += n
	app, all := s.app.unacked.Add(int64(n)), s.p.unacked.Add(int64(n))
	return s.outSize > maxUnackedSize || app > maxAppUnacked || all > maxAllUnacked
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
	s.out = append(s.out, unacked{n: h.N, b: b})
	over := s.holdLocked(len(b)) || len(s.out) > maxUnacked
	s.ringLocked()
	s.mu.Unlock()
	if over {
		s.end()
	}
}

func (s *session) writer(ctx context.Context, c stream.Socket, gen int) {
	ping := time.NewTicker(stream.KeepAlive)
	defer ping.Stop()
	for {
		s.mu.Lock()
		if s.gen != gen {
			s.mu.Unlock()
			return // attach closes this one
		}
		if s.ended {
			s.mu.Unlock()
			_ = c.Close(websocket.StatusNormalClosure, "session ended")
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
			wctx, cancel := context.WithTimeout(ctx, stream.WriteWait)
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
			pctx, cancel := context.WithTimeout(ctx, stream.WriteWait)
			err := c.Ping(pctx)
			cancel()
			if err != nil {
				_ = c.CloseNow()
				return
			}
		case <-ctx.Done():
			return
		case <-s.done:
		}
	}
}

func (s *session) reader(ctx context.Context, c stream.Socket) {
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
		case s.ended, h.N <= s.got:
			s.mu.Unlock()
			continue // too late, or sent again across a reconnect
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
			continue // until the writer has closed the connection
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
// nothing. It waits for no page: the writer closes the connection.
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
	s.holdLocked(-s.outSize)
	s.out = nil
	s.mu.Unlock()
	s.p.mu.Lock()
	delete(s.p.byID, s.id)
	s.app.sessions--
	s.p.mu.Unlock()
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
	case "request":
		s.mu.Lock()
		if c := s.calls[h.ID]; c != nil {
			select {
			case c.request <- body:
			default:
			}
		}
		s.mu.Unlock()
	case "take", "result":
		if h.Key != "" && !isHalf(h.Key, holderHalf) {
			return false
		}
		s.mu.Lock()
		o := s.offers[h.ID]
		s.mu.Unlock()
		if o == nil {
			return true // withdrawn, or already over
		}
		if h.Op == "take" {
			select {
			case o.took <- h.Key:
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
	if s.following || s.ended || !s.who.Grant.MayFollow(s.who.App) {
		s.mu.Unlock()
		return
	}
	s.following = true
	s.mu.Unlock()
	if st := s.p.state(s.who.App); st != nil {
		s.send(head{Op: "state"}, st)
	}
}

// served is what the session holds of its app's operations.
func (s *session) served() []string {
	s.p.mu.Lock()
	defer s.p.mu.Unlock()
	a := s.p.apps[s.who.App]
	s.mu.Lock()
	defer s.mu.Unlock()
	if a == nil {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(s.serving), func(n string) bool { return !s.holds(a, n) })
}

// holds says whether a name the session serves counts: its app declares it,
// and the session's grant lets it serve it.
func (s *session) holds(a *appOps, n string) bool {
	return a.ops[n] != nil && s.who.Grant.MayServe(a.id, n)
}

// Holding says whether a page of app whose stamp is from is connected now and
// serves at least one of app's operations.
func (p *Pages) Holding(app, from string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	a := p.apps[app]
	if a == nil {
		return false
	}
	for _, s := range p.sessionsLocked(app, func(s *session) bool { return s.who.From == from }) {
		s.mu.Lock()
		held := s.conn != nil && !s.ended && slices.ContainsFunc(s.serving, func(n string) bool { return s.holds(a, n) })
		s.mu.Unlock()
		if held {
			return true
		}
	}
	return false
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
	a := p.apps[app]
	if a == nil {
		return nil
	}
	for _, s := range p.sessionsLocked(app, func(s *session) bool { return s.holds(a, name) }) {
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

// errCallOver ends a call's stream that its call outlived.
var errCallOver = errors.New("the call is over")

// failure is how a call failed, in the page's codes.
type failure struct{ code, text string }

func (f *failure) Error() string { return f.code + ": " + f.text }

// delivery is a call on its way to a page that holds the operation: the
// caller's stamp, its MCP request, and its streams. The request of a call
// with a key comes on request, once taken was told of the page that took it.
type delivery struct {
	from    string
	body    []byte
	in      io.Reader
	out     io.Writer
	key     string
	taken   func(key string)
	request <-chan []byte
}

// Call is a call to app's operation from outside its pages, by a caller
// with grant, whose stamp is from: body is its MCP request, and the answer
// the JSON-RPC response of the page that carried it out, as the page sent
// it.
func (p *Pages) Call(ctx context.Context, grant Grant, app, name, from string, body []byte) ([]byte, error) {
	if !grant.MayCall(app, name) {
		return nil, &failure{"refused", "this caller may not call it"}
	}
	if len(body) > maxBody {
		return nil, &failure{"invalid", "the arguments are too large"}
	}
	return p.offer(ctx, app, name, &delivery{from: from, body: body})
}

// offer is a call to app's operation, offered to each page that holds it
// until one takes it. One caller has at most maxCallerOps under way.
func (p *Pages) offer(ctx context.Context, app, name string, r *delivery) ([]byte, error) {
	p.mu.Lock()
	if p.calling[r.from] >= maxCallerOps {
		p.mu.Unlock()
		return nil, &failure{"busy", "too many calls at once"}
	}
	p.calling[r.from]++
	p.mu.Unlock()
	defer func() {
		p.mu.Lock()
		if p.calling[r.from]--; p.calling[r.from] == 0 {
			delete(p.calling, r.from)
		}
		p.mu.Unlock()
	}()
	holders := p.holders(app, name)
	if len(holders) == 0 {
		return nil, &failure{"nobody", "no page holds this operation now"}
	}
	for _, s := range holders {
		answer, err := s.offer(ctx, app, name, r)
		if errors.Is(err, errNotTaken) {
			continue
		}
		return answer, err
	}
	return nil, &failure{"unavailable", "no page took the call"}
}

func (s *session) offer(ctx context.Context, app, name string, r *delivery) ([]byte, error) {
	s.mu.Lock()
	// Calls given up at once leave their messages behind. They may take half
	// of what a page that is away or slow can have waiting, never its session.
	if s.ended || len(s.offers) >= maxPageOps || len(s.out) > maxUnacked/2 {
		s.mu.Unlock()
		return nil, errNotTaken
	}
	s.nextID++
	id := "h" + strconv.FormatUint(s.nextID, 10)
	o := &offer{took: make(chan string, 1), answer: make(chan []byte, 1)}
	s.offers[id] = o
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.offers, id)
		s.mu.Unlock()
	}()
	s.send(head{Op: "offer", ID: id, Name: name, Key: r.key}, nil)
	wait := time.NewTimer(s.p.takeWait)
	defer wait.Stop()
	var key string
	select {
	case key = <-o.took:
	case <-wait.C:
		s.send(head{Op: "cancel", ID: id}, nil)
		return nil, errNotTaken
	case <-s.done:
		return nil, errNotTaken
	case <-ctx.Done():
		s.send(head{Op: "cancel", ID: id}, nil)
		return nil, ctx.Err()
	}
	body := r.body
	if r.key != "" {
		r.taken(key)
		late := time.NewTimer(s.p.grace)
		defer late.Stop()
		select {
		case body = <-r.request:
		case <-late.C:
			s.send(head{Op: "cancel", ID: id}, nil)
			return nil, &failure{"unavailable", "the request didn't come"}
		case <-s.done:
			return nil, &failure{"unavailable", "the page that took it went away before it got the request"}
		case <-ctx.Done():
			s.send(head{Op: "cancel", ID: id}, nil)
			return nil, ctx.Err()
		}
	}
	h := head{Op: "run", ID: id, Name: ToolName(app, name), From: r.from}
	if d, ok := ctx.Deadline(); ok {
		h.Deadline = max(1, time.Until(d).Milliseconds())
	}
	var in *outbound
	var out *inbound
	s.mu.Lock()
	if r.in != nil {
		h.Streams = append(h.Streams, "in")
		in = s.outbound(id, "in")
	}
	if r.out != nil {
		h.Streams = append(h.Streams, "out")
		out = s.inbound(id, "out")
	}
	s.mu.Unlock()
	defer s.release(out, in)
	s.send(h, body)
	if in != nil {
		go func() {
			_, err := io.Copy(in, r.in)
			in.close(err)
		}()
	}
	copied := make(chan struct{})
	if out != nil {
		go func() {
			defer close(copied)
			_, _ = io.Copy(r.out, out)
		}()
	} else {
		close(copied)
	}
	select {
	case b := <-o.answer:
		// The output ends before the answer: all of it, as the page sent it.
		// The page's messages come in order, so nothing more of it is on its
		// way, though the page sent no end.
		if out != nil {
			out.finish("")
		}
		select {
		case <-copied:
			return b, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	case <-s.done:
		return nil, &failure{"lost", "the page that held it went away; whether it was carried out is unknown"}
	case <-ctx.Done():
		s.send(head{Op: "cancel", ID: id}, nil)
		return nil, ctx.Err()
	}
}

// release ends a call's streams on s with the call: they are forgotten, what
// the page still sends of them is dropped, and copying to or from them stops.
func (s *session) release(r *inbound, w *outbound) {
	s.mu.Lock()
	if r != nil {
		delete(s.streams, r.id+"."+r.stream)
	}
	if w != nil {
		delete(s.credit, w.id+"."+w.stream)
	}
	s.mu.Unlock()
	if r != nil {
		r.fail(errCallOver)
	}
	if w != nil {
		w.fail()
	}
}

// pageCalls carries out a call the page makes.
func (s *session) pageCalls(h head, body []byte) bool {
	app, op, ok := strings.Cut(h.Name, ".")
	if !ok || !AppID.MatchString(app) || !operationName.MatchString(op) || !callID.MatchString(h.ID) ||
		!protocolVersion.MatchString(h.Version) || h.Deadline < 0 || len(h.Streams) > 2 ||
		h.Key != "" && (!isHalf(h.Key, callerHalf) || len(body) > 0) {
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
	if s.ended || s.calls[h.ID] != nil || len(s.calls) >= maxCallerOps {
		s.mu.Unlock()
		cancel()
		s.send(head{Op: "failed", ID: h.ID, Code: "busy", Text: "too many calls at once"}, nil)
		return true
	}
	request := make(chan []byte, 1)
	s.calls[h.ID] = &pageCall{cancel: cancel, request: request}
	r := &delivery{from: s.who.From, body: body, key: h.Key, request: request,
		taken: func(key string) { s.send(head{Op: "taken", ID: h.ID, Key: key}, nil) }}
	var in *inbound
	var out *outbound
	if wantIn {
		in = s.inbound(h.ID, "in")
		r.in = in
	}
	if wantOut {
		out = s.outbound(h.ID, "out")
		r.out = out
	}
	s.mu.Unlock()
	go func() {
		defer cancel()
		defer func() {
			s.mu.Lock()
			delete(s.calls, h.ID)
			s.mu.Unlock()
		}()
		var res []byte
		var err error
		if !s.who.Grant.MayCall(app, op) {
			err = &failure{"refused", "this page may not call it"}
		} else {
			res, err = s.p.offer(ctx, app, op, r)
		}
		if out != nil {
			out.close(err)
		}
		s.release(in, out)
		if err != nil {
			code, text := Failed(err)
			s.send(head{Op: "failed", ID: h.ID, Code: code, Text: text}, nil)
			return
		}
		s.send(head{Op: "result", ID: h.ID}, res)
	}()
	return true
}

// Failed is a call's error as a code and words, as a page gets them.
func Failed(err error) (code, text string) {
	var f *failure
	switch {
	case errors.As(err, &f):
		return f.code, f.text
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout", "no answer in time"
	case errors.Is(err, context.Canceled):
		return "cancelled", "cancelled"
	}
	return "failed", err.Error()
}

// inbound is bytes the page streams to the host, read as an io.Reader. The
// page may send a window ahead of what was read.
type inbound struct {
	s          *session
	id, stream string // the call and which of its streams
	mu         sync.Mutex
	more       chan struct{}
	buf        []byte
	read       int64
	told       int64
	err        error
}

// inbound is the call's stream id of the page's. s.mu is held.
func (s *session) inbound(id, stream string) *inbound {
	in := &inbound{s: s, id: id, stream: stream, more: make(chan struct{}, 1)}
	if s.ended {
		in.err = io.ErrUnexpectedEOF
	}
	s.streams[id+"."+stream] = in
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
				in.s.send(head{Op: "read", ID: in.id, Stream: in.stream, Bytes: read}, nil)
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
	s          *session
	id, stream string // the call and which of its streams
	mu         sync.Mutex
	more       chan struct{}
	sent       int64
	seen       int64 // what the page has read
	failed     bool
	closing    sync.Once
}

// outbound is the call's stream id to the page. s.mu is held.
func (s *session) outbound(id, stream string) *outbound {
	o := &outbound{s: s, id: id, stream: stream, more: make(chan struct{}, 1)}
	s.credit[id+"."+stream] = o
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
		o.s.send(head{Op: "data", ID: o.id, Stream: o.stream}, p[:k]) // send copies it
		p, n = p[k:], n+k
	}
	return n, nil
}

func (o *outbound) close(err error) {
	o.closing.Do(func() {
		h := head{Op: "end", ID: o.id, Stream: o.stream}
		if err != nil {
			h.Text = "the stream failed"
		}
		o.s.send(h, nil)
	})
}
