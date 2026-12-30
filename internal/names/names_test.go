package names

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// said is what the manager tells a page in text.
type said struct {
	Re      uint64
	Error   string
	Message string
	Name    string

	Page  json.RawMessage // the page's own number in an answer, a page here in an event
	Own   bool
	N, Of int
	Pages []pageView
	Who   string
	Gone  string
	Time  int64
}

// peer is a page, as a test drives it.
type peer struct {
	t  *testing.T
	ws *websocket.Conn
	id string
	n  uint64
}

// secretOf is a secret as a page makes them, the same for the same words.
func secretOf(words string) string {
	hash := sha256.Sum256([]byte(words))
	return base64.RawURLEncoding.EncodeToString(hash[:16])
}

// server serves the app "games", or the one the query says. A page's token is
// "good", and one at a public address, with ?public, has none.
func server(t *testing.T) (*Manager, string) {
	t.Helper()
	m := New()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a := Access{App: "games", Own: func(token string) bool { return token == "good" }}
		if app := r.URL.Query().Get("app"); app != "" {
			a.App = app
		}
		if r.URL.Query().Has("public") {
			a.Own = nil
		}
		m.Serve(w, r, a)
	}))
	t.Cleanup(func() { m.Close(); srv.Close() })
	return m, "ws" + strings.TrimPrefix(srv.URL, "http")
}

func dial(t *testing.T, url string, protocols ...string) (*websocket.Conn, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	ws, res, err := websocket.Dial(ctx, url, &websocket.DialOptions{Subprotocols: protocols})
	if res != nil && res.Body != nil {
		_ = res.Body.Close()
	}
	return ws, err
}

func connect(t *testing.T, url string) *peer {
	t.Helper()
	ws, err := dial(t, url, Protocol)
	if err != nil {
		t.Fatal(err)
	}
	ws.SetReadLimit(-1)
	t.Cleanup(func() { _ = ws.CloseNow() })
	return &peer{t: t, ws: ws}
}

// visit is a page that has said who it is, by a key for name, with a token.
func visit(t *testing.T, url, name string) *peer {
	t.Helper()
	p := connect(t, url)
	p.is(name, "good")
	return p
}

func (p *peer) is(name, token string) said {
	p.t.Helper()
	got := p.ask("page", "key", secretOf(name), "token", token)
	_ = json.Unmarshal(got.Page, &p.id)
	return got
}

// stranger is a page at a public address that has said who it is.
func stranger(t *testing.T, url, name string) *peer {
	t.Helper()
	p := connect(t, url+"?public")
	p.is(name, "")
	return p
}

// invites has p let others in to at, and is the secret that does.
func (p *peer) invites(at string) string {
	p.t.Helper()
	p.ask("invite", "at", at, "invite", secretOf(p.id+at))
	return secretOf(p.id + at)
}

// later has m tidy as it would d from now.
func later(m *Manager, d time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tidyLocked(time.Now().Add(d))
}

func (p *peer) frame(typ websocket.MessageType, b []byte) {
	p.t.Helper()
	if err := p.ws.Write(p.t.Context(), typ, b); err != nil {
		p.t.Fatal(err)
	}
}

// begin sends a request without waiting for its answer, and gives its number.
func (p *peer) begin(do string, fields ...any) uint64 {
	p.t.Helper()
	p.n++
	req := map[string]any{"id": p.n, "do": do}
	var field any
	for i, v := range fields {
		if i%2 == 1 {
			req[fmt.Sprint(field)] = v
		}
		field = v
	}
	b, err := json.Marshal(req)
	if err != nil {
		p.t.Fatal(err)
	}
	p.frame(websocket.MessageText, b)
	return p.n
}

// ask is a request that is done, and what it gave. Nothing else may come before.
func (p *peer) ask(do string, fields ...any) said {
	p.t.Helper()
	n := p.begin(do, fields...)
	got := p.hear()
	if got.Re != n || got.Error != "" {
		p.t.Fatalf("%s %v: %+v", do, fields, got)
	}
	return got
}

// refused is a request that isn't done, for the reason want.
func (p *peer) refused(want, do string, fields ...any) {
	p.t.Helper()
	n := p.begin(do, fields...)
	if got := p.hear(); got.Re != n || got.Error != want || got.Message == "" {
		p.t.Fatalf("%s %v: %+v, not %s", do, fields, got, want)
	}
}

func (p *peer) read() (websocket.MessageType, []byte, error) {
	p.t.Helper()
	ctx, cancel := context.WithTimeout(p.t.Context(), 5*time.Second)
	defer cancel()
	return p.ws.Read(ctx)
}

// hear is the next that the manager says.
func (p *peer) hear() said {
	p.t.Helper()
	typ, b, err := p.read()
	if err != nil || typ != websocket.MessageText {
		p.t.Fatalf("heard %q, %v", b, err)
	}
	var s said
	if err := json.Unmarshal(b, &s); err != nil {
		p.t.Fatalf("%s: %v", b, err)
	}
	return s
}

// msg is a message as a page sends and gets it.
type msg struct {
	flags byte
	page  string // whom it is for, or from
	name  string
	data  string
}

func (m msg) bytes(t *testing.T) []byte {
	t.Helper()
	b := make([]byte, header-1, header+len(m.name)+len(m.data))
	b[0] = m.flags
	if m.page != "" {
		if n, err := base64.RawURLEncoding.Decode(b[1:], []byte(m.page)); n != len(pageID{}) || err != nil {
			t.Fatal(m.page, err)
		}
	}
	b = append(b, byte(len(m.name))) //nolint:gosec // G115: a test's names are short
	return append(append(b, m.name...), m.data...)
}

func (p *peer) send(m msg) {
	p.t.Helper()
	p.frame(websocket.MessageBinary, m.bytes(p.t))
}

// gets is a test's next message: want, and nothing before it.
func (p *peer) gets(want msg) {
	p.t.Helper()
	typ, b, err := p.read()
	if err != nil || typ != websocket.MessageBinary {
		p.t.Fatalf("heard %q, %v, not %+v", b, err, want)
	}
	if !bytes.Equal(b, want.bytes(p.t)) {
		p.t.Fatalf("got %q, not %+v", b, want)
	}
}

// quiet says that nothing more came: what p asks now is answered next.
func (p *peer) quiet() {
	p.t.Helper()
	p.ask("time")
}

// closed is the code p's socket is closed with, past anything it still hears.
func (p *peer) closed() websocket.StatusCode {
	p.t.Helper()
	for {
		if _, _, err := p.read(); err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				p.t.Fatal("still open")
			}
			return websocket.CloseStatus(err)
		}
	}
}

func TestNames(t *testing.T) {
	for name, want := range map[string]struct{ name, pattern bool }{
		"a": {true, true}, "game.4821.steer": {true, true}, "A-b_9.x": {true, true}, strings.Repeat("a", 255): {true, true},
		"": {}, ".": {}, "a.": {}, ".a": {}, "a..b": {}, "a b": {}, "é": {}, "a/b": {}, strings.Repeat("a", 256): {},
		"*": {false, true}, ">": {false, true}, "a.*.c": {false, true}, "a.>": {false, true}, "*.>": {false, true},
		"a.>.b": {}, "a*": {}, "a.b>": {},
		"~abcdefghijklmn_-.x": {true, true}, "~abcdefghijklmn_-.>": {false, true}, "~short.x": {}, "a.~abcdefghijklmn_-": {}, "~": {},
		"~abcdefghijklmn*-.x": {},
	} {
		if got := wordsOf(name, false) != nil; got != want.name {
			t.Errorf("%q as a name: %v", name, got)
		}
		if got := wordsOf(name, true) != nil; got != want.pattern {
			t.Errorf("%q as a pattern: %v", name, got)
		}
	}
	for _, c := range []struct {
		pattern, name string
		want          bool
	}{
		{"a.b", "a.b", true}, {"a.b", "a", false}, {"a.b", "a.b.c", false}, {"a.*", "a.b", true}, {"a.*", "a.b.c", false},
		{"a.*", "a", false}, {"a.>", "a.b.c", true}, {"a.>", "a", false}, {">", "a", true}, {"*.b", "a.b", true},
		{">", "~abcdefghijklmnop.x", false}, {"*.x", "~abcdefghijklmnop.x", false}, {"~abcdefghijklmnop.*", "~abcdefghijklmnop.x", true},
		{"~abcdefghijklmnoq.*", "~abcdefghijklmnop.x", false},
	} {
		if got := wordsOf(c.pattern, true).takes(wordsOf(c.name, false)); got != c.want {
			t.Errorf("%q takes %q: %v", c.pattern, c.name, got)
		}
	}
}

// What a page sends reaches every page that listens to the name then, once
// each and never itself, as it is and with who it is from.
func TestSend(t *testing.T) {
	_, url := server(t)
	a, b, c := visit(t, url, "a"), visit(t, url, "b"), visit(t, url, "c")
	a.ask("listen", "names", []string{"game.steer", "game.*"})
	b.ask("listen", "names", []string{"game.steer", "game.>", ">"})
	c.ask("listen", "names", []string{"other"})
	a.send(msg{flags: asJSON, name: "game.steer", data: `{"x":1}`})
	b.gets(msg{flags: asJSON, page: a.id, name: "game.steer", data: `{"x":1}`})
	b.send(msg{name: "game.steer", data: "\x00\xff"})
	b.send(msg{name: "game.steer.left"})
	a.gets(msg{page: b.id, name: "game.steer", data: "\x00\xff"})
	for _, p := range []*peer{a, b, c} {
		p.quiet()
	}

	// To one page: it alone gets it, if it listens. A page can be that one itself.
	c.ask("listen", "names", []string{"game.steer"})
	a.send(msg{page: b.id, name: "game.steer", data: "one"})
	b.gets(msg{flags: alone, page: a.id, name: "game.steer", data: "one"})
	b.send(msg{page: b.id, name: "game.steer", data: "me"})
	b.gets(msg{flags: alone, page: b.id, name: "game.steer", data: "me"})
	b.send(msg{page: c.id, name: "elsewhere", data: "not heard"})
	b.send(msg{page: "AAAAAAAAAAAAAAAB", name: "game.steer", data: "nobody"})
	for _, p := range []*peer{a, b, c} {
		p.quiet()
	}

	// What is no longer listened to doesn't come.
	b.ask("listen", "names", []string{"game.steer", "game.>", "never"}, "off", true)
	a.send(msg{name: "game.steer", data: "all"})
	b.gets(msg{page: a.id, name: "game.steer", data: "all"}) // by ">"
	b.ask("listen", "names", []string{">"}, "off", true)
	a.send(msg{name: "game.steer", data: "gone"})
	c.gets(msg{page: a.id, name: "game.steer", data: "all"})
	c.gets(msg{page: a.id, name: "game.steer", data: "gone"})
	b.quiet()
}

// The app's own names are for a page that has the app's token, and the names of
// one app never reach another's page.
func TestOwnNames(t *testing.T) {
	_, url := server(t)
	good := connect(t, url)
	if !good.is("good", "good").Own {
		t.Fatal("a page with the token has no names")
	}
	good.ask("listen", "names", []string{">"})
	for query, token := range map[string]string{"": "", "?": "bad", "?public": "good"} {
		p := connect(t, url+query)
		if p.is("p"+query, token).Own {
			t.Fatalf("%q with %q has the app's names", query, token)
		}
		for _, name := range []string{"a", ">", "*.b"} {
			p.refused("forbidden", "listen", "names", []string{name})
		}
		p.refused("forbidden", "here", "at", "a")
		p.refused("forbidden", "who", "at", "a")
		p.refused("forbidden", "invite", "at", "a", "invite", secretOf("a"))
		p.send(msg{name: "a", data: "x"})
		if got := p.hear(); got.Error != "forbidden" || got.Name != "a" {
			t.Fatalf("%q sent on the app's names: %+v", query, got)
		}
	}
	other := visit(t, url+"?app=other", "other")
	other.send(msg{name: "a", data: "x"})
	other.quiet()
	good.quiet()
}

// The names under a page's number are its own, wherever it is, and no other
// page has them without an invitation, though it knows them.
func TestPagesOwnNames(t *testing.T) {
	_, url := server(t)
	host, home, out := stranger(t, url, "host"), visit(t, url, "home"), stranger(t, url, "out")
	game := "~" + host.id + ".game"
	host.ask("listen", "names", []string{"~" + host.id + ".>"})
	home.ask("listen", "names", []string{">", "*.game", "*.game.steer"})
	for _, p := range []*peer{home, out} {
		for _, name := range []string{game, game + ".steer", "~" + host.id, "~" + host.id + ".>", game + ".*"} {
			p.refused("forbidden", "listen", "names", []string{name})
		}
		p.refused("forbidden", "here", "at", game)
		p.refused("forbidden", "who", "at", game)
		p.refused("forbidden", "invite", "at", game, "invite", secretOf("mine"))
		p.refused("gone", "enter", "at", game, "invite", secretOf("guessed"))
		p.send(msg{name: game + ".steer", data: "let me in"})
		if got := p.hear(); got.Error != "forbidden" {
			t.Fatalf("heard %+v", got)
		}
	}
	host.send(msg{name: game + ".steer", data: "all"})
	host.send(msg{page: out.id, name: game + ".steer", data: "you"})
	for _, p := range []*peer{host, home, out} {
		p.quiet()
	}
}

// An invitation lets a page in to one namespace, whoever gives it, and to
// nothing else.
func TestInvite(t *testing.T) {
	_, url := server(t)
	for _, side := range []string{"home", "public"} {
		host, game := visit(t, url, "host "+side), "game.4821"
		if side == "public" {
			host = stranger(t, url, "host "+side)
			game = "~" + host.id + ".game"
		}
		invite := host.invites(game)
		host.ask("listen", "names", []string{game + ".>", game})
		in, out := stranger(t, url, "in "+side), stranger(t, url, "out "+side)
		for _, with := range []string{"", "short", secretOf("wrong")} {
			out.refused("gone", "enter", "at", game, "invite", with)
		}
		out.refused("gone", "enter", "at", game+".steer", "invite", invite)
		out.refused("gone", "enter", "invite", invite)
		in.ask("enter", "at", game, "invite", invite)
		in.ask("listen", "names", []string{game + ".steer"})
		for _, name := range []string{"a", "game", game + "2", "game.>", "*.4821", game[:len(game)-1] + ".x"} {
			in.refused("forbidden", "listen", "names", []string{name})
		}
		// Whose names they are invites to them. A page that came passes on what it came by.
		in.refused("forbidden", "invite", "at", game, "invite", secretOf("another"))
		in.send(msg{name: game + ".steer", data: "left"})
		host.gets(msg{page: in.id, name: game + ".steer", data: "left"})
		host.send(msg{name: game, data: "all"})
		host.send(msg{name: game + ".steer", data: "ok"})
		in.gets(msg{page: host.id, name: game + ".steer", data: "ok"})
		out.quiet()
	}
}

// Several may give an invitation to the same namespace, each with a secret of
// its own. One that no longer gives it leaves those it let in where they are.
func TestInviteOff(t *testing.T) {
	m, url := server(t)
	host, second := visit(t, url, "host"), visit(t, url, "second")
	one, other := host.invites("game.1"), secretOf("other")
	second.ask("invite", "at", "game.1", "invite", other)
	second.refused("invalid", "invite", "at", "game.2", "invite", other)
	for _, bad := range [][]any{{}, {"at", "game.1"}, {"at", "game.*", "invite", one}, {"at", "", "invite", one}, {"at", "game.1", "invite", one + "x"}} {
		host.refused("invalid", "invite", bad...)
	}
	in := stranger(t, url, "in")
	in.ask("enter", "at", "game.1", "invite", one)
	in.ask("listen", "names", []string{"game.1.>"})
	in.refused("forbidden", "invite", "at", "game.1", "invite", one, "off", true)
	host.ask("invite", "at", "game.1", "invite", secretOf("never given"), "off", true)
	for range 2 {
		host.ask("invite", "at", "game.1", "invite", one, "off", true)
	}
	later(m, unused+time.Second)
	host.send(msg{name: "game.1.x", data: "still"})
	in.gets(msg{page: host.id, name: "game.1.x", data: "still"})
	stranger(t, url, "late").ask("enter", "at", "game.1", "invite", one)
	second.ask("invite", "at", "game.1", "invite", other, "off", true)
	later(m, unused+time.Second)
	stranger(t, url, "too late").refused("gone", "enter", "at", "game.1", "invite", other)
	// The same secret may be given again.
	second.ask("invite", "at", "game.1", "invite", other)
	stranger(t, url, "back").ask("enter", "at", "game.1", "invite", other)
}

// Who follows a namespace gets everyone here, then each change.
func TestHere(t *testing.T) {
	_, url := server(t)
	a, b, c := visit(t, url, "a"), visit(t, url, "b"), visit(t, url, "c")
	if got := a.ask("who", "at", "game"); len(got.Pages) != 0 {
		t.Fatalf("here at first: %+v", got.Pages)
	}
	change := func(p *peer, want pageView) {
		t.Helper()
		got := p.hear()
		var now pageView
		if err := json.Unmarshal(got.Page, &now); err != nil || got.Who != "game" || !reflect.DeepEqual(now, want) {
			t.Fatalf("heard %+v, %s, not %+v", got, got.Page, want)
		}
	}
	gone := func(p *peer, id string) {
		t.Helper()
		if got := p.hear(); got.Who != "game" || got.Gone != id {
			t.Fatalf("heard %+v, not that %s is gone", got, id)
		}
	}
	if got := b.ask("here", "at", "game", "about", map[string]string{"name": "B"}); got.N != 1 || got.Of != 1 {
		t.Fatalf("the first here is %d of %d", got.N, got.Of)
	}
	change(a, pageView{ID: b.id, N: 1, Connected: true, About: []byte(`{"name":"B"}`)})
	c.ask("here", "at", "game")
	change(a, pageView{ID: c.id, N: 2, Connected: true})
	// It says something else of itself, with its number as before.
	if got := c.ask("here", "at", "game", "about", 7); got.N != 2 || got.Of != 2 {
		t.Fatalf("its number became %d of %d", got.N, got.Of)
	}
	change(a, pageView{ID: c.id, N: 2, Connected: true, About: []byte(`7`)})
	if got := a.ask("who", "at", "game").Pages; len(got) != 2 || got[0].ID != b.id || got[1].ID != c.id {
		t.Fatalf("here: %+v", got)
	}
	// The lowest number is free again, once its page is no longer here.
	b.ask("here", "at", "game", "off", true)
	gone(a, b.id)
	a.begin("here", "at", "game")
	if got := a.hear(); got.N != 1 {
		t.Fatalf("a's number is %d", got.N)
	}
	change(a, pageView{ID: a.id, N: 1, Connected: true})
	// Nobody keeps a place for a page that didn't ask for it.
	_ = c.ws.CloseNow()
	gone(a, c.id)
	a.ask("who", "at", "game", "off", true)
	b.ask("here", "at", "game")
	a.quiet()

	// A name with others under it is a namespace of its own.
	if got := a.ask("who", "at", "game.players").Pages; len(got) != 0 {
		t.Fatalf("under it: %+v", got)
	}
}

// One place among several pages goes to one of them.
func TestMax(t *testing.T) {
	_, url := server(t)
	a, b := visit(t, url, "a"), visit(t, url, "b")
	a.ask("here", "at", "lead", "max", 1)
	b.refused("full", "here", "at", "lead", "max", 1)
	a.ask("here", "at", "lead", "max", 1, "about", "still")
	b.ask("who", "at", "lead")
	a.ask("here", "at", "lead", "off", true)
	if got := b.hear(); got.Gone != a.id {
		t.Fatalf("heard %+v", got)
	}
	if got := b.ask("here", "at", "lead", "max", 1, "keep", 2.5); got.N != 1 {
		t.Fatalf("the place is number %d", got.N)
	}
}

// A page that comes back with its key has its place, with its number, for as
// long as it asked.
func TestComesBack(t *testing.T) {
	m, url := server(t)
	host := visit(t, url, "host")
	invite := host.invites("game")
	host.ask("who", "at", "game")
	comes := func(name string) *peer {
		t.Helper()
		p := stranger(t, url, name)
		p.ask("enter", "at", "game", "invite", invite)
		return p
	}
	view := func(p *peer) pageView {
		t.Helper()
		var v pageView
		if got := p.hear(); json.Unmarshal(got.Page, &v) != nil {
			t.Fatalf("heard %+v", got)
		}
		return v
	}
	pad := comes("pad")
	pad.ask("here", "at", "game", "about", "pad", "keep", 60)
	view(host)
	_ = pad.ws.CloseNow()
	if v := view(host); v.Connected || v.ID != pad.id {
		t.Fatalf("away: %+v", v)
	}
	// Another page takes a number of its own meanwhile.
	other := comes("other")
	if got := other.ask("here", "at", "game"); got.N != 2 {
		t.Fatalf("another came as number %d", got.N)
	}
	view(host)
	back := comes("pad")
	if back.id != pad.id {
		t.Fatalf("%s came back as %s", pad.id, back.id)
	}
	if got := back.ask("here", "at", "game", "about", "pad", "keep", 60); got.N != 1 {
		t.Fatalf("came back as number %d", got.N)
	}
	if v := view(host); !v.Connected || v.N != 1 || string(v.About) != `"pad"` {
		t.Fatalf("back: %+v", v)
	}

	// While the one before still looks connected, the others hear nothing of it.
	again := comes("pad")
	if code := back.closed(); code != CloseReplaced {
		t.Fatalf("the earlier one was closed with %d", code)
	}
	again.ask("here", "at", "game", "about", "pad", "keep", 60)
	host.quiet()
	// It says something new as it comes back: that is told.
	comes("pad").ask("here", "at", "game", "about", "new", "keep", 60)
	if v := view(host); !v.Connected || string(v.About) != `"new"` {
		t.Fatalf("changed: %+v", v)
	}
	// One that connects and never says that it is here goes away after all.
	comes("pad")
	host.quiet()
	later(m, comesBack+time.Second)
	if v := view(host); v.Connected {
		t.Fatalf("still here: %+v", v)
	}
	later(m, 2*time.Minute)
	if got := host.hear(); got.Gone != pad.id {
		t.Fatalf("heard %+v", got)
	}
}

// However long a page asks for, its place is kept for a day at most.
func TestKeptADay(t *testing.T) {
	m, url := server(t)
	p, other := visit(t, url, "p"), visit(t, url, "other")
	p.ask("here", "at", "x", "keep", 1e300)
	other.ask("who", "at", "x")
	_ = p.ws.CloseNow()
	other.hear() // it is away
	later(m, longest-time.Minute)
	other.quiet()
	later(m, longest+time.Minute)
	if got := other.hear(); got.Gone != p.id {
		t.Fatalf("heard %+v", got)
	}
}

// Whoever has been connected the longest comes first, for everyone: not a page
// that was away, nor one that was loaded again, whatever their numbers.
func TestLongestFirst(t *testing.T) {
	_, url := server(t)
	host := visit(t, url, "host")
	comes := func(name string, more ...any) *peer {
		t.Helper()
		p := connect(t, url)
		_ = json.Unmarshal(p.ask("page", append([]any{"key", secretOf(name), "token", "good"}, more...)...).Page, &p.id)
		p.ask("here", "at", "game", "keep", 60)
		return p
	}
	a, b, c := comes("a"), comes("b"), comes("c")
	first := func(want ...*peer) {
		t.Helper()
		pages := host.ask("who", "at", "game").Pages
		host.ask("who", "at", "game", "off", true)
		var got, ids []string
		for _, p := range pages {
			if p.Connected {
				got = append(got, p.ID)
			}
		}
		for _, p := range want {
			ids = append(ids, p.id)
		}
		if !slices.Equal(got, ids) {
			t.Fatalf("connected: %v, not %v", got, ids)
		}
	}
	first(a, b, c)
	b.ask("here", "at", "game", "about", "new", "keep", 60)
	first(a, b, c)
	host.ask("who", "at", "game")
	_ = a.ws.CloseNow()
	host.hear()
	first(b, c)
	a = comes("a")
	first(b, c, a)
	// One that looked connected all the time is where it was, unless it was loaded again.
	b = comes("b")
	first(b, c, a)
	b = comes("b", "new", true)
	first(c, a, b)
	// A number that is free again says nothing of who was first.
	a.ask("here", "at", "game", "off", true)
	d := comes("d")
	if got := d.ask("here", "at", "game", "keep", 60); got.N != 1 {
		t.Fatalf("the lowest number that was free is %d", got.N)
	}
	first(c, b, d)
}

// A page says who it is once, before anything else.
func TestWho(t *testing.T) {
	m, url := server(t)
	p := connect(t, url)
	p.ask("time")
	p.refused("invalid", "listen", "names", []string{"a"})
	p.refused("invalid", "page", "key", "short")
	p.refused("invalid", "page", "key", strings.Repeat("+", 22))
	p.is("first", "good")
	p.is("second", "good") // nothing was asked for yet
	p.ask("here", "at", "a")
	p.refused("invalid", "page", "key", secretOf("third"))
	p.ask("here", "at", "a", "off", true)
	p.is("third", "good")
	p.ask("listen", "names", []string{"a"})
	p.refused("invalid", "page", "key", secretOf("fourth"))

	// A key with the number of a page whose key is another isn't that page's.
	m.mu.Lock()
	for _, page := range m.apps["games"].pages {
		page.key[len(page.key)-1]++
	}
	m.mu.Unlock()
	connect(t, url).refused("invalid", "page", "key", secretOf("third"))

	q := connect(t, url)
	q.frame(websocket.MessageBinary, msg{name: "a", data: "x"}.bytes(t))
	if code := q.closed(); code != ClosePolicy {
		t.Fatalf("a message from nobody was answered %d", code)
	}
}

// An invitation lasts while a page gives it or came by it, and for a while
// after. Nothing is left of what is over.
func TestUnused(t *testing.T) {
	m, url := server(t)
	holds := func(invite string) bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.apps["games"].invitations[sha256.Sum256([]byte(invite))] != nil
	}
	other := visit(t, url, "other")
	left := func(invite string) {
		t.Helper()
		for empty := false; !empty; other.quiet() {
			m.mu.Lock()
			empty = len(m.apps["games"].invitations[sha256.Sum256([]byte(invite))].in) == 0
			m.mu.Unlock()
		}
	}
	host, pad := visit(t, url, "host"), stranger(t, url, "pad")
	one, two := host.invites("one"), host.invites("two")
	pad.ask("enter", "at", "two", "invite", two)
	pad.ask("here", "at", "two.players", "keep", 60)
	later(m, time.Hour)
	_ = host.ws.CloseNow()
	left(one)
	later(m, unused-time.Second)
	if !holds(one) {
		t.Fatal("over at once")
	}
	later(m, unused+time.Second)
	if holds(one) || !holds(two) {
		t.Fatal("the one nobody uses goes, and the other stays")
	}
	_ = pad.ws.CloseNow()
	left(two)
	later(m, unused+time.Second)
	if holds(two) {
		t.Fatal("one nobody uses stays")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.places != 0 || m.abouts != 0 || m.invitations != 0 {
		t.Fatalf("left over: %d places, %d bytes, %d invitations", m.places, m.abouts, m.invitations)
	}
}

// A page that goes leaves nothing behind but a place it asked to keep.
func TestNothingLeft(t *testing.T) {
	m, url := server(t)
	stays, p := visit(t, url, "stays"), visit(t, url, "p")
	stays.ask("who", "at", "x")
	p.ask("listen", "names", []string{"a", "a.*", "b.>"})
	p.ask("who", "at", "y")
	p.ask("here", "at", "x", "about", "p")
	stays.hear()
	_ = p.ws.CloseNow()
	if got := stays.hear(); got.Gone != p.id {
		t.Fatalf("heard %+v", got)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	a := m.apps["games"]
	if len(a.names)+len(a.patterns)+a.found != 0 || len(a.lists) != 1 || len(a.pages) != 1 || m.places+m.abouts != 0 {
		t.Fatalf("left: %d names, %d patterns, %d lists, %d pages, %d places", len(a.names), a.found, len(a.lists), len(a.pages), m.places)
	}
}

// Every bound holds, and what is over it leaves what was there as it was.
func TestLimits(t *testing.T) {
	_, url := server(t)
	p := visit(t, url, "p")
	many := func(n int, format string) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = fmt.Sprintf(format, i)
		}
		return out
	}
	p.refused("limit", "listen", "names", many(pageNames+1, "a.%d"))
	p.refused("limit", "listen", "names", many(pagePatterns+1, "a.%d.*"))
	p.refused("invalid", "listen", "names", []string{"fine", "not fine"})
	p.ask("listen", "names", many(pageNames, "a.%d"))
	p.ask("listen", "names", many(pageNames, "a.%d")) // the same again is no more
	p.refused("limit", "listen", "names", []string{"b"})
	p.ask("listen", "names", many(pageNames, "a.%d"), "off", true)
	for i := range pageLists {
		p.ask("here", "at", fmt.Sprint("here.", i))
		p.ask("who", "at", fmt.Sprint("who.", i))
	}
	p.refused("limit", "here", "at", "here.more")
	p.refused("limit", "who", "at", "who.more")
	p.refused("limit", "here", "at", "here.1", "about", strings.Repeat("x", maxAbout))
	for i := range appInvitations {
		if i%pageInvitations == 0 {
			p = visit(t, url, fmt.Sprint("host", i))
		}
		p.ask("invite", "at", "game", "invite", secretOf(fmt.Sprint(i)))
	}
	p.refused("limit", "invite", "at", "game", "invite", secretOf("more"))
	p.refused("limit", "enter", "at", "game", "invite", secretOf("0"))
	p.ask("invite", "at", "game", "invite", secretOf(fmt.Sprint(appInvitations-1))) // the same again is no more
	visit(t, url, "last").refused("limit", "invite", "at", "game", "invite", secretOf("more"))
	for i := range appClients - 2 - appInvitations/pageInvitations {
		if ws, err := dial(t, url, Protocol); err != nil {
			t.Fatalf("connection %d: %v", i, err)
		} else {
			t.Cleanup(func() { _ = ws.CloseNow() })
		}
	}
	if _, err := dial(t, url, Protocol); err == nil {
		t.Fatal("connections without end")
	}
	if _, err := dial(t, url+"?app=other", Protocol); err != nil {
		t.Fatalf("another app's: %v", err)
	}
}

// What an app says of its pages is bounded in all.
func TestAboutsInAll(t *testing.T) {
	m, url := server(t)
	a, b := visit(t, url, "a"), visit(t, url, "b")
	a.ask("here", "at", "x", "about", "1234")
	m.mu.Lock()
	m.apps["games"].abouts += appAbouts - 10
	m.abouts += appAbouts - 10
	m.mu.Unlock()
	b.refused("limit", "here", "at", "x", "about", "12345")
	b.ask("here", "at", "x")
	a.ask("here", "at", "x", "about", "12")
	a.refused("limit", "here", "at", "x", "about", "123456789")
	a.ask("here", "at", "x", "off", true)
	m.mu.Lock()
	defer m.mu.Unlock()
	if left := m.apps["games"].abouts; left != appAbouts-10 || m.abouts != left {
		t.Fatalf("%d and %d bytes left", left, m.abouts)
	}
}

// What an app's pages have together is bounded, and so is what all apps' have.
func TestLimitsInAll(t *testing.T) {
	m, url := server(t)
	p := visit(t, url, "p")
	app := m.apps["games"]
	for _, c := range []struct {
		count *int
		full  int
		do    string
		with  []any
	}{
		{&app.places, appPlaces, "here", []any{"at", "x"}},
		{&m.places, totalPlaces, "here", []any{"at", "x"}},
		{&app.abouts, appAbouts, "here", []any{"at", "x", "about", "a"}},
		{&m.abouts, totalAbouts, "here", []any{"at", "x", "about", "a"}},
		{&app.found, appPatterns, "listen", []any{"names", []string{"x.*"}}},
		{&m.invitations, totalInvitations, "invite", []any{"at", "x", "invite", secretOf("x")}},
	} {
		others := func(n int) {
			m.mu.Lock()
			defer m.mu.Unlock()
			*c.count += n
		}
		others(c.full)
		p.refused("limit", c.do, c.with...)
		others(-c.full)
		p.ask(c.do, c.with...)
		p.ask(c.do, append(c.with, "off", true)...)
	}
	m.mu.Lock()
	for len(m.clients) < totalClients {
		m.clients[&client{}] = struct{}{}
	}
	m.mu.Unlock()
	if _, err := dial(t, url+"?app=other", Protocol); err == nil {
		t.Fatal("connections without end")
	}
}

func TestCloseCodes(t *testing.T) {
	m, url := server(t)
	if ws, err := dial(t, url, "chat"); err == nil {
		if _, _, err := ws.Read(t.Context()); websocket.CloseStatus(err) != websocket.StatusProtocolError {
			t.Fatalf("another protocol: %v", err)
		}
	}
	for name, send := range map[string]struct {
		typ  websocket.MessageType
		b    []byte
		want websocket.StatusCode
	}{
		"no JSON":        {websocket.MessageText, []byte("hello"), ClosePolicy},
		"an event":       {websocket.MessageText, []byte(`{"specversion":"1.0","id":"a","type":"example.join","source":"/"}`), ClosePolicy},
		"too much text":  {websocket.MessageText, bytes.Repeat([]byte(" "), maxText+1), CloseTooBig},
		"no message":     {websocket.MessageBinary, []byte{0}, ClosePolicy},
		"a short name":   {websocket.MessageBinary, append(make([]byte, header-1), 200, 'a'), ClosePolicy},
		"a pattern":      {websocket.MessageBinary, msg{name: "a.*", data: "x"}.bytes(t), ClosePolicy},
		"an unused flag": {websocket.MessageBinary, msg{flags: 8, name: "a", data: "x"}.bytes(t), ClosePolicy},
		"another's flag": {websocket.MessageBinary, msg{flags: alone, name: "a", data: "x"}.bytes(t), ClosePolicy},
	} {
		p := visit(t, url, "p")
		p.frame(send.typ, send.b)
		if got := p.closed(); got != send.want {
			t.Errorf("%s: closed with %d, not %d", name, got, send.want)
		}
	}
	// A request that can't be read is answered, and the others go on.
	p := visit(t, url, "p")
	for _, bad := range []string{`{"id":7,"do":"who","at":7}`, `{"id":7,"do":"who","at":"a","more":1}`, `{"id":7,"do":"who","at":null}`,
		`{"id":7,"do":"here","at":"a","about":"\ud800"}`, `{"id":7,"do":"dance"}`, `{"id":7}`} {
		p.frame(websocket.MessageText, []byte(bad))
		if got := p.hear(); got.Re != 7 || got.Error != "invalid" {
			t.Errorf("%s: %+v", bad, got)
		}
	}
	p.quiet()
	m.Close()
	if got := p.closed(); got != -1 {
		t.Fatalf("shut down with %d", got)
	}
}

// Text that isn't UTF-8 would close every page it was passed on to. It goes no
// further than the one that sent it.
func TestNotText(t *testing.T) {
	_, url := server(t)
	a, b := visit(t, url, "a"), visit(t, url, "b")
	b.ask("who", "at", "x")
	a.frame(websocket.MessageText, []byte(`{"id":7,"do":"here","at":"x","about":"`+"\xff"+`"}`))
	if got := a.hear(); got.Re != 7 || got.Error != "invalid" {
		t.Fatalf("%+v", got)
	}
	b.quiet()
	a.frame(websocket.MessageText, []byte("\xff"))
	if code := a.closed(); code != ClosePolicy {
		t.Fatalf("closed with %d", code)
	}
	b.quiet()
}

// Large messages and bursts have room within the limits.
func TestBurst(t *testing.T) {
	_, url := server(t)
	a, b := visit(t, url, "a"), visit(t, url, "b")
	b.ask("listen", "names", []string{"x"})
	big := msg{name: "x", data: strings.Repeat("x", maxData)}
	a.send(big)
	big.page = a.id
	b.gets(big)
	// Each burst is read before the next, so the limit for a slow reader is
	// independent of how the sender and writer happen to be scheduled.
	for range 10 {
		for range 100 {
			a.send(msg{name: "x"})
		}
		for range 100 {
			b.gets(msg{page: a.id, name: "x"})
		}
	}
}

// Replacing an app ends what it had, and each page hears why.
func TestForget(t *testing.T) {
	m, url := server(t)
	host, plain, guest := visit(t, url, "host"), visit(t, url, "plain"), stranger(t, url, "guest")
	other := visit(t, url+"?app=other", "other")
	other.ask("here", "at", "x", "about", "stays")
	guest.ask("enter", "at", "game", "invite", host.invites("game"))
	guest.ask("here", "at", "game", "keep", 60)
	plain.ask("here", "at", "x", "about", "goes", "keep", 60)
	m.Forget("games")
	for _, p := range []*peer{host, plain, guest} {
		if got := p.closed(); got != websocket.StatusGoingAway {
			t.Fatalf("closed with %d", got)
		}
	}
	other.quiet()
	fresh := visit(t, url, "plain")
	if got := fresh.ask("who", "at", "x").Pages; len(got) != 0 {
		t.Fatalf("the app that took its place has %+v", got)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.places != 1 || m.abouts != len(`"stays"`) || m.invitations != 0 {
		t.Fatalf("left over: %d places, %d bytes, %d invitations", m.places, m.abouts, m.invitations)
	}
}

// Messages, and what is told of who is here, come in the order they happened.
func TestOrder(t *testing.T) {
	_, url := server(t)
	a, b := visit(t, url, "a"), visit(t, url, "b")
	a.ask("listen", "names", []string{"x"})
	a.ask("who", "at", "x")
	b.begin("here", "at", "x")
	for i := range 200 {
		b.send(msg{name: "x", data: fmt.Sprint(i)})
	}
	b.begin("here", "at", "x", "off", true)
	if got := a.hear(); got.Who != "x" || got.Page == nil {
		t.Fatalf("first %+v", got)
	}
	for i := range 200 {
		a.gets(msg{page: b.id, name: "x", data: fmt.Sprint(i)})
	}
	if got := a.hear(); got.Gone != b.id {
		t.Fatalf("last %+v", got)
	}
}
