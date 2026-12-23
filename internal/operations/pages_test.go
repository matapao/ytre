package operations

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// A server of pages for the apps notes and other, with a page token for
// each name in tokens.
type host struct {
	pages *Pages
	url   string
	mu    sync.Mutex
	state map[string][]byte
}

func newHost(t *testing.T, set ...func(*Pages)) *host {
	t.Helper()
	h := &host{state: map[string][]byte{}}
	p := New(func(app string) []byte {
		h.mu.Lock()
		defer h.mu.Unlock()
		return h.state[app]
	})
	h.pages = p
	for _, f := range set {
		f(p)
	}
	t.Cleanup(p.Close)
	for _, app := range []string{"notes", "other"} {
		if err := p.Declare(app, declared(t)); err != nil {
			t.Fatal(err)
		}
	}
	verify := func(token string) (Identity, bool) {
		app, page, ok := strings.Cut(token, "/")
		if !ok || (app != "notes" && app != "other") {
			return Identity{}, false
		}
		grant := AppGrant(app)
		if strings.HasPrefix(page, "reader") { // a page that may call copy, and nothing else
			grant = CallGrant(app, "copy")
		}
		return Identity{App: app, Grant: grant, From: "stamp-" + page, Key: token}, true
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{Protocol}})
		if err != nil {
			return
		}
		c.SetReadLimit(MaxMessage)
		p.Serve(r.Context(), c, verify)
	}))
	t.Cleanup(srv.Close)
	h.url = "ws" + strings.TrimPrefix(srv.URL, "http")
	return h
}

func declared(t *testing.T) []Operation {
	t.Helper()
	ops, err := Parse(json.RawMessage(`[
		{"name":"add","description":"Adds a note.","inputSchema":{"type":"object","properties":{"idempotencyKey":{"type":"string"}},"required":["idempotencyKey"]},"outputSchema":{"type":"object"}},
		{"name":"copy","description":"Copies its input to its output.","inputSchema":{"type":"object"},"outputSchema":{"type":"object"},"annotations":{"readOnlyHint":true}}
	]`))
	if err != nil {
		t.Fatal(err)
	}
	return ops
}

type msg struct {
	h    head
	body []byte
}

// page is a page's side of the protocol, as operations.js has it.
type page struct {
	t       *testing.T
	c       *websocket.Conn
	in      chan msg
	closed  chan struct{}
	sent    uint64
	mu      sync.Mutex
	got     uint64
	session string
	hold    bool // receive without acknowledging
}

func (h *host) open(t *testing.T, token string) *page {
	t.Helper()
	pg := &page{t: t}
	pg.connect(h.url, token)
	if m := pg.next(); m.h.Op != "declared" {
		t.Fatalf("first message %q", m.h.Op)
	}
	return pg
}

// session is the server's side of the page's session.
func (h *host) session(pg *page) *session {
	h.pages.mu.Lock()
	defer h.pages.mu.Unlock()
	return h.pages.byID[pg.session]
}

func (pg *page) connect(url, token string) {
	pg.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, res, err := websocket.Dial(ctx, url, &websocket.DialOptions{Subprotocols: []string{Protocol}})
	if res != nil && res.Body != nil {
		_ = res.Body.Close()
	}
	if err != nil {
		pg.t.Fatal(err)
	}
	c.SetReadLimit(MaxMessage)
	pg.c, pg.in, pg.closed = c, make(chan msg, 1024), make(chan struct{})
	pg.t.Cleanup(func() { _ = c.CloseNow() })
	pg.mu.Lock()
	got := pg.got
	pg.mu.Unlock()
	pg.write(head{Op: "hello", Token: token, Session: pg.session, Got: &got}, nil)
	go pg.read(c, pg.in, pg.closed)
	w := pg.next()
	if w.h.Op != "welcome" || w.h.Got == nil || *w.h.Got > pg.sent {
		pg.t.Fatalf("welcome: %+v", w.h)
	}
	pg.session = w.h.Session
}

func (pg *page) read(c *websocket.Conn, in chan msg, closed chan struct{}) {
	defer close(closed)
	for {
		_, b, err := c.Read(context.Background())
		if err != nil {
			return
		}
		h, body, err := decode(b)
		if err != nil {
			pg.t.Errorf("host sent %q", b)
			return
		}
		if h.N > 0 {
			pg.mu.Lock()
			if h.N <= pg.got {
				pg.mu.Unlock()
				continue
			}
			if h.N != pg.got+1 {
				pg.mu.Unlock()
				pg.t.Errorf("host skipped from %d to %d", pg.got, h.N)
				return
			}
			pg.got = h.N
			got, hold := pg.got, pg.hold
			pg.mu.Unlock()
			if !hold {
				_ = c.Write(context.Background(), websocket.MessageBinary, encode(head{Op: "ack", Got: &got}, nil))
			}
		}
		if h.Op != "ack" {
			in <- msg{h, body}
		}
	}
}

func (pg *page) write(h head, body []byte) {
	pg.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := pg.c.Write(ctx, websocket.MessageBinary, encode(h, body)); err != nil {
		pg.t.Fatal(err)
	}
}

func (pg *page) send(h head, body []byte) {
	pg.t.Helper()
	pg.sent++
	h.N = pg.sent
	pg.write(h, body)
}

func (pg *page) next() msg {
	pg.t.Helper()
	select {
	case m := <-pg.in:
		return m
	case <-time.After(10 * time.Second):
		pg.t.Fatal("nothing came")
		return msg{}
	}
}

func (pg *page) expect(op string) msg {
	pg.t.Helper()
	m := pg.next()
	if m.h.Op != op {
		pg.t.Fatalf("got %q (%+v %s), want %q", m.h.Op, m.h, m.body, op)
	}
	return m
}

// serve says what the page holds, and is what the host now answers for it.
func (pg *page) serve(names ...string) string {
	pg.t.Helper()
	pg.send(head{Op: "serve", Names: names}, nil)
	return strings.Join(pg.expect("serving").h.Names, ",")
}

func (pg *page) gone() bool {
	select {
	case <-pg.closed:
		return true
	case <-time.After(10 * time.Second):
		return false
	}
}

func request(name, key string) []byte {
	// Spacing and a number past 2^53, as a client may send them: they
	// arrive as they were.
	return []byte(`{"jsonrpc":"2.0", "id":12345678901234567890,"method":"tools/call","params":{"name":"` + name +
		`","arguments":{"idempotencyKey":"` + key + `","n":12345678901234567890 },"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`)
}

const version = "2026-07-28"

func TestCallPassesBytes(t *testing.T) {
	h := newHost(t)
	holder := h.open(t, "notes/a")
	caller := h.open(t, "notes/b")
	if got := holder.serve("add", "missing"); got != "add" {
		t.Fatalf("serving %q", got)
	}

	body := request("notes.add", "k1")
	caller.send(head{Op: "call", ID: "p1", Name: "notes.add", Version: version, Deadline: 30000}, body)
	o := holder.expect("offer")
	if o.h.Name != "add" || len(o.body) != 0 {
		t.Fatalf("offer %+v %q", o.h, o.body)
	}
	holder.send(head{Op: "take", ID: o.h.ID}, nil)
	run := holder.expect("run")
	if run.h.Name != "notes.add" || run.h.ID != o.h.ID || run.h.From != "stamp-b" || run.h.Deadline <= 0 || run.h.Deadline > 30000 {
		t.Fatalf("run %+v", run.h)
	}
	if sha256.Sum256(run.body) != sha256.Sum256(body) {
		t.Fatalf("the request changed on its way:\n%s\n%s", body, run.body)
	}
	answer := []byte(`{"jsonrpc":"2.0","id":12345678901234567890,"result":{"resultType":"complete","content":[],"structuredContent":{"n": 1.0e0}}}`)
	holder.send(head{Op: "result", ID: o.h.ID}, answer)
	res := caller.expect("result")
	if res.h.ID != "p1" || !bytes.Equal(res.body, answer) || res.h.From != "" {
		t.Fatalf("result %+v %s", res.h, res.body)
	}

	// A call has an hour at most.
	caller.send(head{Op: "call", ID: "p2", Name: "notes.add", Version: version, Deadline: 2 * maxDeadline}, body)
	holder.send(head{Op: "take", ID: holder.expect("offer").h.ID}, nil)
	if run := holder.expect("run"); run.h.Deadline < maxDeadline/2 || run.h.Deadline > maxDeadline {
		t.Fatalf("run %+v", run.h)
	}
}

// A sealed call's request comes once a page took it, for that page alone, and
// both keys and every byte go on as they came.
func TestSealedCall(t *testing.T) {
	h := newHost(t, func(p *Pages) { p.takeWait, p.grace = 300*time.Millisecond, 500*time.Millisecond })
	older := h.open(t, "notes/a")
	newer := h.open(t, "notes/c")
	caller := h.open(t, "notes/b")
	older.serve("add")
	newer.serve("add")
	mine, theirs := strings.Repeat("A", 1666), strings.Repeat("B", 1537)+"A"
	call := func(id string) {
		caller.send(head{Op: "call", ID: id, Name: "notes.add", Version: version, Key: mine}, nil)
	}

	call("p1")
	if o := newer.expect("offer"); o.h.Key != mine || len(o.body) != 0 {
		t.Fatalf("offer %+v", o.h)
	}
	newer.expect("cancel") // passed over
	o := older.expect("offer")
	older.send(head{Op: "take", ID: o.h.ID, Key: theirs}, nil)
	if m := caller.expect("taken"); m.h.ID != "p1" || m.h.Key != theirs {
		t.Fatalf("taken %+v", m.h)
	}
	sealed := bytes.Repeat([]byte{'\n', 0, 0xff}, (maxBody+sealSize)/3)
	caller.send(head{Op: "request", ID: "p1"}, sealed)
	if run := older.expect("run"); run.h.ID != o.h.ID || run.h.From != "stamp-b" || !bytes.Equal(run.body, sealed) {
		t.Fatalf("run %+v, %d bytes", run.h, len(run.body))
	}
	older.send(head{Op: "result", ID: o.h.ID}, sealed)
	if m := caller.expect("result"); !bytes.Equal(m.body, sealed) {
		t.Fatalf("the answer changed on its way: %d bytes", len(m.body))
	}

	// A page that can't seal takes the call with no key, and the caller hears so.
	newer.serve()
	call("p2")
	o = older.expect("offer")
	older.send(head{Op: "take", ID: o.h.ID}, nil)
	if m := caller.expect("taken"); m.h.Key != "" {
		t.Fatalf("taken %+v", m.h)
	}
	caller.send(head{Op: "cancel", ID: "p2"}, nil)
	older.expect("cancel")
	caller.expect("failed")

	// A request that never comes frees the page that waits for it.
	call("p3")
	o = older.expect("offer")
	older.send(head{Op: "take", ID: o.h.ID, Key: theirs}, nil)
	caller.expect("taken")
	older.expect("cancel")
	if m := caller.expect("failed"); m.h.Code != "unavailable" {
		t.Fatalf("%+v", m.h)
	}

	// The page that took it went away before the request: it wasn't carried out.
	call("p4")
	o = older.expect("offer")
	older.send(head{Op: "take", ID: o.h.ID, Key: theirs}, nil)
	caller.expect("taken")
	h.session(older).end()
	if m := caller.expect("failed"); m.h.Code != "unavailable" {
		t.Fatalf("%+v", m.h)
	}

	// A key that is none, and a request sent before a page took the call, end the connection.
	for _, bad := range []msg{{h: head{Key: "short"}}, {h: head{Key: mine}, body: []byte("{}")}} {
		pg := h.open(t, "notes/d")
		bad.h.Op, bad.h.ID, bad.h.Name, bad.h.Version = "call", "p1", "notes.add", version
		pg.send(bad.h, bad.body)
		if !pg.gone() {
			t.Fatalf("still open after %+v", bad.h)
		}
	}
}

func TestNobodyRefusedAndInvalid(t *testing.T) {
	h := newHost(t)
	caller := h.open(t, "notes/b")
	caller.send(head{Op: "call", ID: "p1", Name: "notes.add", Version: version}, request("notes.add", "k"))
	if m := caller.expect("failed"); m.h.Code != "nobody" || m.h.ID != "p1" {
		t.Fatalf("%+v", m.h)
	}
	// Another app's operations are not in this page's grant.
	caller.send(head{Op: "call", ID: "p2", Name: "other.add", Version: version}, request("other.add", "k"))
	if m := caller.expect("failed"); m.h.Code != "refused" {
		t.Fatalf("%+v", m.h)
	}
	// A call that names no operation ends the connection.
	caller.send(head{Op: "call", ID: "p3", Name: "notes.*", Version: version}, nil)
	if !caller.gone() {
		t.Fatal("still open")
	}

	for _, first := range []head{
		{Op: "serve"},
		{Op: "hello", Token: "nobody/x"},
	} {
		if _, _, err := h.dial(t, first).Read(t.Context()); websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
			t.Fatalf("%+v: %v", first, err)
		}
	}

	// Numbers out of step end it too, and a line over 16 KiB.
	for _, bad := range []head{{N: 2, Op: "follow"}, {N: 1, Op: "follow", Text: strings.Repeat("x", maxHead)}} {
		pg := h.open(t, "notes/c")
		pg.write(bad, nil)
		if !pg.gone() {
			t.Fatalf("still open after %.80q", encode(bad, nil))
		}
	}
}

func TestHolderAsleepAndGone(t *testing.T) {
	h := newHost(t, func(p *Pages) { p.takeWait, p.grace = 300*time.Millisecond, 50*time.Millisecond })
	older := h.open(t, "notes/a")
	newer := h.open(t, "notes/c")
	caller := h.open(t, "notes/b")
	older.serve("add")
	newer.serve("add")

	// The newer holder is asked first. It doesn't take the call, so the
	// older one gets it, and only the one that took it gets the request.
	caller.send(head{Op: "call", ID: "p1", Name: "notes.add", Version: version}, request("notes.add", "k1"))
	o1 := newer.expect("offer")
	if c := newer.expect("cancel"); c.h.ID != o1.h.ID {
		t.Fatalf("%+v", c.h)
	}
	o2 := older.expect("offer")
	older.send(head{Op: "take", ID: o2.h.ID}, nil)
	newer.send(head{Op: "take", ID: o1.h.ID}, nil) // too late: nothing comes
	older.expect("run")
	older.send(head{Op: "result", ID: o2.h.ID}, []byte(`{}`))
	caller.expect("result")
	select {
	case m := <-newer.in:
		t.Fatalf("the late page got %+v", m.h)
	default:
	}

	// Neither takes it: every page passed it over.
	caller.send(head{Op: "call", ID: "p0", Name: "notes.add", Version: version}, request("notes.add", "k0"))
	for _, pg := range []*page{newer, older} {
		o := pg.expect("offer")
		if c := pg.expect("cancel"); c.h.ID != o.h.ID {
			t.Fatalf("%+v", c.h)
		}
	}
	if m := caller.expect("failed"); m.h.Code != "unavailable" || m.h.ID != "p0" {
		t.Fatalf("%+v", m.h)
	}

	// A holder that goes away while it runs a call: the caller learns the
	// call is lost, not that it failed.
	caller.send(head{Op: "call", ID: "p2", Name: "notes.add", Version: version}, request("notes.add", "k2"))
	o := newer.expect("offer")
	newer.send(head{Op: "take", ID: o.h.ID}, nil)
	newer.expect("run")
	_ = newer.c.CloseNow()
	if m := caller.expect("failed"); m.h.Code != "lost" {
		t.Fatalf("%+v", m.h)
	}

	// No page holds it.
	older.serve()
	caller.send(head{Op: "call", ID: "p3", Name: "notes.add", Version: version}, request("notes.add", "k3"))
	if m := caller.expect("failed"); m.h.Code != "nobody" {
		t.Fatalf("%+v", m.h)
	}
}

func TestResume(t *testing.T) {
	h := newHost(t)
	holder := h.open(t, "notes/a")
	caller := h.open(t, "notes/b")
	holder.serve("add")

	// The holder's connection drops before it acknowledges the offer. It
	// comes back to the same session and gets it again.
	holder.mu.Lock()
	holder.hold = true
	holder.mu.Unlock()
	caller.send(head{Op: "call", ID: "p1", Name: "notes.add", Version: version}, request("notes.add", "k1"))
	o := holder.expect("offer")
	_ = holder.c.CloseNow()
	<-holder.closed
	holder.mu.Lock()
	holder.hold = false
	holder.got--
	holder.mu.Unlock()
	holder.connect(h.url, "notes/a")
	again := holder.expect("offer")
	if again.h.ID != o.h.ID || again.h.N != o.h.N {
		t.Fatalf("%+v and %+v", o.h, again.h)
	}
	holder.send(head{Op: "take", ID: o.h.ID}, nil)
	holder.expect("run")
	holder.send(head{Op: "result", ID: o.h.ID}, []byte(`{"ok":1}`))
	if m := caller.expect("result"); string(m.body) != `{"ok":1}` {
		t.Fatalf("%s", m.body)
	}

	// Another page's identity can't take the session over.
	other := &page{t: t, session: holder.session}
	other.connect(h.url, "notes/z")
	if other.session == holder.session {
		t.Fatal("a session resumed under another token")
	}
}

func TestStreams(t *testing.T) {
	h := newHost(t)
	holder := h.open(t, "notes/a")
	caller := h.open(t, "notes/b")
	holder.serve("copy")

	data := bytes.Repeat([]byte("0123456789abcdef"), 50_000) // 800 kB, past the window both ways
	caller.send(head{Op: "call", ID: "p1", Name: "notes.copy", Version: version, Streams: []string{"in", "out"}}, request("notes.copy", "k"))
	o := holder.expect("offer")
	holder.send(head{Op: "take", ID: o.h.ID}, nil)
	run := holder.expect("run")
	if strings.Join(run.h.Streams, ",") != "in,out" {
		t.Fatalf("%+v", run.h)
	}

	// The caller sends its input within the room the host gives it. The
	// holder sends back what it gets, within the room it is given.
	var sentIn, hostReadIn, gotIn, sentOut, hostReadOut int64
	var echoed, result, queued []byte
	pending, ended, outEnded := data, false, false
	for result == nil {
		for len(pending) > 0 && sentIn-hostReadIn < window {
			k := min(len(pending), chunk, int(window-(sentIn-hostReadIn)))
			caller.send(head{Op: "data", ID: "p1", Stream: "in"}, pending[:k])
			pending, sentIn = pending[k:], sentIn+int64(k)
		}
		if len(pending) == 0 && !ended {
			caller.send(head{Op: "end", ID: "p1", Stream: "in"}, nil)
			ended = true
		}
		for len(queued) > 0 && sentOut-hostReadOut < window {
			k := min(len(queued), chunk, int(window-(sentOut-hostReadOut)))
			holder.send(head{Op: "data", ID: o.h.ID, Stream: "out"}, queued[:k])
			queued, sentOut = queued[k:], sentOut+int64(k)
		}
		if outEnded && len(queued) == 0 {
			holder.send(head{Op: "end", ID: o.h.ID, Stream: "out"}, nil)
			holder.send(head{Op: "result", ID: o.h.ID}, []byte(`{"copied":true}`))
			outEnded = false
		}
		select {
		case m := <-caller.in:
			switch m.h.Op {
			case "read":
				hostReadIn = m.h.Bytes
			case "data":
				echoed = append(echoed, m.body...)
				caller.send(head{Op: "read", ID: "p1", Stream: "out", Bytes: int64(len(echoed))}, nil)
			case "end":
			case "result":
				result = m.body
			default:
				t.Fatalf("caller got %+v", m.h)
			}
		case m := <-holder.in:
			switch m.h.Op {
			case "data":
				gotIn += int64(len(m.body))
				holder.send(head{Op: "read", ID: o.h.ID, Stream: "in", Bytes: gotIn}, nil)
				queued = append(queued, m.body...)
			case "read":
				hostReadOut = m.h.Bytes
			case "end":
				outEnded = true
			default:
				t.Fatalf("holder got %+v", m.h)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("stuck: in %d/%d, out %d/%d, echoed %d", sentIn, hostReadIn, sentOut, hostReadOut, len(echoed))
		}
	}
	if !bytes.Equal(echoed, data) || string(result) != `{"copied":true}` {
		t.Fatalf("echoed %d of %d bytes, result %s", len(echoed), len(data), result)
	}

	// One that sends more than a window ahead of what was read goes: here
	// nothing is, as no page took the call.
	caller.send(head{Op: "call", ID: "p2", Name: "notes.copy", Version: version, Streams: []string{"in"}}, request("notes.copy", "k2"))
	for range window / chunk {
		caller.send(head{Op: "data", ID: "p2", Stream: "in"}, data[:chunk])
	}
	caller.serve() // still here
	caller.send(head{Op: "data", ID: "p2", Stream: "in"}, data[:1])
	if !caller.gone() {
		t.Fatal("a page may stream more than it has room for")
	}
}

// A call's streams end with it. A holder that answers without ending its
// output still answers, with what it sent; the input the caller still sends
// reaches no one, and the holder hears it end.
func TestStreamsEndWithTheCall(t *testing.T) {
	h := newHost(t)
	holder := h.open(t, "notes/a")
	caller := h.open(t, "notes/b")
	holder.serve("copy")
	caller.send(head{Op: "call", ID: "p1", Name: "notes.copy", Version: version, Streams: []string{"in", "out"}}, request("notes.copy", "k"))
	o := holder.expect("offer")
	holder.send(head{Op: "take", ID: o.h.ID}, nil)
	holder.expect("run")
	caller.send(head{Op: "data", ID: "p1", Stream: "in"}, []byte("first"))
	if m := holder.expect("data"); string(m.body) != "first" {
		t.Fatalf("%+v %s", m.h, m.body)
	}
	holder.send(head{Op: "data", ID: o.h.ID, Stream: "out"}, []byte("partly"))
	holder.send(head{Op: "result", ID: o.h.ID}, []byte(`{"copied":false}`))
	var out []byte
	for {
		m := caller.next()
		if m.h.Op == "data" {
			out = append(out, m.body...)
		}
		if m.h.Op == "result" {
			if string(out) != "partly" || string(m.body) != `{"copied":false}` {
				t.Fatalf("%q %s", out, m.body)
			}
			break
		}
	}
	caller.send(head{Op: "data", ID: "p1", Stream: "in"}, []byte("late"))
	for {
		m := holder.next()
		if m.h.Op == "data" {
			t.Fatalf("input after the call: %s", m.body)
		}
		if m.h.Op == "end" && m.h.Stream == "in" {
			break
		}
	}
}

// A page's output reaches a slow caller whole, though the page went away once
// it had answered. A call that is over before then fails: its caller never
// takes a part for all of it.
func TestOutputWholeOrFailed(t *testing.T) {
	h := newHost(t)
	caller := h.open(t, "notes/b")
	const pieces = window/chunk + 2 // more than goes to a caller that hasn't read
	answered := func(call, by string) *session {
		holder := h.open(t, by)
		holder.serve("copy")
		caller.send(head{Op: "call", ID: call, Name: "notes.copy", Version: version, Streams: []string{"out"}}, request("notes.copy", "k"))
		o := holder.expect("offer")
		holder.send(head{Op: "take", ID: o.h.ID}, nil)
		holder.expect("run")
		var read int64
		for sent := int64(chunk); sent <= pieces*chunk; sent += chunk {
			for sent-read > window { // a page waits for room
				read = holder.expect("read").h.Bytes
			}
			holder.send(head{Op: "data", ID: o.h.ID, Stream: "out"}, make([]byte, chunk))
		}
		holder.send(head{Op: "result", ID: o.h.ID}, []byte(`{"copied":true}`))
		s := h.session(holder)
		for here := false; !here; runtime.Gosched() {
			s.mu.Lock()
			out := s.streams[o.h.ID+".out"]
			s.mu.Unlock()
			out.mu.Lock()
			here = out.err != nil // the answer ends the output
			out.mu.Unlock()
		}
		return s
	}

	answered("p1", "notes/a")
	caller.send(head{Op: "cancel", ID: "p1"}, nil)
	for m := caller.next(); m.h.Op != "failed"; m = caller.next() {
		if m.h.Op == "result" || m.h.Op == "end" && m.h.Text == "" {
			t.Fatalf("a part passed for the whole: %+v", m.h)
		}
	}

	answered("p2", "notes/c").end()
	var read int64
	for m := caller.next(); m.h.Op != "result"; m = caller.next() {
		if m.h.Op == "failed" {
			t.Fatalf("%+v", m.h)
		}
		if read += int64(len(m.body)); m.h.Op == "data" {
			caller.send(head{Op: "read", ID: "p2", Stream: "out", Bytes: read}, nil)
		}
	}
	if read != pieces*chunk {
		t.Fatalf("the caller got %d of %d bytes", read, pieces*chunk)
	}
}

func TestState(t *testing.T) {
	h := newHost(t)
	h.mu.Lock()
	h.state["notes"] = []byte(`{"type":"webapps.state.changed","data":{"etag":"1"}}`)
	h.state["other"] = []byte(`{"type":"webapps.state.changed","data":{"etag":"x"}}`)
	h.mu.Unlock()
	pg := h.open(t, "notes/a")
	other := h.open(t, "other/a")

	// A page that follows gets the state as it is, then each change, and
	// never another app's.
	pg.send(head{Op: "follow"}, nil)
	if m := pg.expect("state"); !strings.Contains(string(m.body), `"etag":"1"`) {
		t.Fatalf("%s", m.body)
	}
	other.send(head{Op: "follow"}, nil)
	other.expect("state")
	h.pages.Changed("notes", []byte(`{"etag":"2"}`))
	h.pages.Changed("other", []byte(`{"etag":"y"}`))
	if m := pg.expect("state"); string(m.body) != `{"etag":"2"}` || m.h.From != "" {
		t.Fatalf("%+v %s", m.h, m.body)
	}
	if m := other.expect("state"); string(m.body) != `{"etag":"y"}` {
		t.Fatalf("%s", m.body)
	}
}

func TestDeclareAndForget(t *testing.T) {
	h := newHost(t)
	holder := h.open(t, "notes/a")
	caller := h.open(t, "notes/b")
	if got := holder.serve("add", "copy", "gone"); got != "add,copy" {
		t.Fatalf("serving %q", got)
	}

	// An operation that is no longer declared is no longer answered.
	ops := declared(t)
	if err := h.pages.Declare("notes", ops[1:]); err != nil {
		t.Fatal(err)
	}
	if m := caller.expect("declared"); strings.Contains(string(m.body), `"notes.add"`) || !strings.Contains(string(m.body), `"notes.copy"`) {
		t.Fatalf("%s", m.body)
	}
	holder.expect("declared")
	caller.send(head{Op: "call", ID: "p1", Name: "notes.add", Version: version}, request("notes.add", "k"))
	if m := caller.expect("failed"); m.h.Code != "nobody" {
		t.Fatalf("%+v", m.h)
	}

	h.pages.Forget("notes")
	if !holder.gone() || !caller.gone() {
		t.Fatal("a page of a removed app is still connected")
	}
}

// One page can serve every operation an app may declare, whatever their names.
// An app whose operations take more than a message holds has none.
func TestServeAll(t *testing.T) {
	h := newHost(t)
	ops := make([]Operation, MaxOperations)
	names := make([]string, MaxOperations)
	for i := range ops {
		ops[i] = declared(t)[1]
		names[i] = fmt.Sprintf("%s%03d", strings.Repeat("a", 60), i)
		ops[i].Name = names[i]
	}
	if err := h.pages.Declare("notes", ops); err != nil {
		t.Fatal(err)
	}
	pg := h.open(t, "notes/a")
	if got := pg.serve(names...); got != strings.Join(names, ",") {
		t.Fatalf("serving %q", got)
	}
	for i := range ops {
		ops[i].Description = strings.Repeat("<", 2048) // six bytes each, as JSON
	}
	if err := h.pages.Declare("notes", ops); err == nil {
		t.Fatal("declared more than a page can be told")
	}
	if m := pg.expect("declared"); string(m.body) != "[]" {
		t.Fatalf("declared %d bytes", len(m.body))
	}
	if got := pg.serve(names...); got != "" {
		t.Fatalf("serving %q", got)
	}
}

// dial is a page that says first and reads nothing yet.
func (h *host) dial(t *testing.T, first head) *websocket.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	c, res, err := websocket.Dial(ctx, h.url, &websocket.DialOptions{Subprotocols: []string{Protocol}})
	if res != nil && res.Body != nil {
		_ = res.Body.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.CloseNow() })
	if err := c.Write(ctx, websocket.MessageBinary, encode(first, nil)); err != nil {
		t.Fatal(err)
	}
	return c
}

// quiet is a page that reads its welcome and nothing more, as one asleep.
func (h *host) quiet(t *testing.T, token string) *websocket.Conn {
	t.Helper()
	c := h.dial(t, head{Op: "hello", Token: token})
	if _, _, err := c.Read(t.Context()); err != nil {
		t.Fatal(err)
	}
	return c
}

// Removing an app waits for none of its pages: one asleep doesn't answer its
// close, and hears of it when it wakes.
func TestForgetWaitsForNoPage(t *testing.T) {
	h := newHost(t)
	var pages []*websocket.Conn
	for range 3 {
		pages = append(pages, h.quiet(t, "notes/a"))
	}
	start := time.Now()
	h.pages.Forget("notes")
	if waited := time.Since(start); waited > 2*time.Second {
		t.Fatalf("waited %v", waited)
	}
	for _, c := range pages {
		var err error
		for err == nil {
			_, _, err = c.Read(t.Context())
		}
		if code := websocket.CloseStatus(err); code != websocket.StatusNormalClosure {
			t.Fatalf("closed with %d: %v", code, err)
		}
	}
}

// What a page leaves unacknowledged ends its own session, and what one app's
// pages leave together ends theirs, but no other app's. Past what all may
// leave together, the next to be sent anything goes.
func TestUnacked(t *testing.T) {
	h := newHost(t)
	notes, slow, full, beside := h.open(t, "notes/a"), h.open(t, "other/c"), h.open(t, "other/a"), h.open(t, "other/b")
	many := h.open(t, "other/d")
	keep := func(pg *page, n int) *session {
		s := h.session(pg)
		s.mu.Lock()
		s.holdLocked(n)
		s.mu.Unlock()
		return s
	}
	keep(slow, maxUnackedSize)
	slow.send(head{Op: "serve"}, nil)
	if !slow.gone() {
		t.Fatal("a page may keep more than its share")
	}
	waiting := h.session(many)
	waiting.mu.Lock()
	waiting.out = slices.Repeat([]unacked{{n: math.MaxUint64}}, maxUnacked)
	waiting.mu.Unlock()
	many.send(head{Op: "serve"}, nil)
	if !many.gone() {
		t.Fatal("a page may have more messages waiting than its share")
	}
	if got := beside.serve("add"); got != "add" {
		t.Fatalf("serving %q beside a page that keeps too much", got)
	}
	s := keep(full, maxAppUnacked)
	if got := notes.serve("add"); got != "add" {
		t.Fatalf("serving %q", got)
	}
	beside.send(head{Op: "serve"}, nil)
	if !beside.gone() {
		t.Fatal("one app's pages may keep more than its share")
	}
	h.pages.Forget("other")
	if !full.gone() || s.app.unacked.Load() != 0 {
		t.Fatalf("%d bytes still counted for an app that is gone", s.app.unacked.Load())
	}
	h.pages.unacked.Add(maxAllUnacked)
	notes.send(head{Op: "serve"}, nil)
	if !notes.gone() {
		t.Fatal("all pages together may keep more than their share")
	}
}

// One caller's pages leave room for another's, and one app's for another's,
// until there are as many as there may be in all.
func TestSessions(t *testing.T) {
	h := newHost(t)
	fill := func(token string, n int) {
		for range n {
			h.quiet(t, token)
		}
	}
	refused := func(token string) {
		t.Helper()
		_, _, err := h.dial(t, head{Op: "hello", Token: token}).Read(t.Context())
		if websocket.CloseStatus(err) != websocket.StatusTryAgainLater {
			t.Fatalf("one more for %s: %v", token, err)
		}
	}
	fill("notes/a", callerSessions)
	refused("notes/a")
	fill("notes/b", appSessions-callerSessions)
	refused("notes/c")
	h.open(t, "other/a")
	h.pages.mu.Lock()
	for i := len(h.pages.byID); i < maxSessions; i++ {
		h.pages.byID[fmt.Sprint(i)] = &session{done: make(chan struct{}), app: &appOps{}, p: h.pages}
	}
	h.pages.mu.Unlock()
	refused("other/b")
}

// Calls that are given up as they are made don't end the session of a page
// that is away.
func TestGivenUpCalls(t *testing.T) {
	h := newHost(t)
	holder := h.open(t, "notes/a")
	holder.serve("copy")
	_ = holder.c.CloseNow()
	<-holder.closed
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for range maxUnacked {
		if _, err := h.pages.Call(ctx, CallGrant("notes", "copy"), "notes", "copy", "stamp-b", request("notes.copy", "k")); err == nil {
			t.Fatal("a call nobody took succeeded")
		}
	}
	session := holder.session
	if holder.connect(h.url, "notes/a"); holder.session != session {
		t.Fatal("the page's session ended")
	}
}

// Two pages that serve the same operation, as two devices may: each call
// runs once.
func TestEachCallRunsOnce(t *testing.T) {
	h := newHost(t)
	a := h.open(t, "notes/a")
	c := h.open(t, "notes/c")
	caller := h.open(t, "notes/b")
	a.serve("add")
	c.serve("add")

	const calls = 40
	for i := range calls {
		id := "p" + strings.Repeat("n", i+1)
		caller.send(head{Op: "call", ID: id, Name: "notes.add", Version: version}, request("notes.add", id))
	}
	offers, results := 0, 0
	answer := func(pg *page, m msg) {
		switch m.h.Op {
		case "offer":
			offers++
			pg.send(head{Op: "take", ID: m.h.ID}, nil)
		case "run":
			pg.send(head{Op: "result", ID: m.h.ID}, []byte(`{}`))
		default:
			t.Fatalf("%+v", m.h)
		}
	}
	for results < calls {
		select {
		case m := <-a.in:
			answer(a, m)
		case m := <-c.in:
			answer(c, m)
		case m := <-caller.in:
			if m.h.Op != "result" {
				t.Fatalf("%+v", m.h)
			}
			results++
		case <-time.After(10 * time.Second):
			t.Fatalf("%d results, %d offers", results, offers)
		}
	}
	if offers != calls {
		t.Fatalf("%d calls ran %d times", calls, offers)
	}
}

// A page does what its grant names and nothing else: one that may call copy
// serves nothing, follows nothing and calls nothing else; a caller from
// outside the pages likewise.
func TestGrants(t *testing.T) {
	h := newHost(t)
	h.mu.Lock()
	h.state["notes"] = []byte(`{"type":"webapps.state.changed"}`)
	h.mu.Unlock()
	holder := h.open(t, "notes/a")
	reader := h.open(t, "notes/reader")
	if got := holder.serve("add", "copy"); got != "add,copy" {
		t.Fatalf("the app's page serves %q", got)
	}
	if got := reader.serve("add", "copy"); got != "" {
		t.Fatalf("a page that may only call serves %q", got)
	}
	reader.send(head{Op: "follow"}, nil)
	reader.send(head{Op: "call", ID: "p1", Name: "notes.add", Version: version}, request("notes.add", "k"))
	if m := reader.expect("failed"); m.h.Code != "refused" || m.h.ID != "p1" {
		t.Fatalf("add: %+v (the state came first if it was followed)", m.h)
	}
	reader.send(head{Op: "call", ID: "p2", Name: "notes.copy", Version: version}, request("notes.copy", "k"))
	o := holder.expect("offer")
	holder.send(head{Op: "take", ID: o.h.ID}, nil)
	holder.expect("run")
	holder.send(head{Op: "result", ID: o.h.ID}, []byte(`{}`))
	if m := reader.expect("result"); m.h.ID != "p2" {
		t.Fatalf("copy: %+v", m.h)
	}
	h.pages.Changed("notes", []byte(`{"type":"webapps.state.changed","n":2}`))
	reader.send(head{Op: "call", ID: "p3", Name: "notes.add", Version: version}, request("notes.add", "k"))
	if m := reader.expect("failed"); m.h.ID != "p3" {
		t.Fatalf("a change reached a page that may not follow: %+v %s", m.h, m.body)
	}

	ctx := t.Context()
	for _, g := range []Grant{{}, CallGrant("notes", "copy"), AppGrant("other")} {
		if _, err := h.pages.Call(ctx, g, "notes", "add", "stamp-outside", request("notes.add", "k")); err == nil {
			t.Errorf("%+v called notes.add", g)
		} else if code, _ := Failed(err); code != "refused" {
			t.Errorf("%+v: %v", g, err)
		}
	}
}

// One caller has at most maxCallerOps calls under way; the next is refused
// as busy, and another caller isn't held back, not at the same page either.
func TestCallerLimit(t *testing.T) {
	h := newHost(t)
	holder := h.open(t, "notes/a")
	holder.serve("copy")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	grant := CallGrant("notes", "copy")
	done := make(chan error, maxCallerOps)
	for range maxCallerOps {
		go func() {
			_, err := h.pages.Call(ctx, grant, "notes", "copy", "stamp-busy", request("notes.copy", "k"))
			done <- err
		}()
	}
	for runs := 0; runs < maxCallerOps; {
		switch m := holder.next(); m.h.Op {
		case "offer":
			holder.send(head{Op: "take", ID: m.h.ID}, nil)
		case "run":
			runs++
		default:
			t.Fatalf("%+v", m.h)
		}
	}
	if _, err := h.pages.Call(ctx, grant, "notes", "copy", "stamp-busy", request("notes.copy", "k")); err == nil {
		t.Fatal("one more call went")
	} else if code, _ := Failed(err); code != "busy" {
		t.Fatal(err)
	}
	other := make(chan error, 1)
	go func() {
		_, err := h.pages.Call(ctx, grant, "notes", "copy", "stamp-other", request("notes.copy", "k"))
		other <- err
	}()
	o := holder.expect("offer")
	holder.send(head{Op: "take", ID: o.h.ID}, nil)
	holder.expect("run")
	holder.send(head{Op: "result", ID: o.h.ID}, []byte(`{}`))
	if err := <-other; err != nil {
		t.Fatalf("another caller: %v", err)
	}
	// A page with as many waiting as it may have is passed over: it hears
	// nothing of one more, not even that it was given up.
	s := h.session(holder)
	s.mu.Lock()
	for i := len(s.offers); i < maxPageOps; i++ {
		s.offers[fmt.Sprint(i)] = &offer{}
	}
	s.mu.Unlock()
	given, up := context.WithCancel(ctx)
	up()
	_, err := h.pages.Call(given, grant, "notes", "copy", "stamp-other", request("notes.copy", "k"))
	if code, _ := Failed(err); code != "unavailable" {
		t.Fatalf("one more for a page that is full: %v", err)
	}
	cancel()
	for range maxCallerOps {
		if err := <-done; err == nil {
			t.Error("a call went on after it was cancelled")
		}
	}
}
