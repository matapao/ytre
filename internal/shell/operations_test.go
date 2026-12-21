package shell

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/matapao/ytre/internal/operations"
	"github.com/matapao/ytre/internal/web"
)

// opPage is an app's page on its operations connection, as operations.js
// speaks it.
type opPage struct {
	t    *testing.T
	ws   *websocket.Conn
	sent int
}

type opMsg struct {
	Op      string   `json:"op"`
	N       int      `json:"n,omitempty"`
	ID      string   `json:"id,omitempty"`
	Name    string   `json:"name,omitempty"`
	Names   []string `json:"names,omitempty"`
	Code    string   `json:"code,omitempty"`
	Version string   `json:"version,omitempty"`
	From    string   `json:"from,omitempty"`
	Session string   `json:"session,omitempty"`
	Token   string   `json:"token,omitempty"`
	Got     *int     `json:"got,omitempty"`
	body    []byte
}

func opDial(t *testing.T, e *shellEnv, app, origin string) (*websocket.Conn, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	url := "ws://" + strings.TrimPrefix(e.s.appOrigin(app), "http://") + web.Operations
	ws, res, err := websocket.Dial(ctx, url, &websocket.DialOptions{HTTPClient: localRoomClient(t, e),
		Subprotocols: []string{operations.Protocol}, HTTPHeader: http.Header{"Origin": {origin}}})
	if res != nil && res.Body != nil {
		_ = res.Body.Close()
	}
	if err != nil {
		if res == nil {
			t.Fatal(err)
		}
		return nil, res.StatusCode
	}
	t.Cleanup(func() { _ = ws.CloseNow() })
	return ws, 101
}

func (p *opPage) write(m opMsg) {
	p.t.Helper()
	line, _ := json.Marshal(m)
	if err := p.ws.Write(p.t.Context(), websocket.MessageBinary, append(append(line, '\n'), m.body...)); err != nil {
		p.t.Fatal(err)
	}
}

func (p *opPage) send(m opMsg) {
	p.t.Helper()
	p.sent++
	m.N = p.sent
	p.write(m)
}

func (p *opPage) read() opMsg {
	p.t.Helper()
	ctx, cancel := context.WithTimeout(p.t.Context(), 10*time.Second)
	defer cancel()
	for {
		_, b, err := p.ws.Read(ctx)
		if err != nil {
			p.t.Fatal(err)
		}
		line, body, _ := bytes.Cut(b, []byte{'\n'})
		var m opMsg
		if err := json.Unmarshal(line, &m); err != nil {
			p.t.Fatal(err)
		}
		if m.Op == "ack" {
			continue
		}
		m.body = body
		return m
	}
}

func (p *opPage) expect(op string) opMsg {
	p.t.Helper()
	m := p.read()
	if m.Op != op {
		p.t.Fatalf("got %+v %s, want %s", m, m.body, op)
	}
	return m
}

// opOpen opens app's page's connection with its token, past its welcome
// and the operations it may call.
func opOpen(t *testing.T, e *shellEnv, app string) (*opPage, string) {
	t.Helper()
	ws, st := opDial(t, e, app, e.s.appOrigin(app))
	if st != 101 {
		t.Fatalf("connecting: %d", st)
	}
	p := &opPage{t: t, ws: ws}
	got := 0
	p.write(opMsg{Op: "hello", Token: e.s.appToken(app), Got: &got})
	p.expect("welcome")
	return p, string(p.expect("declared").body)
}

func installNotes(t *testing.T, e *shellEnv) {
	t.Helper()
	src := t.TempDir()
	app := `{"id":"notes","name":"Notes","version":"1.0.0","operations":[
		{"name":"add","description":"Adds a note.","inputSchema":{"type":"object","properties":{"text":{"type":"string"},"idempotencyKey":{"type":"string"}},"required":["text","idempotencyKey"]},
		 "outputSchema":{"type":"object","properties":{"count":{"type":"integer"}}},"annotations":{"destructiveHint":false,"openWorldHint":false}}]}`
	for name, body := range map[string]string{"app.json": app, "index.html": "<p>notes</p>"} {
		if err := os.WriteFile(filepath.Join(src, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := installFolder(e.data, src, nil); err != nil {
		t.Fatal(err)
	}
	if err := e.s.reloadApp("notes"); err != nil {
		t.Fatal(err)
	}
}

// An app's pages serve and call its operations on their own origin, with
// its token, and the bytes of a call arrive as they were sent. A page that
// follows the app's state hears each change, stamped with an opaque name
// for who made it.
func TestOperations(t *testing.T) {
	e := newShell(t)
	installNotes(t, e)
	notes := e.s.appOrigin("notes")

	// The client is served on the app's origin.
	req, _ := http.NewRequestWithContext(t.Context(), "GET", notes+web.OperationsModule, nil)
	res, err := localRoomClient(t, e).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != 200 || !strings.Contains(string(b), "export async function call") {
		t.Fatalf("operations.js: %d", res.StatusCode)
	}

	// Only the app's own page, with its own token.
	if _, st := opDial(t, e, "notes", e.s.appOrigin("demo")); st != 403 {
		t.Fatalf("another app's page: %d", st)
	}
	for _, token := range []string{"", e.s.appToken("demo"), e.s.token} {
		ws, _ := opDial(t, e, "notes", notes)
		got := 0
		p := &opPage{t: t, ws: ws}
		p.write(opMsg{Op: "hello", Token: token, Got: &got})
		if _, _, err := ws.Read(t.Context()); websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
			t.Fatalf("token %q: %v", token, err)
		}
	}

	holder, declared := opOpen(t, e, "notes")
	if !strings.Contains(declared, `"name":"notes.add"`) {
		t.Fatalf("declared %s", declared)
	}
	caller, _ := opOpen(t, e, "notes")
	holder.send(opMsg{Op: "serve", Names: []string{"add"}})
	if s := holder.expect("serving"); strings.Join(s.Names, ",") != "add" {
		t.Fatalf("serving %v", s.Names)
	}

	body := []byte(`{"jsonrpc":"2.0","id":9007199254740993,"method":"tools/call","params":{"name":"notes.add","arguments":{"text":"x", "idempotencyKey":"k"}}}`)
	caller.send(opMsg{Op: "call", ID: "p1", Name: "notes.add", Version: "2026-07-28", body: body})
	o := holder.expect("offer")
	holder.send(opMsg{Op: "take", ID: o.ID})
	run := holder.expect("run")
	if sha256.Sum256(run.body) != sha256.Sum256(body) || run.Name != "notes.add" || run.From == "" {
		t.Fatalf("run %+v %s", run, run.body)
	}
	answer := []byte(`{"jsonrpc":"2.0","id":9007199254740993,"result":{"resultType":"complete","content":[],"structuredContent":{"count":1}}}`)
	holder.send(opMsg{Op: "result", ID: o.ID, body: answer})
	if r := caller.expect("result"); !bytes.Equal(r.body, answer) {
		t.Fatalf("result %s", r.body)
	}

	// The document's state: as it is, then each change.
	caller.send(opMsg{Op: "follow"})
	first := caller.expect("state")
	var ev struct {
		Type, Subject, From string
		Data                struct{ Etag string }
	}
	if err := json.Unmarshal(first.body, &ev); err != nil || ev.Type != operations.StateChanged || ev.Subject != "document" || ev.From != "" {
		t.Fatalf("first %s", first.body)
	}
	before := ev.Data.Etag
	if res, b := e.do("PUT", "/shell/apps/notes/state", `{"notes":["x"]}`, e.as("notes", map[string]string{"If-Match": before})); res.StatusCode != 204 {
		t.Fatalf("save: %d %s", res.StatusCode, b)
	}
	changed := caller.expect("state")
	if err := json.Unmarshal(changed.body, &ev); err != nil || ev.Data.Etag == before || ev.From == "" ||
		strings.Contains(ev.From, "notes") || strings.Contains(ev.From, "here") {
		t.Fatalf("change %s", changed.body)
	}
}

// A page's live socket outlives the request that opened it: what keeps it
// usable is the device's state, never that request.
func TestLiveAppOutlivesItsRequest(t *testing.T) {
	r := newRemote(t)
	code, _ := r.code()
	if st := r.pair(code); st != 303 {
		t.Fatalf("pair: %d", st)
	}
	id := r.approve()
	r.s.remote.mu.Lock()
	device := r.s.remote.devices[id]
	r.s.remote.mu.Unlock()
	ctx, cancel := context.WithCancel(context.WithValue(t.Context(), deviceKey{}, device))
	req := httptest.NewRequestWithContext(ctx, "GET", web.Operations, nil)
	req.Host = strings.TrimPrefix(r.s.appOrigin("demo"), "http://")
	live := r.s.liveApp(req, "demo")
	cancel()
	if !live.current() {
		t.Fatal("ended with its request")
	}
	if res, _ := r.do("PUT", "/shell/remote/devices/"+id, `{"revision":2,"apps":["other"]}`, nil); res.StatusCode != 204 {
		t.Fatalf("scope: %d", res.StatusCode)
	}
	if live.current() {
		t.Fatal("current for a device that may no longer open the app")
	}
}

// A paired device's page connects through it with the device's token,
// never the app's own.
func TestOperationsOnDevice(t *testing.T) {
	r := newRemote(t)
	code, _ := r.code()
	if st := r.pair(code); st != 303 {
		t.Fatalf("pair: %d", st)
	}
	id := r.approve()
	if r.open("demo") != remoteName {
		t.Fatal("opening demo")
	}
	device := *r.device
	device.Timeout = 0 // the socket's context ends it
	dial := func(origin string) (*websocket.Conn, int) {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		ws, res, err := websocket.Dial(ctx, "wss://"+remoteName+web.Operations, &websocket.DialOptions{HTTPClient: &device,
			Subprotocols: []string{operations.Protocol}, HTTPHeader: http.Header{"Origin": {origin}}})
		if res != nil && res.Body != nil {
			_ = res.Body.Close()
		}
		if err != nil {
			if res == nil {
				t.Fatal(err)
			}
			return nil, res.StatusCode
		}
		t.Cleanup(func() { _ = ws.CloseNow() })
		return ws, 101
	}
	if _, st := dial("https://evil.example"); st != 403 {
		t.Fatalf("another origin: %d", st)
	}
	token := r.s.remote.deviceToken(id, "demo", false)
	for _, wrong := range []string{r.s.appToken("demo"), ""} {
		ws, st := dial("https://" + remoteName)
		if st != 101 {
			t.Fatalf("connecting: %d", st)
		}
		got := 0
		(&opPage{t: t, ws: ws}).write(opMsg{Op: "hello", Token: wrong, Got: &got})
		if _, _, err := ws.Read(t.Context()); websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
			t.Fatalf("token %q: %v", wrong, err)
		}
	}
	ws, _ := dial("https://" + remoteName)
	p := &opPage{t: t, ws: ws}
	got := 0
	p.write(opMsg{Op: "hello", Token: token, Got: &got})
	session := p.expect("welcome").Session
	if d := p.expect("declared"); string(d.body) != "[]" {
		t.Fatalf("declared %s", d.body)
	}
	p.send(opMsg{Op: "follow"})
	got = p.expect("state").N

	// The page comes back on another connection, after the first one's
	// request has ended, and its session goes on.
	_ = ws.CloseNow()
	ws, _ = dial("https://" + remoteName)
	p.ws = ws
	p.write(opMsg{Op: "hello", Token: token, Session: session, Got: &got})
	if w := p.expect("welcome"); w.Session != session {
		t.Fatalf("resumed as %q, want %q", w.Session, session)
	}
	p.send(opMsg{Op: "serve", Names: []string{}})
	p.expect("serving")

	// A device that may no longer open the app loses its connection.
	if res, _ := r.do("PUT", "/shell/remote/devices/"+id, `{"revision":2,"apps":["other"]}`, nil); res.StatusCode != 204 {
		t.Fatalf("scope: %d", res.StatusCode)
	}
	r.save("demo", `{"after":true}`)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	for {
		if _, _, err := ws.Read(ctx); err != nil {
			if ctx.Err() != nil {
				t.Fatal("still connected")
			}
			break
		}
	}
}
