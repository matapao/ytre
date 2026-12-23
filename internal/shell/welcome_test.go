package shell

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/matapao/ytre/internal/pagehost"
	"github.com/matapao/ytre/internal/web"
)

const steer = "/apps/demo/index.html"

// welcoming is a computer with direct access on, and demo let devices in or not.
func welcoming(t *testing.T, on bool) (d *directEnv, at string) {
	t.Helper()
	d = newDirect(t)
	if res, b := d.do("PUT", "/shell/remote/direct", `{"on":true}`, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("direct on: %d %s", res.StatusCode, b)
	}
	d.s.remote.mu.Lock()
	der := d.s.remote.wifi.DER()
	d.s.remote.mu.Unlock()
	root, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(root)
	d.device.Transport = &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS13}}
	if on {
		d.welcome(t, true)
	}
	at, _ = d.reach(t)
	return d, at
}

func (e *shellEnv) welcome(t *testing.T, on bool) {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"on": on, "installation": metaOf(e.data, "demo").Installation})
	if res, b := e.do("PUT", "/shell/remote/welcome/demo", string(body), nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("switching: %d %s", res.StatusCode, b)
	}
}

// invite is the invitation demo's page on the computer offers now.
func (e *shellEnv) invite(t *testing.T) string {
	t.Helper()
	res, b := e.do("GET", web.Reach, "", map[string]string{"Host": strings.TrimPrefix(e.s.appOrigin("demo"), "http://"), "Authorization": ""})
	var got struct{ Welcome string }
	if res.StatusCode != http.StatusOK || json.Unmarshal([]byte(b), &got) != nil {
		t.Fatalf("where demo is: %d %s", res.StatusCode, b)
	}
	return got.Welcome
}

// stranger is another device: neither cookies nor connections of the one before.
func (d *directEnv) stranger() {
	d.device.CloseIdleConnections()
	d.device.Jar, _ = cookiejar.New(nil)
}

// scan opens the link with invite, and says whether the device is let in.
func (d *directEnv) scan(t *testing.T, at, invite string, header map[string]string) bool {
	t.Helper()
	res, err := d.get("GET", at, steer+"?"+welcomeParam+"="+url.QueryEscape(invite), "", header)
	if err != nil {
		t.Fatal(err)
	}
	to := res.Header.Get("Location")
	if !strings.HasPrefix(to, web.Launch) {
		return false
	}
	if res.StatusCode != http.StatusSeeOther || strings.Contains(to, invite) || strings.Contains(to, "#") {
		t.Fatalf("let in: %d to %q", res.StatusCode, to)
	}
	return true
}

func (d *directEnv) status(t *testing.T, at, path string) int {
	t.Helper()
	res, err := d.get("GET", at, path, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode
}

func TestWelcome(t *testing.T) {
	d, at := welcoming(t, true)
	if !d.scan(t, at, d.invite(t), map[string]string{"Sec-Fetch-Mode": "navigate"}) {
		t.Fatal("not let in")
	}
	res, err := d.get("GET", at, withPage(web.Launch, steer), "", nil)
	if err != nil || res.Header.Get("Location") != steer {
		t.Fatalf("the page asked for: %v %v", res, err)
	}
	if got := d.status(t, at, steer); got != http.StatusOK {
		t.Fatalf("the page: %d", got)
	}
	devices := d.view().Devices
	if len(devices) != 1 || !devices[0].Welcomed || !devices[0].Approved || devices[0].All || devices[0].Edit || len(devices[0].Apps) != 1 ||
		devices[0].Apps[0] != "demo" || devices[0].Label == "" {
		t.Fatalf("the device: %+v", devices)
	}
	// It has no home here: nothing else is its to open or be given.
	home := "https://127.0.0.1:" + strconv.Itoa(d.port(deviceHome))
	if got := d.status(t, home, "/"); got != http.StatusUnauthorized {
		t.Fatalf("its home: %d", got)
	}
	change, _ := json.Marshal(map[string]any{"all": true, "revision": devices[0].Revision})
	if res, _ := d.do("PUT", "/shell/remote/devices/"+devices[0].ID, string(change), nil); res.StatusCode != http.StatusConflict {
		t.Fatalf("given every app: %d", res.StatusCode)
	}
	// Off: no more, the ones let in stay; on again: the old invitation is void.
	old := d.invite(t)
	d.welcome(t, false)
	if d.invite(t) != "" || d.status(t, at, steer) != http.StatusOK {
		t.Fatal("switched off")
	}
	d.stranger()
	if d.scan(t, at, old, nil) {
		t.Fatal("let in while off")
	}
	d.welcome(t, true)
	if d.scan(t, at, old, nil) {
		t.Fatal("let in with an invitation from before")
	}
	// A day is all it has.
	rm := d.s.remote
	rm.mu.Lock()
	defer rm.mu.Unlock()
	for _, one := range rm.devices {
		one.Added = time.Now().Add(-welcomeLife - time.Minute)
		if !gone(one) {
			t.Fatal("it stays past its day")
		}
	}
}

func TestWelcomeRefused(t *testing.T) {
	d, at := welcoming(t, false)
	if d.invite(t) != "" || d.scan(t, at, "", nil) || d.scan(t, at, invitation("", time.Now(), 0), nil) {
		t.Fatal("an app lets devices in by itself")
	}
	d.welcome(t, true)
	good := d.invite(t)
	for name, header := range map[string]map[string]string{
		"fetched": {"Sec-Fetch-Mode": "no-cors"}, "with a token": {"Authorization": "Bearer x"},
	} {
		if d.scan(t, at, good, header) {
			t.Errorf("let in %s", name)
		}
	}
	if d.scan(t, at, good[1:]+"A", nil) || len(d.view().Devices) != 0 {
		t.Fatal("let in with another invitation")
	}
	// Only the person switches it, and for the app they saw.
	host := strings.TrimPrefix(d.s.appOrigin("demo"), "http://")
	if res, _ := d.do("PUT", "/shell/remote/welcome/demo", `{"on":false}`, map[string]string{"Host": host, "Authorization": ""}); res.StatusCode < 400 {
		t.Fatalf("an app switched it: %d", res.StatusCode)
	}
	for path, want := range map[string]int{"demo": http.StatusConflict, "none": http.StatusNotFound} {
		if res, _ := d.do("PUT", "/shell/remote/welcome/"+path, `{"on":true,"installation":"x"}`, nil); res.StatusCode != want {
			t.Errorf("%s: %d", path, res.StatusCode)
		}
	}
	// A replaced app starts without it.
	if err := d.s.remote.forgetApp("demo"); err != nil {
		t.Fatal(err)
	}
	if d.invite(t) != "" {
		t.Fatal("a replaced app lets devices in")
	}
}

// A device paired and given the app gets its pass from home as ever.
func TestWelcomePaired(t *testing.T) {
	d := newDirect(t)
	d.pairDirect(`{"apps":["demo"]}`)
	d.welcome(t, true)
	at, _ := d.reach(t)
	if d.scan(t, at, d.invite(t), nil) || len(d.view().Devices) != 1 {
		t.Fatal("a paired device was let in as another")
	}
}

func TestWelcomeKeptAndFull(t *testing.T) {
	d, at := welcoming(t, true)
	invite := d.invite(t)
	first := ""
	for n := range welcomeMost + 1 {
		d.stranger()
		if !d.scan(t, at, invite, nil) {
			t.Fatalf("device %d not let in", n+1)
		}
		if n == 0 {
			first = d.view().Devices[0].ID
		}
	}
	devices := d.view().Devices
	if len(devices) != welcomeMost {
		t.Fatalf("%d devices", len(devices))
	}
	for _, one := range devices {
		if one.ID == first {
			t.Fatal("the oldest kept its place")
		}
	}
	again, err := openRemote(d.s)
	if err != nil || again.welcome["demo"] == "" || len(again.devices) != welcomeMost {
		t.Fatalf("kept: %v", err)
	}
}

func TestInvitation(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	one := invitation("key", now, 0)
	if !invited("key", one, now) || !invited("key", one, now.Add(welcomeTurn)) || invited("key", one, now.Add(2*welcomeTurn)) ||
		invited("other", one, now) || invited("", invitation("", now, 0), now) || invited("key", "", now) {
		t.Fatal("an invitation's time or key")
	}
}

// Through the hub, an app's own code lets a device in by the key its browser
// made, encrypted all the way, with nothing installed.
func TestWelcomeThroughHub(t *testing.T) {
	r := newWrappedRemote(t)
	installAnother(t, r.shellEnv, `{"id":"other","name":"Other"}`)
	rm := r.s.remote
	views := func() []*Device {
		t.Helper()
		v, _ := r.s.remoteView()
		devices, _ := v["devices"].([]*Device)
		return devices
	}
	reach := func(app string) url.Values {
		t.Helper()
		_, b := r.do("GET", web.Reach, "", map[string]string{"Host": strings.TrimPrefix(r.s.appOrigin(app), "http://"), "Authorization": ""})
		var got struct{ App, Home, Welcome string }
		f, err := url.ParseQuery("")
		if json.Unmarshal([]byte(b), &got) == nil {
			f, err = url.ParseQuery(got.Welcome)
		}
		if err != nil || got.Home != "https://"+r.homeHost || !strings.HasPrefix(got.App, "https://a") {
			t.Fatalf("where %s is: %s", app, b)
		}
		return f
	}
	allow := func(app string, on bool) {
		t.Helper()
		if status, err := rm.setWelcome(app, metaOf(r.data, app).Installation, on); err != nil {
			t.Fatal(status, err)
		}
	}
	ask := func(proof, method, path, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		q := httptest.NewRequestWithContext(t.Context(), method, "https://"+r.homeHost+path, strings.NewReader(body))
		q.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rm.serveHome(w, q, deviceRoute{origin: "https://" + r.homeHost, proof: proof})
		return w
	}
	scan := func(proof, code string) bool {
		t.Helper()
		w := ask(proof, "POST", web.Pair, url.Values{"code": {code}, "name": {""}}.Encode())
		if w.Code != http.StatusSeeOther && w.Code != http.StatusForbidden || w.Header().Get("Set-Cookie") != "" {
			t.Fatalf("scanning: %d %v", w.Code, w.Header())
		}
		return w.Code == http.StatusSeeOther
	}
	opens := func(proof, app string) bool { // one it doesn't reach leads to its home
		return strings.HasPrefix(ask(proof, "GET", web.Open+app, "").Header().Get("Location"), "https://a")
	}

	if f := reach("demo"); len(f) != 0 {
		t.Fatalf("an app lets devices in by itself: %v", f)
	}
	allow("demo", true)
	f := reach("demo")
	code := f.Get("c")
	if len(f) != 4 || len(code) != startLen || f.Get("n") != rm.conn || f.Get("k") != rm.wrapped.pin || f.Get("h") != pagehost.WorkerHash() {
		t.Fatalf("the invitation: %v", f)
	}
	if f := reach("other"); len(f) != 0 {
		t.Fatal("on for demo alone")
	}
	rm.mu.Lock()
	key := rm.welcome["demo"]
	rm.mu.Unlock()
	if scan("key:a", hubInvitation(key, time.Now(), 2)) || scan("key:a", hubInvitation("", time.Now(), 0)) || scan("key:a", invitation(key, time.Now(), 0)) || scan("", code) {
		t.Fatal("let in with another invitation, or no key")
	}

	// Several devices by one code, each to that app alone.
	if !scan("key:a", code) || !scan("key:b", code) || !scan("key:a", hubInvitation(key, time.Now(), 1)) {
		t.Fatal("not let in")
	}
	devices := views()
	if len(devices) != 2 || !devices[0].Welcomed || devices[0].Direct || devices[0].Label == devices[1].Label || !slices.Equal(devices[0].Apps, []string{"demo"}) {
		t.Fatalf("the devices: %+v", devices)
	}
	if !opens("key:a", "demo") || opens("key:a", "other") || opens("key:c", "demo") {
		t.Fatal("what it opens")
	}
	// Another app's code gives that one too, and off lets nobody more in.
	allow("other", true)
	f = reach("other")
	if !scan("key:a", f.Get("c")) || !opens("key:a", "other") || !opens("key:a", "demo") || opens("key:b", "other") || len(views()) != 2 {
		t.Fatal("the other app")
	}
	allow("demo", false)
	if scan("key:c", code) || !opens("key:b", "demo") {
		t.Fatal("switched off")
	}
	allow("demo", true)
	if scan("key:c", code) {
		t.Fatal("let in with an invitation from before")
	}

	// A paired device keeps what the person gave it, and gets no more.
	f = reach("demo")
	rm.mu.Lock()
	rm.devices["paired"] = &Device{ID: "paired", Revision: 1, Label: "Paired", Apps: []string{"demo"}, Keys: map[string]string{deviceHome: "key:p"}, Added: time.Now(), Approved: true}
	rm.mu.Unlock()
	if !scan("key:p", f.Get("c")) {
		t.Fatal("a paired device that has the app")
	}
	f = reach("other")
	if scan("key:p", f.Get("c")) || opens("key:p", "other") {
		t.Fatal("a paired device was given an app by scanning")
	}
	for _, d := range views() {
		if d.ID == "paired" && (d.Welcomed || len(d.Apps) != 1) {
			t.Fatalf("a paired device was changed: %+v", d)
		}
	}
	// A day after the last code it scanned.
	rm.mu.Lock()
	for _, d := range rm.devices {
		if d.Welcomed {
			d.Added = d.Added.Add(-welcomeLife - time.Minute)
		}
	}
	rm.mu.Unlock()
	if opens("key:a", "demo") || !opens("key:p", "demo") {
		t.Fatal("it stays past its day")
	}
}
