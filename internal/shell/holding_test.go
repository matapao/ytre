package shell

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/matapao/ytre/internal/operations"
	"github.com/matapao/ytre/internal/web"
)

// another is r as a second browser: its own cookies, the same way in.
func (r *remoteEnv) another() *remoteEnv {
	r.t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		r.t.Fatal(err)
	}
	c := *r.device
	c.Jar = jar
	if tr, ok := c.Transport.(*http.Transport); ok {
		c.Transport = tr.Clone() // a connection is one device's
		r.t.Cleanup(c.CloseIdleConnections)
	}
	other := *r
	other.device = &c
	return &other
}

// readyCode is a code the person approves as they make it, for a device that
// opens notes, named label, serving what serve says; its one link.
func (r *remoteEnv) readyCode(label, serve string) (code string, link struct{ Way, Link, Home string }) {
	r.t.Helper()
	res, b := r.do("POST", "/shell/remote/code", fmt.Sprintf(`{"apps":["notes"],"serve":%s,"approved":true,"label":%q}`, serve, label), nil)
	var c struct {
		Code  string
		Links []struct{ Way, Link, Home string }
	}
	if res.StatusCode != 200 || json.Unmarshal([]byte(b), &c) != nil || len(c.Links) != 1 {
		r.t.Fatalf("a code: %d %s", res.StatusCode, b)
	}
	return c.Code, c.Links[0]
}

// sendCode sends the code as the page with it does, and no name.
func (r *remoteEnv) sendCode(code string) int {
	r.t.Helper()
	st, _, _ := r.home("POST", web.Pair, url.Values{"code": {code}}.Encode(),
		map[string]string{"Content-Type": "application/x-www-form-urlencoded", "Origin": "https://" + r.homeHost})
	return st
}

// deviceNamed is the device the person named label.
func (r *remoteEnv) deviceNamed(label string) Device {
	r.t.Helper()
	r.s.remote.mu.Lock()
	defer r.s.remote.mu.Unlock()
	for _, d := range r.s.remote.devices {
		if d.Label == label {
			return *d
		}
	}
	r.t.Fatalf("no device %q", label)
	return Device{}
}

// serving is what the device's home keeps open, and what of that its pages
// serve now.
func (r *remoteEnv) serving() (serve, serving []string) {
	r.t.Helper()
	st, b, _ := r.home("GET", "/shell/serving", "", r.seat())
	var got struct{ Serve, Serving []string }
	if st != 200 || json.Unmarshal([]byte(b), &got) != nil || got.Serve == nil || got.Serving == nil {
		r.t.Fatalf("serving: %d %s", st, b)
	}
	return got.Serve, got.Serving
}

// notesPage is notes's page on device id, at the app's name, connected with
// the device's token for it.
func (r *remoteEnv) notesPage(id, name string) *opPage {
	r.t.Helper()
	device := *r.device
	device.Timeout = 0 // the socket's context ends it
	ctx, cancel := context.WithTimeout(r.t.Context(), 5*time.Second)
	defer cancel()
	ws, res, err := websocket.Dial(ctx, "wss://"+name+web.Operations, &websocket.DialOptions{HTTPClient: &device,
		Subprotocols: []string{operations.Protocol}, HTTPHeader: http.Header{"Origin": {"https://" + name}}})
	if res != nil && res.Body != nil {
		_ = res.Body.Close()
	}
	if err != nil {
		r.t.Fatal(err)
	}
	r.t.Cleanup(func() { _ = ws.CloseNow() })
	p := &opPage{t: r.t, ws: ws}
	got := 0
	p.write(opMsg{Op: "hello", Token: r.s.remote.deviceToken(id, "notes", false), Got: &got})
	p.expect("welcome")
	p.expect("declared")
	return p
}

// waitUntil waits for done, for at most ten seconds.
func waitUntil(t *testing.T, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !done(); runtime.Gosched() {
		if time.Now().After(deadline) {
			t.Fatal(what)
		}
	}
}

// A device with no one at it pairs with a code the person approved as they
// made it, by the name they gave it then. Its grant says which apps its pages
// serve: its home keeps those open and hears whether each serves now. A
// device whose grant names no app serves none, whatever its pages say.
func TestDeviceWithoutAPerson(t *testing.T) {
	r := newRemote(t)
	installNotes(t, r.shellEnv)

	for _, bad := range []string{
		`{"apps":["notes"],"approved":true}`,                   // no name
		`{"apps":["notes"],"label":"Box"}`,                     // a name for a device the person approves at its screen
		`{"apps":["demo"],"serve":["notes"]}`,                  // serves an app it doesn't open
		`{"apps":["notes"],"serve":["nothing-installed"]}`,     // no such app
		`{"guestView":"x","approved":true,"label":"Box"}`,      // a guest is one View alone
		`{"all":true,"apps":[],"serve":["notes","notes","x"]}`, // no such app, among every app
	} {
		if res, b := r.do("POST", "/shell/remote/code", bad, nil); res.StatusCode/100 != 4 {
			t.Fatalf("%s: %d %s", bad, res.StatusCode, b)
		}
	}

	code, link := r.readyCode("Kitchen box", `["notes"]`)
	if link.Way != "relay" || link.Home != "https://"+r.homeHost+"/" || !strings.Contains(link.Link, "code="+code) {
		t.Fatalf("its link: %+v", link)
	}
	// Its page sends the code as it opens: there is no name to give, and its
	// one script is the page's own.
	st, page, h := r.home("GET", web.Pair+"?code="+code, "", nil)
	nonce := regexp.MustCompile(`<script nonce="([^"]+)">`).FindStringSubmatch(page)
	if st != 200 || len(nonce) != 2 || !strings.Contains(h.Get("Content-Security-Policy"), "script-src 'nonce-"+nonce[1]+"'") ||
		!strings.Contains(page, "<strong>Kitchen box</strong>") || !strings.Contains(page, `name="code" value="`+code+`"`) ||
		strings.Contains(page, `name="name"`) || !strings.Contains(page, "document.forms[0].submit()") {
		t.Fatalf("its page: %d %v %s", st, h, page)
	}
	if st := r.sendCode(code); st != 303 {
		t.Fatalf("sending it: %d", st)
	}
	d := r.deviceNamed("Kitchen box")
	if !d.Approved || !slices.Equal(d.Apps, []string{"notes"}) || !slices.Equal(d.Serve, []string{"notes"}) {
		t.Fatalf("the device: %+v", d)
	}
	st = r.sendCode(code)
	r.s.remote.mu.Lock()
	devices := len(r.s.remote.devices)
	r.s.remote.mu.Unlock()
	if st == 303 || devices != 1 {
		t.Fatalf("the code again: %d, %d devices", st, devices)
	}
	// Its link, opened again as it starts, sends it home; another browser
	// with the link gets nothing it sends at once.
	if st, _, h := r.home("GET", web.Pair+"?code="+code, "", nil); st != 303 || h.Get("Location") != "/" {
		t.Fatalf("its link again: %d %v", st, h)
	}
	if st, page, _ := r.another().home("GET", web.Pair+"?code="+code, "", nil); st != 200 || strings.Contains(page, "submit()") {
		t.Fatalf("its link in another browser: %d %s", st, page)
	}

	// Its home keeps notes open, and hears when notes's page serves.
	if serve, serving := r.serving(); !slices.Equal(serve, []string{"notes"}) || len(serving) != 0 {
		t.Fatalf("before its page: %v %v", serve, serving)
	}
	name := r.open("notes")
	if name == "" {
		t.Fatal("opening notes")
	}
	first := r.notesPage(d.ID, name)
	first.send(opMsg{Op: "serve", Names: []string{"add"}})
	if s := first.expect("serving"); !slices.Equal(s.Names, []string{"add"}) {
		t.Fatalf("serving %v", s.Names)
	}
	if _, serving := r.serving(); !slices.Equal(serving, []string{"notes"}) {
		t.Fatalf("serving: %v", serving)
	}

	// A device the person approved at its screen serves nothing: its page
	// says so, and is never offered a call.
	person := r.another()
	plain, pb := person.do("POST", "/shell/remote/code", `{"apps":["notes"]}`, nil)
	var pc struct{ Code string }
	if plain.StatusCode != 200 || json.Unmarshal([]byte(pb), &pc) != nil {
		t.Fatalf("a code: %d %s", plain.StatusCode, pb)
	}
	if st := person.pair(pc.Code); st != 303 {
		t.Fatalf("pairing: %d", st)
	}
	tablet := person.approve()
	other := person.notesPage(tablet, person.open("notes"))
	other.send(opMsg{Op: "serve", Names: []string{"add"}})
	if s := other.expect("serving"); len(s.Names) != 0 {
		t.Fatalf("a device that may serve nothing serves %v", s.Names)
	}
	if serve, _ := person.serving(); len(serve) != 0 {
		t.Fatalf("its home keeps %v open", serve)
	}

	// The settings offer the choice for the apps that declare operations alone.
	view, _ := r.s.remoteView()
	apps, _ := view["apps"].([]remoteApp)
	answers := map[string]bool{}
	for _, a := range apps {
		answers[a.ID] = a.Answers
	}
	if !answers["notes"] || len(answers) < 2 || answers["demo"] {
		t.Fatalf("the apps that can answer: %v", answers)
	}

	// Two devices that may serve notes: each call runs once, on one of them.
	box := r.another()
	code2, _ := box.readyCode("Hall box", `["notes"]`)
	if st := box.sendCode(code2); st != 303 {
		t.Fatalf("pairing the second: %d", st)
	}
	second := box.notesPage(box.deviceNamed("Hall box").ID, box.open("notes"))
	second.send(opMsg{Op: "serve", Names: []string{"add"}})
	second.expect("serving")
	type heard struct {
		page int
		m    opMsg
		err  error
	}
	got := make(chan heard, 16)
	for i, p := range []*opPage{first, second, other} {
		go func() {
			for {
				_, b, err := p.ws.Read(t.Context())
				if err != nil {
					got <- heard{page: i, err: err}
					return
				}
				line, body, _ := strings.Cut(string(b), "\n")
				var m opMsg
				if json.Unmarshal([]byte(line), &m) == nil && m.Op != "ack" {
					m.body = []byte(body)
					got <- heard{page: i, m: m}
				}
			}
		}()
	}
	pages := []*opPage{first, second, other}
	for n := range 4 {
		body := fmt.Appendf(nil, `{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"notes.add","arguments":{"text":"x","idempotencyKey":"k%d"}}}`, n, n)
		answered := make(chan error, 1)
		go func() {
			_, err := r.s.ops.Call(t.Context(), operations.CallGrant("notes", "add"), "notes", "add", "caller", body)
			answered <- err
		}()
		var offered int
		for done := false; !done; {
			select {
			case h := <-got:
				if h.err != nil {
					t.Fatalf("page %d: %v", h.page, h.err)
				}
				switch {
				case h.page == 2:
					t.Fatalf("the device that may serve nothing heard %+v", h.m)
				case h.m.Op == "offer":
					offered++
					pages[h.page].send(opMsg{Op: "take", ID: h.m.ID})
				case h.m.Op == "run":
					pages[h.page].send(opMsg{Op: "result", ID: h.m.ID, body: []byte(`{"jsonrpc":"2.0","id":1,"result":{"content":[],"structuredContent":{"count":1}}}`)})
				default:
					t.Fatalf("page %d heard %+v", h.page, h.m)
				}
			case err := <-answered:
				if err != nil || offered != 1 {
					t.Fatalf("call %d: %v, offered %d times", n, err, offered)
				}
				done = true
			case <-t.Context().Done():
				t.Fatal("the call wasn't answered")
			}
		}
	}

	// Its page closed, the home hears notes isn't served, to open it again.
	_ = first.ws.Close(websocket.StatusNormalClosure, "")
	waitUntil(t, "still serving after its page closed", func() bool { _, serving := r.serving(); return len(serving) == 0 })

	// Its grant changed: its home keeps nothing open, and its page serves nothing.
	if res, b := r.do("PUT", "/shell/remote/devices/"+d.ID, `{"revision":1,"apps":["notes"],"serve":[]}`, nil); res.StatusCode != 204 {
		t.Fatalf("changing it: %d %s", res.StatusCode, b)
	}
	if res, _ := r.do("PUT", "/shell/remote/devices/"+d.ID, `{"revision":2,"apps":["notes"],"approved":true,"label":"x"}`, nil); res.StatusCode != 400 {
		t.Fatalf("approving a paired device again: %d", res.StatusCode)
	}
	if serve, _ := r.serving(); len(serve) != 0 {
		t.Fatalf("its home keeps %v open after", serve)
	}
	again := r.notesPage(d.ID, r.open("notes"))
	again.send(opMsg{Op: "serve", Names: []string{"add"}})
	if s := again.expect("serving"); len(s.Names) != 0 {
		t.Fatalf("serving after: %v", s.Names)
	}
}
