package shell

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/mlkem"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/matapao/ytre/internal/network"
)

// homeNet stands in for the computer's network: a router in reach with a
// password, until it is off.
type homeNet struct {
	on     network.Status
	joined network.Home
	shared network.Hotspot
	off    bool
	calls  []string
}

const (
	routerKey = "riktig passord"
	boxKey    = "min egen boks"
)

func (n *homeNet) Status(context.Context) (network.Status, error) { return n.on, nil }

func (n *homeNet) Scan(context.Context) ([]network.Wifi, error) {
	if n.on.Hotspot {
		return nil, errors.New("the radio is busy")
	}
	return []network.Wifi{{Name: "Hjemme", Signal: 80, Security: network.WPA2}, {Name: "Kafé", Signal: 40}}, nil
}

func (n *homeNet) Join(_ context.Context, h network.Home) error {
	n.calls = append(n.calls, "join "+h.Name)
	n.on.Hotspot = false
	switch {
	case n.off || h.Name == "Borte":
		return network.ErrNotFound
	case h.Name == "Hjemme" && h.Password != routerKey:
		return network.ErrPassword
	}
	n.joined, n.on.Wifi = h, h.Name
	return nil
}

func (n *homeNet) Rejoin(context.Context) error {
	n.calls = append(n.calls, "rejoin")
	if n.on.Hotspot = false; n.off {
		return network.ErrNotFound
	}
	n.on.Wifi = n.joined.Name
	return nil
}

func (n *homeNet) Forget(context.Context) error {
	n.joined, n.on.Wifi = network.Home{}, ""
	return nil
}

func (n *homeNet) Share(_ context.Context, h network.Hotspot) error {
	n.shared, n.on.Hotspot, n.on.Wifi = h, true, ""
	return nil
}

func (n *homeNet) Unshare(context.Context) error {
	n.on.Hotspot = false
	return nil
}

type setupEnv struct {
	*directEnv
	from  string // whose requests they are, by their address: the documentation's own when it is ""
	u     *setup
	net   *homeNet
	page  http.Handler
	place []string
	told  []int64 // the times it was given
}

func newSetupEnv(t *testing.T) *setupEnv {
	t.Helper()
	e := &setupEnv{directEnv: newDirect(t), net: &homeNet{on: network.Status{Radio: true}}}
	e.again()
	return e
}

// again is the shell started once more, with what it kept.
func (e *setupEnv) again() {
	e.t.Helper()
	u, err := newSetup(e.s, e.net)
	if err != nil {
		e.t.Fatal(err)
	}
	u.times.answer = 0
	u.screen = func() bool { return false }
	u.local = func(_ context.Context, country, zone, language string) error {
		e.place = []string{country, zone, language}
		return nil
	}
	u.clock = func(_ context.Context, now int64) error {
		e.told = append(e.told, now)
		return nil
	}
	e.u, e.page = u, u.setupHandler()
}

// ask asks the setup page's address, over the hotspot unless at is another of
// the computer's addresses.
func (e *setupEnv) ask(method, host, path, body, at string) *httptest.ResponseRecorder {
	e.t.Helper()
	req := httptest.NewRequestWithContext(e.t.Context(), method, "http://"+host+path, strings.NewReader(body))
	if at == "" {
		at = network.Address
	}
	local := &net.TCPAddr{IP: net.ParseIP(at), Port: 80}
	if e.from != "" {
		req.RemoteAddr = net.JoinHostPort(e.from, "1")
	}
	w := httptest.NewRecorder()
	e.page.ServeHTTP(w, req.WithContext(context.WithValue(req.Context(), http.LocalAddrContextKey, local)))
	return w
}

func (e *setupEnv) seen(at string) (v setupView) {
	e.t.Helper()
	w := e.ask("GET", "127.0.0.1", "/setup/state?zone=Europe/Oslo", "", at)
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &v) != nil {
		e.t.Fatalf("the state: %d %s", w.Code, w.Body)
	}
	return v
}

// A password opens as it was set, and as the page sends it, without the
// spaces at its ends; one of spaces alone never without them.
func TestPasswordWithoutItsSpaces(t *testing.T) {
	key, err := newSetupKey()
	if err != nil {
		t.Fatal(err)
	}
	opens := func(stored, sent string) bool {
		body, _ := sealFor(t, key.public(), struct{}{}, sent)
		var in sealed
		if err := json.Unmarshal([]byte(body), &in); err != nil {
			t.Fatal(err)
		}
		_, _, err := openPassword(key, in, stored)
		return err == nil
	}
	for _, c := range []struct {
		stored, sent string
		want         bool
	}{
		{" edge pass ", " edge pass ", true},
		{" edge pass ", "edge pass", true},
		{"edgepass", "edgepass", true},
		{"edgepass", "edgepas", false},
		{"        ", "", false},
	} {
		if got := opens(c.stored, c.sent); got != c.want {
			t.Errorf("%q sent for %q: %v", c.sent, c.stored, got)
		}
	}
}

// sealFor seals message as the page does (ui/seal.ts), and opens the answer.
func sealFor(t *testing.T, to []byte, message any, secret string) (string, func([]byte) []byte) {
	t.Helper()
	own, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ecdh.P256().NewPublicKey(to[:65])
	if err != nil {
		t.Fatal(err)
	}
	shared, err := own.ECDH(key)
	if err != nil {
		t.Fatal(err)
	}
	kem, err := mlkem.NewEncapsulationKey768(to[65:])
	if err != nil {
		t.Fatal(err)
	}
	other, ciphertext := kem.Encapsulate()
	shared = append(shared, other...)
	from := slices.Concat(own.PublicKey().Bytes(), ciphertext)
	salt := sha256.Sum256(slices.Concat(from, to))
	if secret != "" {
		stretched, _ := pbkdf2.Key(sha256.New, secret, salt[:], 100_000, 32)
		shared = append(shared, stretched...)
	}
	aead := func(way string) cipher.AEAD {
		k, err := hkdf.Key(sha256.New, shared, salt[:], "ytre setup v2 "+way, 32)
		if err != nil {
			t.Fatal(err)
		}
		block, _ := aes.NewCipher(k)
		a, _ := cipher.NewGCM(block)
		return a
	}
	plain, _ := json.Marshal(message)
	nonce := make([]byte, 12)
	_, _ = rand.Read(nonce)
	b, _ := json.Marshal(sealed{From: from, Box: aead("to the computer").Seal(nonce, nonce, plain, nil)})
	return string(b), func(answer []byte) []byte {
		var in sealed
		if json.Unmarshal(answer, &in) != nil || len(in.Box) < 12 {
			t.Fatalf("not sealed: %s", answer)
		}
		out, err := aead("to the page").Open(nil, in.Box[:12], in.Box[12:], nil)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
}

func (e *setupEnv) choose(f setupForm) int {
	e.t.Helper()
	body, _ := sealFor(e.t, e.u.key.public(), f, "")
	w := e.ask("POST", "127.0.0.1", "/setup", body, "")
	if w.Code == http.StatusAccepted {
		e.u.apply(e.t.Context(), <-e.u.asked)
	}
	return w.Code
}

var atHome = setupForm{Wifi: "Hjemme", Key: routerKey, Password: boxKey, Country: "NO", Zone: "Europe/Oslo", Language: "nb"}

func TestSealedByThePage(t *testing.T) {
	b, err := os.ReadFile("testdata/sealed.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Priv   []byte
		Seed   []byte
		Sealed sealed
	}
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	point, err := ecdh.P256().NewPrivateKey(v.Priv)
	if err != nil {
		t.Fatal(err)
	}
	kem, err := mlkem.NewDecapsulationKey768(v.Seed)
	if err != nil {
		t.Fatal(err)
	}
	key := &setupKey{point, kem}
	plain, _, err := openSealed(key, v.Sealed, "4k7m-q2xd-9fht")
	if err != nil || string(plain) != `{"wifi":"Hjemme æøå","key":"åpen 123"}` {
		t.Fatalf("%v %s", err, plain)
	}
	if _, _, err := openSealed(key, v.Sealed, "another password"); err == nil {
		t.Fatal("opened without the password")
	}
}

// From a card that was just written to a device that manages the computer.
func TestSetup(t *testing.T) {
	e := newSetupEnv(t)
	e.u.look(t.Context())
	if !e.net.on.Hotspot || !e.net.shared.Setup || e.net.shared.Password != "" {
		t.Fatalf("the hotspot: %+v", e.net.shared)
	}
	// Whatever a phone looks for leads to the page, but only over the hotspot.
	for _, at := range []struct {
		host, path string
	}{{"connectivity.example", "/generate_204"}, {"127.0.0.1", "/"}} {
		w := e.ask("GET", at.host, at.path, "", "")
		if w.Code != 200 || !strings.Contains(w.Body.String(), "/shell/js/setup-page.js") {
			t.Fatalf("%s%s: %d", at.host, at.path, w.Code)
		}
	}
	if w := e.ask("GET", "connectivity.example", "/", "", "192.168.1.20"); w.Code != http.StatusForbidden {
		t.Fatalf("another name by cable: %d", w.Code)
	}
	for _, p := range []string{"/shell/js/setup-page.js", "/shell/shell.css"} {
		if w := e.ask("GET", "127.0.0.1", p, "", ""); w.Code != 200 || w.Header().Get("Content-Type") == "text/html; charset=utf-8" {
			t.Fatalf("%s: %d %s", p, w.Code, w.Header().Get("Content-Type"))
		}
	}
	v := e.seen("")
	if v.Step != "setup" || len(v.Near) != 2 || v.Password != "" || v.JoinCode != "" {
		t.Fatalf("%+v", v)
	}

	// What can't be done is refused before the hotspot closes.
	for name, change := range map[string]func(*setupForm){
		"short key":        func(f *setupForm) { f.Key = "kort" },
		"no network":       func(f *setupForm) { f.Wifi = "" },
		"both":             func(f *setupForm) { f.Alone = true },
		"no password":      func(f *setupForm) { f.Password = "" },
		"spaced password":  func(f *setupForm) { f.Password = " " + f.Password },
		"no country":       func(f *setupForm) { f.Country = "" },
		"no such zone":     func(f *setupForm) { f.Zone = "../etc/passwd" },
		"another language": func(f *setupForm) { f.Language = "x\nPATH=/tmp" },
	} {
		f := atHome
		if change(&f); e.choose(f) != 400 {
			t.Errorf("%s was taken", name)
		}
	}
	if w := e.ask("POST", "127.0.0.1", "/setup", `{"wifi":"Hjemme"}`, ""); w.Code != http.StatusForbidden {
		t.Fatalf("a form in the clear: %d", w.Code)
	}

	wrong := atHome
	wrong.Key = "feil passord"
	if got := e.choose(wrong); got != 202 {
		t.Fatal(got)
	}
	e.u.look(t.Context())
	if v := e.seen(""); v.Step != "setup" || v.Problem != "password" || v.Tried != "Hjemme" || !e.net.on.Hotspot {
		t.Fatalf("after a wrong password: %+v", v)
	}
	if got := e.choose(atHome); got != 202 {
		t.Fatal(got)
	}
	if e.net.joined.Security != network.WPA2 || e.net.joined.Hidden || !slices.Equal(e.place, []string{"NO", "Europe/Oslo", "nb"}) || e.told != nil {
		t.Fatalf("%+v %v %v", e.net.joined, e.place, e.told)
	}
	e.u.look(t.Context())
	if v := e.seen("192.168.1.20"); v.Step != "claim" || e.net.on.Hotspot || !e.view().Direct {
		t.Fatalf("on the network: %+v", v)
	}
	if got := e.choose(atHome); got != http.StatusConflict {
		t.Fatalf("set up twice: %d", got)
	}

	// The first device that has the password manages it.
	claim := func(password string) *httptest.ResponseRecorder {
		body, _ := sealFor(t, e.u.key.public(), struct{}{}, password)
		return e.ask("POST", "127.0.0.1", "/setup/claim", body, "192.168.1.20")
	}
	for range setupGuesses {
		if w := claim("feil passord"); w.Code != http.StatusForbidden {
			t.Fatal(w.Code)
		}
	}
	if w := claim(atHome.Password); w.Code != http.StatusTooManyRequests {
		t.Fatalf("after many wrong ones: %d", w.Code)
	}
	// That holds no one else up, until many have tried.
	e.from = "192.168.1.31"
	body, open := sealFor(t, e.u.key.public(), struct{}{}, atHome.Password)
	w := e.ask("POST", "127.0.0.1", "/setup/claim", body, "192.168.1.20")
	if w.Code != 200 || bytes.Contains(w.Body.Bytes(), []byte("code")) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var answer struct {
		Link string
		Root []byte
	}
	if err := json.Unmarshal(open(w.Body.Bytes()), &answer); err != nil || len(answer.Root) == 0 {
		t.Fatalf("%v %+v", err, answer)
	}
	link, err := url.Parse(answer.Link)
	if err != nil || link.Scheme != "https" || !strings.HasSuffix(link.Hostname(), ".local") {
		t.Fatalf("the link: %s", answer.Link)
	}
	// Who recorded the claim gets nothing by sending it again: the link stands,
	// and each counts as a wrong password.
	for range setupGuesses {
		if w := e.ask("POST", "127.0.0.1", "/setup/claim", body, "192.168.1.30"); w.Code != http.StatusForbidden {
			t.Fatalf("a claim sent again: %d", w.Code)
		}
	}
	if w := claim("feil passord"); w.Code != http.StatusTooManyRequests {
		t.Fatalf("claims sent again gave more guesses: %d", w.Code)
	}
	for n := 2 * setupGuesses; n < setupAllGuesses; n++ {
		e.from = fmt.Sprintf("192.168.1.%d", 40+n/setupGuesses)
		if w := claim("feil passord"); w.Code != http.StatusForbidden {
			t.Fatalf("wrong password %d: %d", n+1, w.Code)
		}
	}
	e.from = "192.168.1.50"
	if w := claim(atHome.Password); w.Code != http.StatusTooManyRequests {
		t.Fatalf("after many wrong ones from everyone: %d", w.Code)
	}
	d := e.takeLink(link)
	if !d.Manage || !d.Approved || !d.All || !d.Edit {
		t.Fatalf("%+v", d)
	}
	if v := e.seen(""); v.Step != "done" {
		t.Fatal(v.Step)
	}
	if w := claim(atHome.Password); w.Code != http.StatusConflict {
		t.Fatalf("a second one: %d", w.Code)
	}

	// Once started again it is set up, and starting over asks again. The
	// computer may have another owner then: no one from before reaches it.
	e.again()
	if v := e.seen(""); v.Step != "done" || v.Wifi != "Hjemme" {
		t.Fatalf("%+v", v)
	}
	rm := e.s.remote
	rm.mu.Lock()
	rm.devices["o"] = &Device{ID: "o", Revision: 1, Label: "Nettbrett", All: true, Approved: true, Direct: true, Added: time.Now()}
	rm.assistants["a"] = &Assistant{ID: "a", Version: 1, Label: "Chat", ClientID: "c", Approved: true, Create: true, Added: time.Now()}
	rm.clients["c"] = &oauthClient{ID: "c", Redirects: []string{"https://chat.test/"}, Added: time.Now()}
	rm.mu.Unlock()
	e.u.over = filepath.Join(t.TempDir(), "start-over")
	if err := os.WriteFile(e.u.over, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	e.u.startOver(t.Context())
	if _, err := os.Stat(e.u.over); err == nil || e.net.joined.Name != "" || e.seen("").Step != "setup" {
		t.Fatal("it didn't start over")
	}
	kept, err := openRemote(e.s)
	if err != nil {
		t.Fatal(err)
	}
	for _, rm := range []*remote{rm, kept} {
		if len(rm.devices) != 0 || len(rm.assistants) != 0 || len(rm.clients) != 0 {
			t.Fatalf("left after starting over: %v %v %v", rm.devices, rm.assistants, rm.clients)
		}
	}
	if _, ok := e.s.installed("demo"); !ok {
		t.Fatal("an app is gone after starting over")
	}
}

// The hub's link is given only while the computer is there, and a device that
// came by the hub manages the computer only while the hub is a way in. Then
// the password gives another its way in on the computer's own network.
func TestManagingThroughTheHub(t *testing.T) {
	r := newRemote(t)
	rm := r.s.remote
	localDirect(t, rm)
	e := &setupEnv{directEnv: &directEnv{shellEnv: r.shellEnv}, net: &homeNet{on: network.Status{Radio: true}}}
	e.again()
	e.u.look(t.Context())
	if got := e.choose(atHome); got != 202 {
		t.Fatal(got)
	}
	e.u.look(t.Context())
	claim := func() (link *url.URL, root []byte) {
		t.Helper()
		body, open := sealFor(t, e.u.key.public(), struct{}{}, atHome.Password)
		w := e.ask("POST", "127.0.0.1", "/setup/claim", body, "192.168.1.20")
		if w.Code != 200 {
			t.Fatalf("a claim: %d %s", w.Code, w.Body)
		}
		var answer struct {
			Link string
			Root []byte
		}
		if err := json.Unmarshal(open(w.Body.Bytes()), &answer); err != nil {
			t.Fatal(err)
		}
		link, err := url.Parse(answer.Link)
		if err != nil {
			t.Fatal(err)
		}
		return link, answer.Root
	}
	step := func(want string) {
		t.Helper()
		if v := e.seen("192.168.1.20"); v.Step != want {
			t.Fatalf("it is at %s, not %s", v.Step, want)
		}
	}
	relay := func(on bool) {
		t.Helper()
		if _, err := rm.setRelay(t.Context(), on, ""); err != nil {
			t.Fatal(err)
		}
	}
	waitUntil(t, "not at the hub", rm.atHub)
	link, root := claim()
	if link.Host != deviceName || root != nil {
		t.Fatalf("at the hub: %s", link)
	}
	if _, _, err := rm.redeem(link.Query().Get("code"), "Telefon", deviceRoute{origin: "https://" + deviceName}); err != nil {
		t.Fatal(err)
	}
	step("done")
	relay(false)
	step("claim")
	relay(true)
	step("done")
	// Its own hotspot alone, with nothing but the switch to say it is at the hub.
	e.u.apply(t.Context(), setupForm{Alone: true})
	step("claim")
	if link, root = claim(); !strings.HasSuffix(link.Hostname(), ".local") || root == nil {
		t.Fatalf("on its own hotspot: %s", link)
	}
	e.net.on.Cable = true
	e.u.look(t.Context())
	step("done")
}

// takeLink uses a pairing link as the device's browser does.
func (e *setupEnv) takeLink(link *url.URL) *Device {
	e.t.Helper()
	id, secret, err := e.s.remote.redeem(link.Query().Get("code"), "Telefon", deviceRoute{origin: "https://" + link.Host, direct: true})
	if err != nil || secret == "" {
		e.t.Fatal(err)
	}
	e.s.remote.mu.Lock()
	defer e.s.remote.mu.Unlock()
	d := *e.s.remote.devices[id]
	return &d
}

// With a screen the hotspot has the password shown there.
func TestSetupOnAScreen(t *testing.T) {
	e := newSetupEnv(t)
	e.u.screen = func() bool { return true }
	mux := http.NewServeMux()
	e.u.setupRoutes(mux)
	e.u.look(t.Context())
	if network.CheckPassword(e.net.shared.Password) != nil || e.net.shared.Password != e.u.state().Password {
		t.Fatalf("%+v", e.net.shared)
	}
	if v := e.seen(""); v.Password != "" {
		t.Fatal("the password is on the open page")
	}
	req := httptest.NewRequestWithContext(t.Context(), "GET", "http://"+e.s.addr+"/shell/setup", nil)
	req.Header.Set("Authorization", "Bearer "+e.s.token)
	req.RemoteAddr = "127.0.0.1:1"
	w := httptest.NewRecorder()
	e.s.hosts(mux).ServeHTTP(w, req)
	var v setupView
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &v) != nil || v.Password != e.net.shared.Password || !strings.HasPrefix(v.JoinCode, "WIFI:") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if got := wifiCode(`a;b`, `c:"d\`); got != `WIFI:T:WPA;S:a\;b;P:c\:\"d\\;;` {
		t.Fatal(got)
	}
}

// A router that is gone for a while, and one that is gone for good.
func TestSetupLosesItsNetwork(t *testing.T) {
	e := newSetupEnv(t)
	e.u.look(t.Context())
	if got := e.choose(atHome); got != 202 {
		t.Fatal(got)
	}
	e.u.look(t.Context())
	ago := func(at *time.Time, d time.Duration) {
		e.u.mu.Lock()
		defer e.u.mu.Unlock()
		*at = time.Now().Add(-d)
	}
	e.net.on.Wifi, e.net.off = "", true
	if e.u.look(t.Context()); e.net.on.Hotspot {
		t.Fatal("the hotspot opened at once")
	}
	ago(&e.u.lost, time.Minute)
	if e.u.look(t.Context()); !e.net.on.Hotspot || e.net.shared.Password != atHome.Password || e.net.shared.Setup {
		t.Fatalf("%+v", e.net.shared)
	}
	if v := e.seen(""); v.Step != "wifi" {
		t.Fatalf("over its hotspot: %s", v.Step)
	}
	if v := e.seen("192.168.1.20"); v.Step != "claim" {
		t.Fatalf("not over its hotspot: %s", v.Step)
	}
	// It tries again only while no one is at the page.
	ago(&e.u.retried, 5*time.Minute)
	if e.u.look(t.Context()); slices.Contains(e.net.calls, "rejoin") {
		t.Fatal("it left someone at the page")
	}
	ago(&e.u.used, 2*time.Minute)
	if e.u.look(t.Context()); !slices.Contains(e.net.calls, "rejoin") || !e.net.on.Hotspot {
		t.Fatal("it didn't try, or didn't come back")
	}
	// The person moves it to another network, whose name it didn't see.
	e.net.off = false
	if got := e.choose(setupForm{Wifi: "Borte", Key: "et passord"}); got != 202 {
		t.Fatal(got)
	}
	if v := e.seen(""); v.Problem != "unseen" || !e.net.on.Hotspot || v.Wifi != "Hjemme" {
		t.Fatalf("%+v", v)
	}
	ago(&e.u.retried, 5*time.Minute)
	ago(&e.u.used, 2*time.Minute)
	if e.u.look(t.Context()); e.net.on.Hotspot || e.net.on.Wifi != "Hjemme" {
		t.Fatalf("%+v", e.net.on)
	}
}

// Its own hotspot alone, which it keeps open and never leaves.
func TestSetupAlone(t *testing.T) {
	e := newSetupEnv(t)
	e.u.look(t.Context())
	f := atHome
	f.Wifi, f.Key, f.Alone, f.Now = "", "", true, 4000000000
	if got := e.choose(f); got != 202 {
		t.Fatal(got)
	}
	// The hotspot it opened is the one a QR code joins, though it never opens it again.
	if e.u.look(t.Context()); e.u.open == nil || e.u.open.Password != f.Password || e.u.open.Setup {
		t.Fatalf("%+v", e.u.open)
	}
	e.net.on.Hotspot = false
	e.u.look(t.Context())
	if !e.net.on.Hotspot || e.net.shared.Setup || e.net.shared.Password != f.Password || len(e.net.calls) != 0 {
		t.Fatalf("%+v %v", e.net.shared, e.net.calls)
	}
	if v := e.seen(""); v.Step != "claim" || !v.Alone {
		t.Fatalf("%+v", v)
	}
	// It has no one but the person's devices to ask for the time, and takes it from no one else.
	for _, password := range []string{"feil passord", f.Password} {
		body, _ := sealFor(t, e.u.key.public(), map[string]int64{"now": 4000000001}, password)
		e.ask("POST", "127.0.0.1", "/setup/claim", body, "")
	}
	if !slices.Equal(e.told, []int64{4000000000, 4000000001}) {
		t.Fatal(e.told)
	}
	// Until then, and while it is off, its clock is behind theirs.
	wifi, err := e.s.remote.loadDirectRoot()
	if err != nil {
		t.Fatal(err)
	}
	c, err := wifi.cert(wifi.scope)
	if err != nil || time.Until(c.Leaf.NotAfter) < 360*24*time.Hour {
		t.Fatalf("%v, good until %v", err, c.Leaf.NotAfter)
	}
}

// The clock is never turned back, and not to a time that can't be meant.
func TestSetClock(t *testing.T) {
	t.Setenv("PATH", "")
	for now, asks := range map[int64]bool{0: false, time.Now().Add(-time.Hour).Unix(): false, time.Now().Add(time.Hour).Unix(): true, 1 << 60: false} {
		if err := setClock(t.Context(), now); (err != nil) != asks {
			t.Errorf("%d: %v", now, err)
		}
	}
}

// What a device that manages the computer is given, and what it never is.
func TestManagingDevice(t *testing.T) {
	for _, ok := range []string{
		"PUT /shell/name", "GET /boxes", "POST /boxes/b1/approve", "GET /shell/held/b1/changes", "GET /shell/remote", "POST /shell/remote/code",
		"DELETE /shell/apps/demo", "PUT /shell/setup", "POST /shell/remote/assistants/a1/approve",
	} {
		if method, p, _ := strings.Cut(ok, " "); !managed(method, p) {
			t.Errorf("%s isn't given", ok)
		}
	}
	for _, no := range []string{
		"POST /shell/turns", "GET /shell/turns", "PUT /shell/parts", "GET /shell/runtimes", "POST /shell/connectors", "GET /shell/connectors",
		"POST /shell/connectors/o/i/on", "POST /shell/apps/new", "GET /shell/apps/demo/source", "POST /shell/launch", "POST /rules", "GET /mcp",
		"PUT /shell/remote/direct", "PUT /shell/apps/demo/state", "PUT /shell/apps/demo/storage", "POST /shell/browser", "POST /shell/work",
	} {
		if method, p, _ := strings.Cut(no, " "); managed(method, p) {
			t.Errorf("%s is given", no)
		}
	}

	e := newSetupEnv(t)
	rm := e.s.remote
	rm.mu.Lock()
	manager := &Device{ID: "m", Revision: 1, Label: "Telefon", All: true, Edit: true, Manage: true, Approved: true, Direct: true, Added: time.Now()}
	other := &Device{ID: "o", Revision: 1, Label: "Nettbrett", All: true, Edit: true, Approved: true, Direct: true, Added: time.Now()}
	rm.devices["m"], rm.devices["o"] = manager, other
	rm.direct = true
	rm.mu.Unlock()
	ask := func(d *Device, method, p, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(t.Context(), method, "https://x.local"+p, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+rm.homeToken(d))
		w := httptest.NewRecorder()
		rm.seat(w, req, d, deviceRoute{origin: "https://x.local", direct: true})
		return w
	}
	if w := ask(manager, "PUT", "/shell/name", `{"name":"Stua"}`); w.Code != 200 || e.s.namer.Name() != "Stua" {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := ask(other, "PUT", "/shell/name", `{"name":"Boden"}`); w.Code != 404 || e.s.namer.Name() != "Stua" {
		t.Fatalf("a device that doesn't manage it: %d", w.Code)
	}
	if w := ask(manager, "POST", "/shell/turns", `{}`); w.Code != 404 {
		t.Fatalf("a turn: %d", w.Code)
	}
	// It can't be made another kind of device, nor make another one like it.
	if w := ask(manager, "PUT", "/shell/remote/devices/m", `{"all":false,"apps":[],"edit":false,"revision":1}`); w.Code == 204 {
		t.Fatal("it was narrowed, and no device would manage the computer")
	}
	if w := ask(manager, "PUT", "/shell/remote/devices/o", `{"all":true,"edit":true,"manage":true,"revision":1}`); w.Code != 204 || rm.devices["o"].Manage {
		t.Fatalf("%d, manages: %v", w.Code, rm.devices["o"].Manage)
	}

	// What is decided on it is recorded as decided there.
	log := filepath.Join(t.TempDir(), "log.jsonl")
	if err := e.s.srv.KeepLog(log); err != nil {
		t.Fatal(err)
	}
	n := e.s.g.Node("demo_send")
	call, err := e.s.g.Plan(n, nil)
	if err != nil {
		t.Fatal(err)
	}
	h, _ := e.s.srv.Held(e.s.srv.Start(n, call, "").ID)
	if w := ask(manager, "POST", "/boxes/"+h.Waiting+"/reject", `{}`); w.Code != 200 {
		t.Fatalf("a held call: %d %s", w.Code, w.Body)
	}
	if lines, err := os.ReadFile(log); err != nil || !strings.Contains(string(lines), `"decidedOn":"m"`) { //nolint:gosec // G304: a file this test made in its own temporary folder
		t.Fatalf("the record: %v %s", err, lines)
	}
}

// A device manages the computer while it is used, and for 30 days after: its
// cookie lasts as long. Any other is one for 30 days from when it paired.
func TestManagingWhileUsed(t *testing.T) {
	e := newSetupEnv(t)
	rm := e.s.remote
	via := deviceRoute{origin: "https://x.local", direct: true}
	const day = 24 * time.Hour
	add := func(id string, manage bool, seen time.Duration) {
		rm.devices[id] = &Device{ID: id, Revision: 1, All: true, Manage: manage, Approved: true, Direct: true,
			Keys: map[string]string{deviceHome: hashOf(id), "demo": hashOf(id)}, Added: time.Now().Add(-40 * day), Seen: time.Now().Add(-seen)}
	}
	rm.mu.Lock()
	rm.direct, rm.directTLS, rm.ports["demo"] = true, true, 4443
	add("used", true, day)
	add("left", true, 31*day)
	add("other", false, day)
	rm.mu.Unlock()
	open := func(id, app string) (status int, cookies []*http.Cookie) {
		path, serve := "/shell/seat", func(w http.ResponseWriter, r *http.Request) { rm.serveHome(w, r, via) }
		at := via
		if app != "" {
			at.origin += ":4443"
			path, serve = "/", func(w http.ResponseWriter, r *http.Request) { rm.serveApp(w, r, http.NotFoundHandler(), app, at) }
		}
		req := httptest.NewRequestWithContext(t.Context(), "GET", at.origin+path, nil)
		for _, key := range []string{deviceHome, app} { // a browser sends one address's cookies to all its ports
			req.AddCookie(&http.Cookie{Name: via.cookie(key), Value: id + "." + id, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		}
		w := httptest.NewRecorder()
		serve(w, req)
		res := w.Result()
		_ = res.Body.Close()
		return res.StatusCode, res.Cookies()
	}
	for _, id := range []string{"left", "other"} {
		if status, _ := open(id, ""); status != http.StatusUnauthorized {
			t.Fatalf("%s is still a device: %d", id, status)
		}
	}
	renewed := func(app string) bool {
		t.Helper()
		status, cookies := open("used", app)
		if status >= 400 || !e.u.managed() {
			t.Fatalf("a device that is used no longer manages the computer: %d", status)
		}
		if len(cookies) != 0 && (len(cookies) != 1 || cookies[0].Name != via.cookie(deviceHome) || cookies[0].Value != "used.used" ||
			cookies[0].MaxAge != int(deviceLife.Seconds())) {
			t.Fatalf("its cookie: %+v", cookies)
		}
		return len(cookies) == 1
	}
	if !renewed("") || renewed("") {
		t.Fatal("its cookie isn't renewed once")
	}
	for _, app := range []string{"", "demo"} { // the home, or an app alone
		rm.mu.Lock()
		rm.devices["used"].renewed[""] = time.Now().Add(-day)
		rm.mu.Unlock()
		if !renewed(app) {
			t.Fatalf("its cookie isn't renewed the next day, by %q", app)
		}
	}
}

func TestZones(t *testing.T) {
	file := filepath.Join(t.TempDir(), "zone.tab")
	if err := os.WriteFile(file, []byte("# comment\nNO\t+5955+01045\tEurope/Oslo\nAQ\t-7750+16636\tAntarctica/McMurdo\tNew Zealand time\nNO\t+1+1\tAtlantic/X\nbad line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	countries, of := zones(file)
	if !slices.Equal(countries, []string{"AQ", "NO"}) || of["Europe/Oslo"] != "NO" || len(of) != 3 {
		t.Fatalf("%v %v", countries, of)
	}
	if countries, of := zones(file + "x"); countries != nil || len(of) != 0 {
		t.Fatal("a list that isn't there")
	}
}

func TestHotspotPassword(t *testing.T) {
	a, b := newHotspotPassword(), newHotspotPassword()
	if a == b || len(a) != 14 || a[4] != '-' || a[9] != '-' || network.CheckPassword(a) != nil {
		t.Fatal(a, b)
	}
}
