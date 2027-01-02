package shell

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/matapao/ytre/internal/names"
	"github.com/matapao/ytre/internal/web"
)

// namesPage is a page's connection to its app's names, and what it has heard
// and not been asked about.
type namesPage struct {
	t      *testing.T
	ws     pageConn
	asked  int
	id     string
	own    bool
	passed []namesMessage
}

// pageConn is a page's socket, or one that seals what it carries.
type pageConn interface {
	Read(context.Context) (websocket.MessageType, []byte, error)
	Write(context.Context, websocket.MessageType, []byte) error
	Close(websocket.StatusCode, string) error
	CloseNow() error
}

// sealedConn is the socket of a page that a scanned code opened, sealed as
// internal/names/seal.go says.
type sealedConn struct {
	*websocket.Conn
	aead      cipher.AEAD
	hello     []byte
	sent, had uint64
}

// scannedAt is a page that connects at url with the key of the code it
// scanned, as base64url.
func scannedAt(t *testing.T, client *http.Client, url, origin, key, seal string) *namesPage {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	ws, res, err := websocket.Dial(ctx, url, &websocket.DialOptions{HTTPClient: client, Subprotocols: []string{names.SealedProtocol}, HTTPHeader: http.Header{"Origin": {origin}}})
	if res != nil && res.Body != nil {
		_ = res.Body.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ws.CloseNow() })
	b, _ := base64.RawURLEncoding.DecodeString(seal)
	block, err := aes.NewCipher(b)
	if err != nil {
		t.Fatal(err)
	}
	c := &sealedConn{Conn: ws, hello: []byte("0123456789abcdef")}
	c.aead, _ = cipher.NewGCMWithRandomNonce(block)
	if err := ws.Write(ctx, websocket.MessageBinary, c.hello); err != nil {
		t.Fatal(err)
	}
	_, theirs, err := ws.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	c.hello = append(c.hello, theirs...)
	p := &namesPage{t: t, ws: c}
	p.be(key, "")
	return p
}

func (c *sealedConn) bound(from byte, n uint64) []byte {
	return binary.BigEndian.AppendUint64(append([]byte{from}, c.hello...), n)
}

func (c *sealedConn) Read(ctx context.Context) (websocket.MessageType, []byte, error) {
	_, b, err := c.Conn.Read(ctx)
	if err == nil {
		b, err = c.aead.Open(nil, nil, b, c.bound(2, c.had))
	}
	if err != nil {
		return 0, nil, err
	}
	c.had++
	return websocket.MessageType(b[0]), b[1:], nil
}

func (c *sealedConn) Write(ctx context.Context, typ websocket.MessageType, b []byte) error {
	sealed := c.aead.Seal(nil, nil, append([]byte{byte(typ)}, b...), c.bound(1, c.sent)) //nolint:gosec // G115: 1 or 2
	c.sent++
	return c.Conn.Write(ctx, websocket.MessageBinary, sealed)
}

type namesMessage struct{ name, from, data string }

// namesAt opens a page's connection at url, its Origin origins, through
// client. The status is the answer when it isn't one.
func namesAt(t *testing.T, client *http.Client, url string, origins ...string) (*namesPage, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	h := http.Header{}
	for _, origin := range origins {
		h.Add("Origin", origin)
	}
	ws, res, err := websocket.Dial(ctx, url, &websocket.DialOptions{HTTPClient: client, Subprotocols: []string{names.Protocol}, HTTPHeader: h})
	if res != nil && res.Body != nil {
		_ = res.Body.Close()
	}
	if err != nil {
		if res == nil {
			t.Fatalf("%s: %v", url, err)
		}
		return nil, res.StatusCode
	}
	t.Cleanup(func() { _ = ws.CloseNow() })
	return &namesPage{t: t, ws: ws}, http.StatusSwitchingProtocols
}

// pageAt is a page that is let in at url from its own origin, says who it is
// with key, and has token.
func pageAt(t *testing.T, client *http.Client, url, origin, key, token string) *namesPage {
	t.Helper()
	p, st := namesAt(t, client, url, origin)
	if st != http.StatusSwitchingProtocols {
		t.Fatalf("a page at %s: %d", url, st)
	}
	p.be(key, token)
	return p
}

// pageKey is a page's key, or an invitation's secret, that is words.
func pageKey(words string) string { return (words + "----------------------")[:22] }

type fields = map[string]any

func (p *namesPage) be(key, token string) {
	p.t.Helper()
	got := p.ask("page", fields{"key": pageKey(key), "token": token})
	p.id, p.own = fmt.Sprint(got["page"]), got["own"] == true
}

// answer asks for something and reads to the answer.
func (p *namesPage) answer(what string, with fields) fields {
	p.t.Helper()
	p.asked++
	asked := fields{"id": p.asked, "do": what}
	maps.Copy(asked, with)
	b, _ := json.Marshal(asked)
	if err := p.ws.Write(p.t.Context(), websocket.MessageText, b); err != nil {
		p.t.Fatal(err)
	}
	for {
		said := p.read()
		if said["re"] == float64(p.asked) {
			return said
		}
	}
}

func (p *namesPage) ask(what string, with fields) fields {
	p.t.Helper()
	got := p.answer(what, with)
	if got["error"] != nil {
		p.t.Fatalf("%s %v: %v", what, with, got)
	}
	return got
}

func (p *namesPage) refused(code, what string, with fields) {
	p.t.Helper()
	if got := p.answer(what, with); got["error"] != code {
		p.t.Fatalf("%s %v: %v, want %s", what, with, got, code)
	}
}

// read is the next thing the page is told, or nil once a message has passed.
func (p *namesPage) read() fields {
	p.t.Helper()
	ctx, cancel := context.WithTimeout(p.t.Context(), 5*time.Second)
	defer cancel()
	typ, b, err := p.ws.Read(ctx)
	if err != nil {
		p.t.Fatalf("a page's connection: %v", err)
	}
	if typ == websocket.MessageBinary {
		end := 14 + int(b[13])
		p.passed = append(p.passed, namesMessage{string(b[14:end]), base64.RawURLEncoding.EncodeToString(b[1:13]), string(b[end:])})
		return nil
	}
	var said fields
	if err := json.Unmarshal(b, &said); err != nil {
		p.t.Fatal(err)
	}
	return said
}

// send sends data on a name to every page that listens, or to one.
func (p *namesPage) send(name, to, data string) {
	p.t.Helper()
	page, _ := base64.RawURLEncoding.DecodeString(to)
	head := append([]byte{0}, append(page, make([]byte, 12-len(page))...)...)
	b := append(append(append(head, byte(len(name))), name...), data...) //nolint:gosec // G115: a test's names are short
	if err := p.ws.Write(p.t.Context(), websocket.MessageBinary, b); err != nil {
		p.t.Fatal(err)
	}
}

// hears wants the next message to be this one.
func (p *namesPage) hears(name, from, data string) {
	p.t.Helper()
	for len(p.passed) == 0 {
		p.read()
	}
	if got := p.passed[0]; got != (namesMessage{name, from, data}) {
		p.t.Fatalf("heard %v, want %s from %s: %s", got, name, from, data)
	}
	p.passed = p.passed[1:]
}

// closed wants the shell to end the connection.
func (p *namesPage) closed() {
	p.t.Helper()
	ctx, cancel := context.WithTimeout(p.t.Context(), 5*time.Second)
	defer cancel()
	for {
		if _, _, err := p.ws.Read(ctx); err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				p.t.Fatal("still connected")
			}
			return
		}
	}
}

// localPages is the client of a browser on this computer, where every app's
// host is the shell.
func localPages(t *testing.T, e *shellEnv) *http.Client {
	t.Helper()
	local := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", strings.TrimPrefix(e.base, "http://"))
	}}}
	t.Cleanup(local.CloseIdleConnections)
	return local
}

// ownPage is a page of an app on this computer, with the app's token.
func (e *shellEnv) ownPage(t *testing.T, app, key string) *namesPage {
	t.Helper()
	origin := e.s.appOrigin(app)
	return pageAt(t, localPages(t, e), "ws"+strings.TrimPrefix(origin, "http")+web.Names, origin, key, e.s.appToken(app))
}

// module checks that a module an app's page loads is served at url.
func module(t *testing.T, c *http.Client, url string) {
	t.Helper()
	req, _ := http.NewRequestWithContext(t.Context(), "GET", url, nil)
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	want := map[string]string{web.AppModule: "export function listen(", web.NamesModule: "export class Names", web.QRModule: "export function qrImage",
		web.ScreensModule: "export async function openScreens", web.SplitModule: "export function arrange"}
	_, file, _ := strings.Cut(url, "/.webapps/")
	if text := want["/.webapps/"+file]; text == "" || res.StatusCode != 200 || !strings.Contains(string(b), text) ||
		!strings.HasPrefix(res.Header.Get("Content-Type"), "text/javascript") {
		t.Fatalf("%s: %d %s", url, res.StatusCode, res.Header.Get("Content-Type"))
	}
}

// An app's pages meet by the same names however they reach the shell: here on
// the app's own origin, on an approved device, and at its public address by an
// invitation. No page of another origin or another app gets in.
func TestNames(t *testing.T) {
	r := newRemote(t)
	local := localPages(t, r.shellEnv)
	demo := r.s.appOrigin("demo")
	socket := "ws://" + strings.TrimPrefix(demo, "http://") + web.Names
	modules := []string{web.AppModule, web.NamesModule, web.QRModule, web.ScreensModule, web.SplitModule}

	// Here: the app's own page alone, and its token says that it is one.
	if _, st := namesAt(t, local, "ws"+strings.TrimPrefix(r.base, "http")+web.Names, r.base); st != 404 {
		t.Fatalf("the shell's own page: %d", st)
	}
	for _, m := range modules {
		module(t, local, demo+m)
	}
	screen := pageAt(t, local, socket, demo, "screen", r.s.appToken("demo"))
	if !screen.own {
		t.Fatal("the app's page here has none of its names")
	}
	screen.ask("listen", fields{"names": []string{"wall.1.>"}})
	for _, token := range []string{"", "wrong", r.token, r.s.appToken("other")} {
		p := pageAt(t, local, socket, demo, "x"+token, token)
		if p.own {
			t.Fatalf("a page has the app's names with the token %q", token)
		}
		p.refused("forbidden", "listen", fields{"names": []string{"wall.1.steer"}})
		p.ask("listen", fields{"names": []string{"~" + p.id + ".steer"}})
	}

	// A device: once approved, from the app's page on it alone.
	device := *r.device
	device.Timeout = 0 // the socket's context ends it
	const there, public = "https://" + remoteName, "https://" + pubName
	wss := "wss://" + remoteName + web.Names
	if _, st := namesAt(t, &device, wss, there); st != 401 {
		t.Fatalf("no device: %d", st)
	}
	code, _ := r.code()
	if st := r.pair(code); st != 303 {
		t.Fatalf("pair: %d", st)
	}
	id := r.approve()
	if r.open("demo") != remoteName {
		t.Fatal("opening demo")
	}
	for _, m := range modules {
		module(t, &device, there+m)
	}
	pad := pageAt(t, &device, wss, there, "pad", r.s.remote.deviceToken(id, "demo", false))
	linked := pageAt(t, &device, wss, there, "linked", "") // one a link opened has no token
	if !pad.own || !linked.own {
		t.Fatalf("a paired device's pages have the app's names: %v, %v", pad.own, linked.own)
	}
	for _, token := range []string{r.s.appToken("demo"), r.s.remote.deviceToken(id, "other", false)} {
		if pageAt(t, &device, wss, there, "y"+token, token).own {
			t.Fatal("a device's page has the app's names with a token of another place")
		}
	}
	pad.send("wall.1.steer", "", "left")
	screen.hears("wall.1.steer", pad.id, "left")
	linked.ask("listen", fields{"names": []string{"wall.1.state"}})
	screen.send("wall.1.state", linked.id, "one")
	linked.hears("wall.1.state", screen.id, "one")
	if res, _ := r.do("PUT", "/shell/remote/devices/"+id, `{"revision":2,"apps":["other"]}`, nil); res.StatusCode != 204 {
		t.Fatalf("scope: %d", res.StatusCode)
	}
	pad.closed()
	linked.closed()

	// The public app: its page at its public address, by invitation, and never
	// as one of the person's own.
	for _, m := range modules {
		module(t, &device, public+m)
		if st, _, _ := r.fetch("GET", homeName, m); st != 404 {
			t.Fatalf("the home's %s: %d", m, st)
		}
	}
	if _, st := namesAt(t, &device, "wss://"+homeName+web.Names, "https://"+homeName); st != 404 {
		t.Fatalf("the home's socket: %d", st)
	}
	wss = "wss://" + pubName + web.Names
	host := pageAt(t, &device, wss, public, "host", r.s.appToken("other"))
	guest := pageAt(t, &device, wss, public, "guest", "")
	if host.own || guest.own {
		t.Fatal("a visitor's page has the app's names")
	}
	at, own := "~"+host.id+".wall", r.ownPage(t, "other", "own")
	host.refused("forbidden", "listen", fields{"names": []string{"wall.1.steer"}})
	guest.refused("forbidden", "listen", fields{"names": []string{at + ".steer"}})
	guest.refused("gone", "enter", fields{"at": at, "invite": pageKey("ticket")})
	host.ask("invite", fields{"at": at, "invite": pageKey("ticket")})
	guest.ask("enter", fields{"at": at, "invite": pageKey("ticket")})
	guest.ask("listen", fields{"names": []string{at + ".steer"}})
	host.send(at+".steer", "", "on")
	guest.hears(at+".steer", host.id, "on")
	// Another app's names are its own, whoever has the invitation.
	screen.refused("gone", "enter", fields{"at": at, "invite": pageKey("ticket")})
	// The person's own page of the app is in no visitor's names either.
	own.refused("forbidden", "listen", fields{"names": []string{at + ".steer"}})
}

// Whichever way a page comes, its Origin says which page it is, once.
func TestNamesOrigin(t *testing.T) {
	r := newRemote(t)
	device := *r.device
	device.Timeout = 0
	code, _ := r.code()
	if r.pair(code) != http.StatusSeeOther {
		t.Fatal("pair")
	}
	r.approve()
	if r.open("demo") != remoteName {
		t.Fatal("open")
	}
	demo := r.s.appOrigin("demo")
	for _, at := range []struct {
		client      *http.Client
		url, origin string
	}{{localPages(t, r.shellEnv), "ws" + strings.TrimPrefix(demo, "http") + web.Names, demo},
		{&device, "wss://" + remoteName + web.Names, "https://" + remoteName}, {&device, "wss://" + pubName + web.Names, "https://" + pubName}} {
		for _, origins := range [][]string{nil, {""}, {"null"}, {"https://evil.example"}, {r.s.appOrigin("other")}, {"https://" + homeName},
			{at.origin, "https://evil.example"}, {at.origin, at.origin}, {at.origin + "/"}} {
			if _, st := namesAt(t, at.client, at.url, origins...); st != http.StatusForbidden {
				t.Errorf("%s with Origin %q: %d", at.url, origins, st)
			}
		}
		if _, st := namesAt(t, at.client, at.url, at.origin); st != http.StatusSwitchingProtocols {
			t.Errorf("%s: %d", at.url, st)
		}
	}
}

// While an app is replaced none of its pages is let in, and the new one's meet
// nobody of the old.
func TestNamesDuringReplacement(t *testing.T) {
	e := newShell(t)
	before := e.ownPage(t, "demo", "before")
	before.ask("here", fields{"at": "wall", "keep": 60})
	old := e.s.appOrigin("demo")

	// Pause a replacement after publishing the host and before retiring names.
	lease := e.s.appAccess("demo")
	if !lease.TryLock() {
		t.Fatal("an open connection blocked replacement")
	}
	id := randID()
	if err := writeAtomic(installationFile(e.data, "demo"), []byte(id)); err != nil {
		t.Fatal(err)
	}
	if err := setMeta(e.data, "demo", func(m *appMeta) { m.Installation = id }); err != nil {
		t.Fatal(err)
	}
	app, ok := e.s.installed("demo")
	if !ok || e.s.activeApp("demo") {
		t.Fatal("replacement inherited previous network approval")
	}
	if err := approveReach(e.data, app); err != nil {
		t.Fatal(err)
	}
	origin := e.s.appOrigin("demo")
	if origin == old {
		t.Fatal("the replacement has the same address")
	}
	_, status := namesAt(t, localPages(t, e), "ws"+strings.TrimPrefix(origin, "http")+web.Names, origin)
	e.s.names.Forget("demo")
	lease.Unlock()
	if status != http.StatusServiceUnavailable {
		t.Fatalf("names during replacement: %d", status)
	}
	before.closed()
	if got := e.ownPage(t, "demo", "after").ask("who", fields{"at": "wall"}); fmt.Sprint(got["pages"]) != "[]" {
		t.Fatalf("the replacement has pages of the app before: %v", got)
	}
}

func TestNamesRejectChangedApp(t *testing.T) {
	e := newShell(t)
	if res, _ := e.do("PUT", "/shell/apps/demo/lock", `{"locked":true}`, nil); res.StatusCode != 200 {
		t.Fatalf("lock: %d", res.StatusCode)
	}
	e.touch("demo", "index.html", "changed")
	origin := e.s.appOrigin("demo")
	if res, _ := e.do("GET", web.Names, "", map[string]string{"Host": strings.TrimPrefix(origin, "http://"), "Origin": origin}); res.StatusCode != http.StatusConflict {
		t.Fatalf("changed app reached the socket handshake: %d", res.StatusCode)
	}
}

// The page a scan opened has the names it was invited to, never the app's own,
// whatever token it says it has.
func TestNamesForVisitor(t *testing.T) {
	d, at := welcoming(t)
	if !d.scan(t, at, d.invite(t), nil) {
		t.Fatal("not let in")
	}
	ways, _ := d.ways(t, "demo")
	client := &http.Client{Transport: d.device.Transport, Jar: d.device.Jar}
	socket, seal := "ws"+strings.TrimPrefix(at, "http")+web.Names, ways[0].Seal
	visitor := scannedAt(t, client, socket, at, "visitor", seal)
	if visitor.be("visitor", d.s.remote.deviceToken(d.view().Devices[0].ID, "demo", true)); visitor.own {
		t.Error("with a device's token the app's names are its own")
	}
	// It takes no socket that isn't sealed, with the key of the code it scanned.
	plain, _ := namesAt(t, client, socket, at)
	plain.closed()
	if later := scanSeal(d.s.remote.welcome["demo"], "another"); later == seal || scanSeal("", ways[0].Welcome) == seal {
		t.Error("each code has a key of its own")
	}
	screen := d.ownPage(t, "demo", "screen")
	screen.ask("invite", fields{"at": "wall.1", "invite": pageKey("ticket")})
	screen.ask("listen", fields{"names": []string{"wall.1.steer", "score"}})
	pad := scannedAt(t, client, socket, at, "pad", seal)
	pad.refused("gone", "enter", fields{"at": "wall", "invite": pageKey("ticket")})
	pad.ask("enter", fields{"at": "wall.1", "invite": pageKey("ticket")})
	pad.refused("forbidden", "listen", fields{"names": []string{"score"}})
	pad.send("wall.1.steer", "", "left")
	screen.hears("wall.1.steer", pad.id, "left")
}

func TestExpiredDeviceLeavesNamesAndViews(t *testing.T) {
	r := newRemote(t)
	code, _ := r.code()
	if r.pair(code) != 303 {
		t.Fatal("pair")
	}
	id := r.approve()
	if r.open("demo") != remoteName {
		t.Fatal("open")
	}
	if st, _, _ := r.home("POST", "/shell/views", `{"view":"app=demo","name":"Mine"}`, r.seat()); st != 200 {
		t.Fatal("save view")
	}
	device := *r.device
	device.Timeout = 0
	pad := pageAt(t, &device, "wss://"+remoteName+web.Names, "https://"+remoteName, "pad", "")
	rm := r.s.remote
	rm.mu.Lock()
	rm.devices[id].Added = time.Now().Add(-2 * deviceLife)
	err := rm.saveLocked()
	rm.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	pad.closed()
	if views, err := r.s.viewsLocked(); err != nil || len(views) != 0 {
		t.Fatal("kept expired views")
	}
}

func TestDeviceSocketShutdown(t *testing.T) {
	for _, action := range []string{"forget", "disconnect", "narrow", "replace"} {
		t.Run(action, func(t *testing.T) {
			r := newRemote(t)
			res, b := r.do("POST", "/shell/remote/code", `{"apps":["demo","other"],"edit":true}`, nil)
			var code struct{ Code string }
			if res.StatusCode != 200 || json.Unmarshal([]byte(b), &code) != nil || r.pair(code.Code) != 303 {
				t.Fatal("pair")
			}
			id := r.approve()
			seat := r.seat()
			if r.open("demo") != remoteName {
				t.Fatal("open")
			}
			device := *r.device
			device.Timeout = 0
			pad := pageAt(t, &device, "wss://"+remoteName+web.Names, "https://"+remoteName, "pad", "")
			if action == "replace" {
				replaceFromFile(t, r.shellEnv, "demo")
			} else {
				method, path, body := "DELETE", "/shell/remote/devices/"+id, `{"revision":2}`
				switch action {
				case "disconnect":
					method, path, body = "PUT", "/shell/remote", `{"on":false}`
				case "narrow":
					method, body = "PUT", `{"revision":2,"apps":["other"],"edit":true}`
				}
				if res, _ := r.do(method, path, body, nil); res.StatusCode != 204 {
					t.Fatalf("revoke: %d", res.StatusCode)
				}
			}
			pad.closed()
			if action == "narrow" || action == "replace" {
				if got := r.seatApps(); len(got) != 1 || got[0] != "other" || r.open("demo") != "" {
					t.Fatalf("device retained demo or lost other: %v", got)
				}
				for app, want := range map[string]int{"demo": 404, "other": 200} {
					if st, _, _ := r.home("GET", "/shell/apps/"+app+"/revisions", "", seat); st != want {
						t.Fatalf("editing %s: got %d, want %d", app, st, want)
					}
				}
			}
		})
	}
}

func TestPublicNamesRelayShutdown(t *testing.T) {
	r := newRemote(t)
	visitor := *r.device
	visitor.Timeout = 0
	p := pageAt(t, &visitor, "wss://"+pubName+web.Names, "https://"+pubName, "visitor", "")
	if res, _ := r.do("PUT", "/shell/remote", `{"on":false}`, nil); res.StatusCode != 204 {
		t.Fatalf("relay off: %d", res.StatusCode)
	}
	p.closed()
}
