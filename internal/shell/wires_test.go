package shell

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/matapao/indre/mount"
	"github.com/matapao/indre/wire"
	"github.com/matapao/ytre/internal/web"
)

func dialWires(t *testing.T, e *shellEnv, app string, origins ...string) *websocket.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	h := http.Header{}
	for _, origin := range origins {
		h.Add("Origin", origin)
	}
	ws, res, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(e.base, "http")+web.Wires, &websocket.DialOptions{
		Host: strings.TrimPrefix(e.s.appOrigin(app), "http://"), Subprotocols: []string{wire.Protocol}, HTTPHeader: h,
	})
	if res != nil && res.Body != nil {
		_ = res.Body.Close()
	}
	if err != nil {
		if res == nil || res.StatusCode != 403 {
			t.Fatalf("upgrade: %v", err)
		}
		return nil
	}
	t.Cleanup(func() { _ = ws.CloseNow() })
	return ws
}

func bindSubjects(t *testing.T, e *shellEnv, app, token string) *websocket.Conn {
	t.Helper()
	return bindRequest(t, e, app, map[string]any{"token": token, "names": []string{"pad.1", "pad.*"}})
}

func bindRequest(t *testing.T, e *shellEnv, app string, request any) *websocket.Conn {
	t.Helper()
	ws := dialWires(t, e, app, e.s.appOrigin(app))
	if ws == nil {
		t.Fatal("valid app refused")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	b, _ := json.Marshal(request)
	if err := ws.Write(ctx, websocket.MessageText, b); err != nil {
		t.Fatal(err)
	}
	kind, answer, err := ws.Read(ctx)
	if err != nil {
		if ctx.Err() != nil {
			t.Fatal(ctx.Err())
		}
		return nil
	}
	if kind != websocket.MessageText || string(answer) != "ok" {
		t.Fatal("unexpected binding response")
	}
	return ws
}

// A credit and a delivered copy on the wildcard are a barrier. No timers
// or absence checks are needed to catch a message leaking to another app.
func cycleWire(t *testing.T, ws *websocket.Conn, marker byte) {
	t.Helper()
	if ws == nil {
		t.Fatal("binding failed")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := ws.Write(ctx, websocket.MessageBinary, []byte{1, 0, 1, marker}); err != nil {
		t.Fatal(err)
	}
	for _, want := range [][]byte{{1, 8, 2, 128, 8}, {2, 0, 1, marker}} {
		kind, b, err := ws.Read(ctx)
		if err != nil || kind != websocket.MessageBinary || !bytes.Equal(b, want) {
			t.Fatalf("unexpected delivery %x, want %x, err %v", b, want, err)
		}
	}
}

func replaceWireApp(t *testing.T, e *shellEnv) {
	t.Helper()
	pkg := string(zipOf(t, map[string]string{"demo/app.json": `{"id":"demo","name":"Replacement"}`, "demo/index.html": "<p>new</p>"}))
	st, got := e.offer(t, pkg, map[string]string{"Content-Type": "application/octet-stream"})
	if st != 200 || got.Offer == nil {
		t.Fatal("offer failed")
	}
	if res, _ := e.do("POST", "/shell/offers/"+got.Offer.ID, `{"keep":false,"confirmReplace":true}`, asJSON); res.StatusCode != 200 {
		t.Fatalf("replace: %d", res.StatusCode)
	}
}

func TestWireIsolation(t *testing.T) {
	e := newShell(t)
	installAnother(t, e, `{"id":"other","name":"Other"}`)
	foreign := newShell(t) // Same owner token and app ID, different profile.
	o := e.s.appOrigin("demo")
	for _, origins := range [][]string{nil, {""}, {"null"}, {e.s.appOrigin("other")}, {foreign.s.appOrigin("demo")}, {o, o}} {
		if dialWires(t, e, "demo", origins...) != nil {
			t.Fatalf("accepted origins %q", origins)
		}
	}
	for _, bad := range []string{"", e.token, e.s.appToken("other"), foreign.s.appToken("demo")} {
		if bindSubjects(t, e, "demo", bad) != nil {
			t.Fatal("accepted foreign credentials")
		}
	}
	// A request from outside that no device made, as at a public name, has
	// local values for its host, origin and address. It is still refused.
	r := httptest.NewRequestWithContext(context.WithValue(t.Context(), pageOriginKey{}, "https://device.invalid"), "GET", o+web.Wires, nil)
	r.RemoteAddr = "127.0.0.1:1"
	r.Header.Set("Origin", o)
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, r)
	if rec.Code != 403 {
		t.Fatalf("forwarded request: %d", rec.Code)
	}
	pending := dialWires(t, e, "demo", o)
	if pending == nil {
		t.Fatal("valid upgrade refused")
	}
	oldToken := e.s.appToken("demo")
	a := bindSubjects(t, e, "demo", oldToken)
	b := bindSubjects(t, e, "other", e.s.appToken("other"))
	// A wire and a connector instance can have the same local name in
	// both installations. Only a connector grant permits allocation.
	c := tenantConnector(t, e, yours, "https://books.example")
	body := `{"kind":"connector","name":"pad.1","target":"` + c.Tools[0].GraphName + `"}`
	e.resource("demo", "POST", "", body, 400)
	shareBooks(t, e, c, []string{"demo", "other"})
	own := e.s.resourceScope("demo").Identity(e.allocate("demo", body))
	peer := e.s.resourceScope("other").Identity(e.allocate("other", body))
	cycleWire(t, a, 'A')
	cycleWire(t, b, 'B')
	cycleWire(t, a, 'C')

	replaceWireApp(t, e)
	if e.s.resources.Lookup(own) != nil || e.s.resources.Lookup(peer) == nil {
		t.Fatal("replacement retired the wrong connector instances")
	}
	e.resource("demo", "POST", "", body, 400)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if _, _, err := a.Read(ctx); err == nil || ctx.Err() != nil {
		t.Fatal("old app was not disconnected")
	}
	// A socket opened on the old origin must not bind even with the
	// replacement's token. Test the race with the actual installer.
	binding, _ := json.Marshal(map[string]any{"token": e.s.appToken("demo"), "names": []string{"pad.1"}})
	if err := pending.Write(ctx, websocket.MessageText, binding); err != nil {
		t.Fatal(err)
	}
	if _, _, err := pending.Read(ctx); err == nil || ctx.Err() != nil {
		t.Fatal("stale origin admitted after replacement")
	}
	if bindSubjects(t, e, "demo", oldToken) != nil {
		t.Fatal("old token reached replacement")
	}
	cycleWire(t, bindSubjects(t, e, "demo", e.s.appToken("demo")), 'D')
	cycleWire(t, b, 'E')
}

func TestWireClient(t *testing.T) {
	e := newShell(t)
	origin := e.s.appOrigin("demo")
	// Node supplies no browser Origin. This loopback adapter supplies it
	// together with the app Host without relying on host name resolution.
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("Origin", origin)
		r.Host = strings.TrimPrefix(origin, "http://")
		e.h.ServeHTTP(w, r)
	}))
	defer proxy.Close()
	config, _ := json.Marshal([]string{"ws" + strings.TrimPrefix(proxy.URL, "http") + web.Wires, origin, e.s.appToken("demo")})
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "testdata/wire-client.mjs")
	cmd.Stdin = bytes.NewReader(config)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("wire client: %v %s", err, b)
	}
}

// A page cannot add a tool target to a wire, choose its own approvals
// or bypass the turn's permission checks.
func checkPageToolRefused(t *testing.T, e *shellEnv) {
	t.Helper()
	for _, kind := range []string{"service", "graph"} {
		if bindRequest(t, e, "demo", map[string]any{
			"token":    e.s.appToken("demo"),
			"bindings": []any{map[string]string{"target": kind, "name": "demo_send"}},
		}) != nil {
			t.Fatalf("accepted direct %s mount", kind)
		}
	}
	if len(e.s.srv.Waiting()) != 0 {
		t.Fatal("page started a tool call")
	}
}

func TestWireApprovals(t *testing.T) {
	e := newShell(t)
	installAnother(t, e, `{"id":"other","name":"Other"}`)
	installAnother(t, e, `{"id":"third","name":"Third"}`)
	open := func(app string, b mount.Binding) *websocket.Conn {
		return bindRequest(t, e, app, map[string]any{"token": e.s.appToken(app), "bindings": []mount.Binding{b}})
	}
	target := mount.Binding{Name: "score", From: "demo", Resource: "game.score"}
	source := open("demo", mount.Binding{Name: target.Resource, Export: true})
	if source == nil || open("other", target) != nil {
		t.Fatal("export was not private by default")
	}
	grant := mount.Approval{From: e.s.wireHost("demo"), Resource: target.Resource, To: e.s.wireHost("other")}
	// Only this test writes a decision on the person's behalf.
	replace := func(approved ...mount.Approval) {
		t.Helper()
		a := &e.s.wires
		a.mu.Lock()
		defer a.mu.Unlock()
		if err := a.replaceLocked(approved); err != nil {
			t.Fatal(err)
		}
	}
	replace(grant)
	if open("third", target) != nil || open("other", mount.Binding{Name: "score", From: "demo", Resource: "game.extra"}) != nil {
		t.Fatal("a different app or resource inherited the grant")
	}
	dst := open("other", target)
	if dst == nil {
		t.Fatal("approved binding refused")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	packet := []byte{1, 0, 1, 42}
	if err := source.Write(ctx, websocket.MessageBinary, packet); err != nil {
		t.Fatal(err)
	}
	if _, got, err := dst.Read(ctx); err != nil || !bytes.Equal(got, packet) {
		t.Fatal("approved resource missing", err)
	}
	var restarted wireAccess
	if err := restarted.load(e.s); err != nil {
		t.Fatal(err)
	}
	defer restarted.Close()
	resolved := target
	resolved.From = grant.From
	if _, err := restarted.OpenWith(grant.To, []mount.Binding{resolved}); err != nil {
		t.Fatal("grant lost on restart", err)
	}
	replace()
	if _, _, err := dst.Read(ctx); err == nil || ctx.Err() != nil || open("other", target) != nil {
		t.Fatal("import survived revocation")
	}
	var after wireAccess
	if err := after.load(e.s); err != nil {
		t.Fatal(err)
	}
	defer after.Close()
	if _, err := after.OpenWith(grant.To, []mount.Binding{resolved}); err == nil {
		t.Fatal("revoked grant returned on restart")
	}
	replace(grant)
	receiver := open("other", target)
	if receiver == nil {
		t.Fatal("approved receiver missing")
	}
	replaceWireApp(t, e)
	if _, _, err := receiver.Read(ctx); err == nil || ctx.Err() != nil || open("other", target) != nil {
		t.Fatal("new app inherited the previous export")
	}
	var cleaned []mount.Approval
	b, err := os.ReadFile(e.s.wires.file)
	if err != nil || json.Unmarshal(b, &cleaned) != nil || len(cleaned) != 0 {
		t.Fatal("retired approval left on disk")
	}
}

func TestWireGrantFile(t *testing.T) {
	e := newShell(t)
	installAnother(t, e, `{"id":"other","name":"Other"}`)
	file := e.s.wires.file
	const fields = `"from":"demo","to":"other","resource":"score"`
	for _, bad := range []string{
		`[{` + fields + `,"approved":false}]`,
		`[{` + fields + `,"resource":"extra"}]`,
		`[{` + fields + `,"From":"third"}]`,
		`[{` + fields + `},{` + fields + `}]`,
		`[{` + fields + `}] []`,
	} {
		if err := writeAtomic(file, []byte(bad)); err != nil {
			t.Fatal(err)
		}
		var restarted wireAccess
		if err := restarted.load(e.s); err == nil {
			t.Fatal("malformed approval accepted")
		}
		restarted.Close()
	}
	future := e.s.browserHost("future", appMeta{})
	other := e.s.wireHost("other")
	current := mount.Approval{From: e.s.wireHost("demo"), Resource: "score", To: other}
	raw, _ := json.Marshal([]mount.Approval{{From: future, Resource: "score", To: other}, current})
	if err := writeAtomic(file, raw); err != nil {
		t.Fatal(err)
	}
	var early wireAccess
	if err := early.load(e.s); err != nil {
		t.Fatal(err)
	}
	defer early.Close()
	saved, err := readWireApprovals(file)
	if err != nil || len(saved) != 1 || saved[0] != current {
		t.Fatalf("expected only the current grant on disk after cleanup: %v", err)
	}
	installAnother(t, e, `{"id":"future","name":"Future"}`)
	var late wireAccess
	if err := late.load(e.s); err != nil {
		t.Fatal(err)
	}
	defer late.Close()
	for _, a := range []*wireAccess{&early, &late} {
		if _, err := a.OpenWith(other, []mount.Binding{{From: future, Resource: "score", Name: "x"}}); err == nil {
			t.Fatal("granted to a future installation")
		}
	}
}

// A copied approval file cannot grant the same named apps in a different
// profile access to each other. Existing profiles keep their original IDs.
func TestWireGrantProfiles(t *testing.T) {
	a, b := newShell(t), newShell(t)
	for _, e := range []*shellEnv{a, b} {
		installAnother(t, e, `{"id":"other"}`)
	}
	check := func(s *shell, g mount.Approval, want bool) {
		t.Helper()
		raw, _ := json.Marshal([]mount.Approval{g})
		if err := writeAtomic(s.wires.file, raw); err != nil {
			t.Fatal(err)
		}
		var loaded wireAccess
		if err := loaded.load(s); err != nil {
			t.Fatal(err)
		}
		defer loaded.Close()
		_, err := loaded.OpenWith(g.To, []mount.Binding{{Name: "local", From: g.From, Resource: g.Resource}})
		if (err == nil) != want {
			t.Fatalf("profile grant active=%v, want %v", err == nil, want)
		}
	}
	grant := mount.Approval{From: a.s.wireHost("demo"), Resource: "score", To: a.s.wireHost("other")}
	check(a.s, grant, true)
	check(b.s, grant, false)
	legacy := &shell{data: a.data, wires: wireAccess{file: a.s.wires.file}}
	check(legacy, mount.Approval{From: "demo", Resource: "score", To: "other"}, true)
}

// A page that opens sockets and names nothing keeps no other app out.
func TestBindingSlots(t *testing.T) {
	e := newShell(t)
	installAnother(t, e, `{"id":"other","name":"Other"}`)
	var waiting []*websocket.Conn
	for range 16 {
		waiting = append(waiting, dialWires(t, e, "demo", e.s.appOrigin("demo")))
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, res, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(e.base, "http")+web.Wires, &websocket.DialOptions{
		Host: strings.TrimPrefix(e.s.appOrigin("demo"), "http://"), Subprotocols: []string{wire.Protocol}, HTTPHeader: http.Header{"Origin": {e.s.appOrigin("demo")}},
	})
	if res != nil && res.Body != nil {
		_ = res.Body.Close()
	}
	if err == nil || res == nil || res.StatusCode != 503 {
		t.Fatal("one more socket was let wait")
	}
	cycleWire(t, bindSubjects(t, e, "other", e.s.appToken("other")), 'A')
	for _, ws := range waiting { // refused, they leave their places
		if err := ws.Write(ctx, websocket.MessageText, []byte("{}")); err != nil {
			t.Fatal(err)
		}
		if _, _, err := ws.Read(ctx); err == nil || ctx.Err() != nil {
			t.Fatal("bound with no names")
		}
	}
	cycleWire(t, bindSubjects(t, e, "demo", e.s.appToken("demo")), 'B')
}

// What a page sends is counted, and the credit it owes for what it was sent
// isn't. Too much of what is optional is dropped. Too much of anything else
// closes the socket, which says so.
func TestWireBudget(t *testing.T) {
	e := newShell(t)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	send := func(ws *websocket.Conn, b ...byte) error { return ws.Write(ctx, websocket.MessageBinary, b) }
	bind := func(names ...string) *websocket.Conn {
		ws := bindRequest(t, e, "demo", map[string]any{"token": e.s.appToken("demo"), "names": names})
		if ws == nil {
			t.Fatal("binding failed")
		}
		return ws
	}

	ws := bind("pad.1", "pad.*")
	for range 20 { // of 64 frames, the most that may be under way, and credit for the copy of each
		for range 64 {
			checkHubOperation(t, send(ws, 1, wire.Data, 1, 'A'))
		}
		for copies := 0; copies < 64; {
			_, b, err := ws.Read(ctx)
			if err != nil {
				t.Fatalf("the credit it gave ended it: %v", err)
			}
			if b[0] == 2 {
				copies++
				checkHubOperation(t, send(ws, 2, 8, 2, 128, 8))
			}
		}
	}

	ended := func(ws *websocket.Conn) <-chan error {
		c := make(chan error, 1)
		go func() {
			for {
				if _, _, err := ws.Read(ctx); err != nil {
					c <- err
					return
				}
			}
		}()
		return c
	}
	// Each frame has 99 copies, so 82 in a second are more than the app may have.
	many := bind(append([]string{"pad.1"}, slices.Repeat([]string{"pad.*"}, 99)...)...)
	_ = ended(many)
	for range 200 {
		checkHubOperation(t, send(many, 1, wire.Droppable, 1, 'A'))
	}
	if err := many.Ping(ctx); err != nil {
		t.Fatalf("too many optional frames ended it: %v", err)
	}
	// One page has a limit of its own, 2,048 frames in a second.
	one := bind("pad.1", "pad.2")
	why := ended(one)
	for range 3 * 2048 {
		checkHubOperation(t, send(one, 1, wire.Droppable, 1, 'A'))
	}
	checkHubOperation(t, send(one, 2, wire.End, 0))
	if err := one.Ping(ctx); err != nil {
		t.Fatalf("too many optional frames of one page ended it: %v", err)
	}
	for ctx.Err() == nil && send(one, 1, wire.Data, 1, 'A') == nil {
		continue // until it has sent more than fits in a second
	}
	var ce websocket.CloseError
	if err := <-why; !errors.As(err, &ce) || ce.Code != websocket.StatusTryAgainLater || ce.Reason != "too much at once" {
		t.Fatalf("too many frames ended it with %v", err)
	}
}

// wirePageTest is one page of an app on its connection, as the tests use it.
type wirePageTest struct {
	t   *testing.T
	ws  *websocket.Conn
	ctx context.Context
}

func (p wirePageTest) say(text string) {
	p.t.Helper()
	if err := p.ws.Write(p.ctx, websocket.MessageText, []byte(text)); err != nil {
		p.t.Fatal(err)
	}
}

func (p wirePageTest) send(id, value byte) {
	p.t.Helper()
	if err := p.ws.Write(p.ctx, websocket.MessageBinary, []byte{id, wire.Data, 1, value}); err != nil {
		p.t.Fatal(err)
	}
}

// hears reads to the next of what isn't credit: an answer, or an id and a value.
func (p wirePageTest) hears(want string) {
	p.t.Helper()
	for {
		kind, b, err := p.ws.Read(p.ctx)
		if err != nil {
			p.t.Fatalf("want %q: %v", want, err)
		}
		if kind == websocket.MessageBinary && b[1] == 8 {
			continue
		}
		got := string(b)
		if kind == websocket.MessageBinary {
			got = fmt.Sprintf("%d=%d", b[0], b[3])
		}
		if got != want {
			p.t.Fatalf("got %q, want %q", got, want)
		}
		return
	}
}

func (p wirePageTest) ends() {
	p.t.Helper()
	for {
		if _, _, err := p.ws.Read(p.ctx); err != nil {
			if p.ctx.Err() != nil {
				p.t.Fatal("still connected")
			}
			return
		}
	}
}

//nolint:contextcheck // the pages share a context of the test's own, which outlives each call
func wirePages(t *testing.T, e *shellEnv) func(names ...string) wirePageTest {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	t.Cleanup(cancel)
	return func(names ...string) wirePageTest {
		t.Helper()
		ws := bindRequest(t, e, "demo", map[string]any{"token": e.s.appToken("demo"), "names": names})
		if ws == nil {
			t.Fatal("binding failed")
		}
		return wirePageTest{t, ws, ctx}
	}
}

// A visitor's page that its scan opened has rooms, but no names.
func TestWiresNotForVisitor(t *testing.T) {
	d, at := welcoming(t, true)
	if !d.scan(t, at, d.invite(t), nil) {
		t.Fatal("not let in")
	}
	id := d.view().Devices[0].ID
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	for token, ok := range map[string]bool{"": false, d.s.remote.deviceToken(id, "demo", true): true} {
		ws, res, err := websocket.Dial(ctx, "wss"+strings.TrimPrefix(at, "https")+web.Wires, &websocket.DialOptions{
			HTTPClient: &http.Client{Transport: d.device.Transport, Jar: d.device.Jar}, Subprotocols: []string{wire.Protocol}, HTTPHeader: http.Header{"Origin": {at}}})
		if res != nil && res.Body != nil {
			_ = res.Body.Close()
		}
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = ws.CloseNow() })
		p := wirePageTest{t, ws, ctx}
		b, _ := json.Marshal(map[string]any{"token": token, "names": []string{"screen"}})
		if p.say(string(b)); ok {
			p.hears("ok") // the same visitor, by the page that has its token
		} else {
			p.ends()
		}
	}
}

// A page changes its names while connected. The others go on, a refusal
// changes none, and an id is given once.
func TestWireNamesChange(t *testing.T) {
	page := wirePages(t, newShell(t))
	a, b := page("say", "other"), page("other")
	b.say(`{"add":[{"name":"say"},{"name":"s*y"}]}`) // no name
	b.hears("no")
	b.say(`{"add":[{"name":"theirs","from":"other","resource":"x"}]}`) // nothing the person allowed
	b.hears("no")
	a.send(2, 1)
	b.hears("1=1")
	b.say(`{"add":[{"name":"say"},{"name":"*"}]}`)
	b.hears("ok")
	a.send(1, 2)
	b.hears("5=2")
	b.hears("6=2")
	b.send(5, 3) // it sends to it too, and hears itself on the other
	a.hears("1=3")
	b.hears("6=3")
	b.say(`{"remove":[1,6]}`)
	b.say(`{"add":[{"name":"last"}]}`) // the answer says that the first was done
	b.hears("ok")
	a.send(2, 4)
	a.send(1, 5)
	b.hears("5=5")

	for _, wrong := range []string{`{}`, `{"add":[],"remove":[5]}`, `{"remove":[1]}`, `{"remove":[5,5]}`, `{"remove":[]}`, `{"remove":[1,2,3]}`,
		`{"add":[{"name":"x","target":"graph"}]}`, `{"approve":["say"]}`, `ok`} {
		p := page("one", "two", "three")
		if wrong == `{"remove":[1]}` {
			p.say(wrong) // done, and not a second time
		}
		p.say(wrong)
		p.ends()
	}
	p := page("one")
	p.say(`{"remove":[1]}`) // its last
	p.ends()

	// Each change binds all its names anew, and counts as that many messages.
	p = page(slices.Repeat([]string{"many"}, 100)...)
	change := []byte(`{"add":[{"name":"*.*.*","export":true}]}`) // refused, so that they stay 100
	for p.ctx.Err() == nil && p.ws.Write(p.ctx, websocket.MessageText, change) == nil {
		_, _, err := p.ws.Read(p.ctx)
		var ce websocket.CloseError
		if errors.As(err, &ce) && ce.Reason == "too much at once" {
			return
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Fatal("a page may change its names without end")
}

// What a page listens to before and after a change misses nothing and comes
// once, in order.
func TestWireChangeLosesNothing(t *testing.T) {
	page := wirePages(t, newShell(t))
	a, b := page("count"), page("count")
	const most = 200
	under := make(chan struct{}, 32) // of the 64 that may be under way
	go func() {
		for n := range most {
			select {
			case under <- struct{}{}:
			case <-a.ctx.Done():
				return
			}
			if a.ws.Write(a.ctx, websocket.MessageBinary, []byte{1, wire.Data, 1, byte(n)}) != nil {
				return
			}
		}
	}()
	go func() { // its credit
		for {
			if _, _, err := a.ws.Read(a.ctx); err != nil {
				return
			}
		}
	}()
	added := uint32(1)
	for n := 0; n < most; {
		kind, m, err := b.ws.Read(b.ctx)
		if err != nil {
			t.Fatalf("after %d: %v", n, err)
		}
		if kind == websocket.MessageText {
			added++ // answered in the order asked
			b.say(fmt.Sprintf(`{"remove":[%d]}`, added))
			continue
		}
		if m[0] != 1 || m[1] != wire.Data || int(m[3]) != n {
			t.Fatalf("got %d on %d, want %d", m[3], m[0], n)
		}
		<-under
		if err := b.ws.Write(b.ctx, websocket.MessageBinary, []byte{1, 8, 2, 128, 8}); err != nil {
			t.Fatal(err)
		}
		if n%4 == 0 {
			b.say(`{"add":[{"name":"aside"}]}`)
		}
		n++
	}
}

// The same names on a device the person gave the app, with the device's own
// token, for as long as it may open the app.
func TestWiresOnDevice(t *testing.T) {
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
	page := wirePages(t, r.shellEnv)
	here := page("screen", "pad.*")
	dial := func(origins ...string) (*websocket.Conn, int) {
		t.Helper()
		ws, res, err := websocket.Dial(here.ctx, "wss://"+remoteName+web.Wires, &websocket.DialOptions{HTTPClient: &device,
			Subprotocols: []string{wire.Protocol}, HTTPHeader: http.Header{"Origin": origins}})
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
	bind := func(token string, bindings ...mount.Binding) wirePageTest {
		t.Helper()
		ws, st := dial("https://" + remoteName)
		if st != 101 {
			t.Fatalf("connecting: %d", st)
		}
		b, _ := json.Marshal(map[string]any{"token": token, "bindings": bindings})
		p := wirePageTest{t, ws, here.ctx}
		p.say(string(b))
		return p
	}
	for _, wrong := range []string{r.s.appToken("demo"), r.s.remote.deviceToken(id, "other", false), "wrong"} {
		bind(wrong, mount.Binding{Name: "screen"}).ends()
	}
	pad := bind(token, mount.Binding{Name: "pad.1"})
	pad.hears("ok")
	pad.send(1, 7)
	here.hears("2=7")
	pad.say(`{"add":[{"name":"screen"}]}`)
	pad.hears("ok")
	here.send(1, 8)
	pad.hears("2=8")

	// What another app lets this one hear is for pages here, and for a device
	// that has the other app too.
	a := &r.s.wires
	a.mu.Lock()
	err := a.replaceLocked([]mount.Approval{{From: r.s.wireHost("other"), Resource: "score", To: r.s.wireHost("demo")}})
	a.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	score := `{"add":[{"name":"theirs","from":"other","resource":"score"}]}`
	pad.say(score)
	pad.hears("no")
	here.say(score)
	here.hears("ok")
	change := func(scope string) {
		t.Helper()
		if res, _ := r.do("PUT", "/shell/remote/devices/"+id, scope, nil); res.StatusCode != 204 {
			t.Fatalf("scope: %d", res.StatusCode)
		}
	}
	change(`{"revision":2,"apps":["demo","other"]}`)
	pad.ends() // what it may open changed, while it sent nothing
	pad = bind(token, mount.Binding{Name: "pad.1"})
	pad.hears("ok")
	pad.say(score)
	pad.hears("ok")

	// A page a link opened has no token: the app's own names, and no more.
	linked := bind("", mount.Binding{Name: "pad.2"})
	linked.hears("ok")
	linked.send(1, 5)
	here.hears("2=5")
	for _, more := range []string{score, `{"add":[{"name":"mine","export":true}]}`} {
		linked.say(more)
		linked.hears("no")
	}
	linked.say(`{"add":[{"name":"screen"}]}`)
	linked.hears("ok")
	bind("", mount.Binding{Name: "mine", Export: true}).ends()
	bind("", mount.Binding{Name: "theirs", From: "other", Resource: "score"}).ends()

	change(`{"revision":3,"apps":["other"]}`)
	linked.ends()
	pad.ends()
	if _, st := dial("https://" + remoteName); st == 101 {
		t.Fatal("a device without the app connected")
	}
	here.send(1, 9) // the page here goes on
	here.say(`{"add":[{"name":"more"}]}`)
	here.hears("ok")
}
