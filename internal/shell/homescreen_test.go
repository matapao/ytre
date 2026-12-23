package shell

import (
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/matapao/ytre/internal/web"
)

// A phone's home on its home screen, through the page host: its own key, for
// the same device, with a code that is good until it has opened the home.
func TestHomeScreenKeys(t *testing.T) {
	e := newShell(t)
	rm := e.s.remote
	rm.conf.Wrap, rm.conn, rm.off = "p.example.test", "connection.example.test", false
	rm.wrapped.pin, rm.next = "pin", e.h
	rm.names[deviceHome] = "habcdefghijklmnopqrstuvwxyz.p.example.test"
	rm.names["demo"] = "aabcdefghijklmnopqrstuvwxyz.p.example.test"
	at := func(app, key string) deviceRoute {
		return deviceRoute{origin: "https://" + rm.names[app], proof: "key:" + key}
	}
	browser := at(deviceHome, "browser")
	id, _, err := rm.redeem(rm.newCode(scope{Apps: []string{"demo"}}).wrapped, "Phone", browser)
	checkHubOperation(t, err)

	// What the page there asks for its manifest, and the code in it.
	ask := func(via deviceRoute) (int, string) {
		t.Helper()
		w := httptest.NewRecorder()
		rm.serveHome(w, httptest.NewRequestWithContext(t.Context(), "GET", "/shell/manifest.json?start", nil), via)
		var got struct {
			ID    string `json:"id"`
			Start string `json:"start_url"`
		}
		if w.Code != 200 {
			return w.Code, ""
		}
		checkHubOperation(t, json.Unmarshal(w.Body.Bytes(), &got))
		u, err := url.Parse(got.Start)
		checkHubOperation(t, err)
		f, err := url.ParseQuery(u.Fragment)
		checkHubOperation(t, err)
		if got.ID != "/" || u.Path != "/" || u.RawQuery != "" || len(f) != 4 || f.Get("n") != rm.conn || f.Get("k") != "pin" || f.Get("h") == "" {
			t.Fatalf("start address %q", got.Start)
		}
		return w.Code, f.Get("c")
	}
	home := func(via deviceRoute) int {
		w := httptest.NewRecorder()
		rm.serveHome(w, httptest.NewRequestWithContext(t.Context(), "GET", "/", nil), via)
		return w.Code
	}
	start := func(code string, via deviceRoute) bool {
		got, _, err := rm.redeem(code, "", via)
		if err == nil && got != id {
			t.Fatal("another device")
		}
		return err == nil
	}
	if status, _ := ask(browser); status != http.StatusForbidden {
		t.Fatal("a code before the person approved the device", status)
	}
	rm.mu.Lock()
	early := rm.startCode(rm.devices[id])
	rm.mu.Unlock()
	if start(early, at(deviceHome, "early")) {
		t.Fatal("started before the person approved the device")
	}
	rm.mu.Lock()
	rm.devices[id].Approved = true
	rm.mu.Unlock()
	if status, _ := ask(at(deviceHome, "stranger")); status != http.StatusUnauthorized {
		t.Fatal("a code to a stranger", status)
	}
	_, code := ask(browser)
	if _, again := ask(browser); len(code) != startLen || again != code {
		t.Fatal("the code isn't the same until it is used")
	}

	// An answer that got lost: the page starts again, with another key.
	lost, app := at(deviceHome, "lost"), at(deviceHome, "app")
	if !start(code, lost) || !start(code, app) || home(app) != 200 || home(lost) != 401 {
		t.Fatal("not started")
	}
	if start(code, at(deviceHome, "thief")) {
		t.Fatal("the code was good after use")
	}
	if home(browser) != 200 || len(rm.devices) != 1 {
		t.Fatal("the browser lost its place")
	}
	v, _ := e.s.remoteView()
	if devices, ok := v["devices"].([]*Device); !ok || !devices[0].OnScreen {
		t.Fatal("the person isn't told")
	}

	// Each opens the same app, and neither ends the other's.
	enter := func(via, child deviceRoute) {
		t.Helper()
		w := httptest.NewRecorder()
		rm.open(w, httptest.NewRequestWithContext(t.Context(), "GET", "/", nil), rm.wrappedDevice(deviceHome, via), "demo", via)
		u, err := url.Parse(w.Header().Get("Location"))
		checkHubOperation(t, err)
		f, err := url.ParseQuery(u.Fragment)
		checkHubOperation(t, err)
		w = httptest.NewRecorder()
		rm.enter(w, httptest.NewRequestWithContext(t.Context(), "GET", web.Enter+"?pass="+f.Get("p"), nil), "demo", child)
		if w.Code != 303 {
			t.Fatal("not opened", w.Code)
		}
	}
	enter(browser, at("demo", "one"))
	enter(app, at("demo", "two"))
	if rm.wrappedDevice("demo", at("demo", "one")) == nil || rm.wrappedDevice("demo", at("demo", "two")) == nil {
		t.Fatal("one ended the other's app")
	}

	// It is there after a restart. One added later takes its place as it opens, not before.
	var kept remoteState
	b, err := os.ReadFile(filepath.Join(rm.dir, "state.json"))
	checkHubOperation(t, err)
	checkHubOperation(t, json.Unmarshal(b, &kept))
	if len(kept.Devices) != 1 || kept.Devices[0].Keys[homeScreen+deviceHome] != app.proof || strings.Contains(string(b), code) {
		t.Fatal("not kept as it is")
	}
	_, code = ask(browser)
	next := at(deviceHome, "next")
	if !start(code, next) || home(app) != 200 || home(next) != 200 || home(app) != 401 {
		t.Fatal("the one added later didn't take its place")
	}

	// It ends with the device.
	_, code = ask(next)
	rm.mu.Lock()
	rm.devices[id].Added = time.Now().Add(-2 * deviceLife)
	rm.mu.Unlock()
	if home(next) != 401 || start(code, at(deviceHome, "late")) {
		t.Fatal("it outlived the device")
	}
}

// The same on this computer's network, where a cookie holds the key.
func TestHomeScreenDirect(t *testing.T) {
	d := newDirect(t)
	home, _ := d.pairDirect(`{"apps":["demo"]}`)
	browser := *d.device
	app := browser
	app.Jar, _ = cookiejar.New(nil) // a storage of its own
	start := func() string {
		t.Helper()
		d.device = &browser
		status, b, _ := d.read(home, "/shell/manifest.json?start", "")
		var got struct {
			Start string `json:"start_url"`
		}
		if status != 200 || json.Unmarshal([]byte(b), &got) != nil || !strings.HasPrefix(got.Start, "/?start=") {
			t.Fatalf("the manifest: %d %s", status, b)
		}
		return got.Start
	}
	if _, b, _ := d.read(home, "/shell/manifest.json", ""); !strings.Contains(b, `"start_url": "/"`) {
		t.Fatal("the page's own manifest has a start address of its own")
	}
	d.device = &app
	if status, b, _ := d.read(home, "/", ""); status != 401 || !strings.Contains(b, `name="code"`) {
		t.Fatalf("no way in: %d %s", status, b)
	}
	at := start()
	d.device = &app
	status, _, h := d.read(home, at, "")
	pair := h.Get("Location")
	if status != 303 || !strings.HasPrefix(pair, web.Pair+"?code=") {
		t.Fatalf("not sent to pair: %d %s", status, pair)
	}
	if status, b, _ := d.read(home, pair, ""); status != 200 || !strings.Contains(b, "if (trusted && true) form.submit()") {
		t.Fatalf("it asks: %d %s", status, b)
	}
	form := map[string]string{"Content-Type": "application/x-www-form-urlencoded"}
	res, err := d.get("POST", home, web.Pair, strings.TrimPrefix(pair, web.Pair+"?"), form)
	checkHubOperation(t, err)
	if res.StatusCode != 303 || len(res.Cookies()) != 1 {
		t.Fatalf("not started: %d", res.StatusCode)
	}
	// Each opens the app at its own address, and neither ends the other's.
	open := func() string {
		t.Helper()
		_, _, h := d.read(home, web.Open+"demo", "")
		u, err := url.Parse(h.Get("Location"))
		checkHubOperation(t, err)
		origin := u.Scheme + "://" + u.Host
		if status, _, _ := d.read(origin, u.RequestURI(), ""); status != 303 {
			t.Fatal("not opened", status)
		}
		return origin
	}
	for _, at := range []string{at, "/"} { // the start address stays as it is
		if status, _, _ := d.read(home, at, ""); status != 200 {
			t.Fatalf("not at its home by %s: %d", at, status)
		}
	}
	origin := open()
	d.device = &browser
	open()
	for _, device := range []*http.Client{&browser, &app} {
		d.device = device
		if status, _, _ := d.read(origin, web.Launch, ""); status != 302 {
			t.Fatal("one ended the other's app", status)
		}
	}
	if start() == at {
		t.Fatal("the code is good again")
	}
	if v := d.view(); len(v.Devices) != 1 || !v.Devices[0].OnScreen {
		t.Fatalf("the person sees %+v", v.Devices)
	}
}
