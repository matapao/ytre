package shell

import (
	"context"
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

// welcoming is a computer that lets devices in to demo as they scan, direct
// access and the hub both off, and where they find it.
func welcoming(t *testing.T) (d *directEnv, at string) {
	t.Helper()
	d = newDirect(t)
	d.welcome(t, true)
	at, _ = d.reach(t)
	if at != "http://127.0.0.1:"+strconv.Itoa(d.port(scanKey("demo"))) {
		t.Fatalf("a way in over HTTP: %q", at)
	}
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
	if ways, _ := e.ways(t, "demo"); len(ways) != 0 {
		return ways[0].Welcome
	}
	return ""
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
	d, at := welcoming(t)
	if !d.scan(t, at, d.invite(t), map[string]string{"Sec-Fetch-Mode": "navigate"}) {
		t.Fatal("not let in")
	}
	res, err := d.get("GET", at, withPage(web.Launch, steer), "", nil)
	if err != nil || res.Header.Get("Location") != steer {
		t.Fatalf("the page asked for: %v %v", res, err)
	}
	for _, path := range []string{steer, "/.webapps/app.js", web.AESModule} {
		if got := d.status(t, at, path); got != http.StatusOK {
			t.Errorf("%s: %d", path, got)
		}
	}
	// A page of its own may be shown in it, as what it steers with. No other site's.
	if res, err := d.get("GET", at, steer, "", nil); err != nil || !strings.Contains(res.Header.Get("Content-Security-Policy"), "frame-ancestors 'self'") {
		t.Errorf("who may show it: %v %v", res, err)
	}
	// What seals its names is the code's and this computer's, never in the view or a request.
	ways, _ := d.ways(t, "demo")
	_, view := d.do("GET", "/shell/remote", "", nil)
	rm := d.s.remote
	rm.mu.Lock()
	for _, one := range rm.devices {
		if len(one.Seal) != 43 || one.Seal != ways[0].Seal || strings.Contains(view, one.Seal) || strings.Contains(ways[0].App+ways[0].Welcome, one.Seal) {
			t.Error("the key of its names")
		}
	}
	rm.mu.Unlock()
	// No address it is led to has a token.
	for _, path := range []string{"/", web.Launch} {
		if res, err := d.get("GET", at, path, "", nil); err != nil || res.Header.Get("Location") != "/apps/demo/" {
			t.Errorf("%s: %v %v", path, res, err)
		}
	}
	devices := d.view().Devices
	if len(devices) != 1 || !devices[0].Welcomed || !devices[0].Scanned || !devices[0].Approved || devices[0].All || devices[0].Edit || len(devices[0].Apps) != 1 ||
		devices[0].Apps[0] != "demo" || devices[0].Label == "" {
		t.Fatalf("the device: %+v", devices)
	}
	change, _ := json.Marshal(map[string]any{"all": true, "revision": devices[0].Revision})
	if res, _ := d.do("PUT", "/shell/remote/devices/"+devices[0].ID, string(change), nil); res.StatusCode != http.StatusConflict {
		t.Fatalf("given every app: %d", res.StatusCode)
	}
	// Off: nobody has a way in, nor those let in. On again: the old invitation is void.
	old := d.invite(t)
	d.welcome(t, false)
	if _, err := d.get("GET", at, steer, "", nil); err == nil || d.invite(t) != "" || len(d.view().Devices) != 0 || d.listeners() != 0 {
		t.Fatal("switched off")
	}
	d.welcome(t, true)
	if again, _ := d.reach(t); again != at || d.scan(t, at, old, nil) || d.status(t, at, steer) == http.StatusOK {
		t.Fatal("let in with an invitation from before")
	}
	// A day is all it has.
	if !d.scan(t, at, d.invite(t), nil) {
		t.Fatal("not let in again")
	}
	rm.mu.Lock()
	defer rm.mu.Unlock()
	for _, one := range rm.devices {
		one.Added = time.Now().Add(-welcomeLife - time.Minute)
		if !gone(one) {
			t.Fatal("it stays past its day")
		}
	}
}

// What a device that scanned reaches over HTTP is the app's files and names:
// nothing saved, no operation and no other app, also with a token that would do
// elsewhere, and at no other name than the computer's addresses.
func TestScannedReaches(t *testing.T) {
	d, at := welcoming(t)
	installAnother(t, d.shellEnv, `{"id":"other","name":"Other"}`)
	if !d.scan(t, at, d.invite(t), nil) {
		t.Fatal("not let in")
	}
	token := d.s.remote.deviceToken(d.view().Devices[0].ID, "demo", true)
	for _, path := range []string{"/shell/apps/demo/state", "/shell/work", "/shell/turns", "/shell/remote", "/boxes", web.Operations, web.Reach, web.Pair, "/apps/other/", "/apps/demo/../other/index.html"} {
		if code, got, _ := d.read(at, path, token); code != http.StatusForbidden {
			t.Errorf("%s: %d %s", path, code, got)
		}
	}
	for _, method := range []string{"POST", "PUT", "DELETE"} {
		if res, err := d.get(method, at, steer, "", nil); err != nil || res.StatusCode != http.StatusForbidden {
			t.Errorf("%s: %v %v", method, res, err)
		}
	}
	q, _ := http.NewRequestWithContext(t.Context(), "GET", at+steer, nil)
	q.Host = "app.example:" + strconv.Itoa(d.port(scanKey("demo")))
	res, err := d.device.Do(q)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Errorf("by another name: %d", res.StatusCode)
	}
	// Who didn't scan gets nothing, and the key is for this way alone.
	rm := d.s.remote
	u, _ := url.Parse(at)
	secret := ""
	for _, c := range d.device.Jar.Cookies(u) {
		secret = c.Value
	}
	direct := deviceRoute{origin: "https://" + u.Host, direct: true}
	r := httptest.NewRequestWithContext(t.Context(), "GET", direct.origin+steer, nil)
	r.AddCookie(&http.Cookie{Name: direct.cookie("demo"), Value: secret, Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	if secret == "" || rm.deviceOf(r, "demo", direct) != nil {
		t.Error("its key is taken over HTTPS")
	}
	d.stranger()
	if got := d.status(t, at, steer); got != http.StatusUnauthorized {
		t.Errorf("a stranger: %d", got)
	}
}

// The way in is the app's own: direct access going on and off leaves it, it is
// there again after a restart at the same address, and goes with the app.
func TestScannedStays(t *testing.T) {
	d, at := welcoming(t)
	if !d.scan(t, at, d.invite(t), nil) {
		t.Fatal("not let in")
	}
	for _, on := range []string{"true", "false"} {
		if res, b := d.do("PUT", "/shell/remote/direct", `{"on":`+on+`}`, nil); res.StatusCode != http.StatusNoContent {
			t.Fatalf("direct %s: %d %s", on, res.StatusCode, b)
		}
		if now, _ := d.reach(t); now != at || d.status(t, at, steer) != http.StatusOK {
			t.Fatalf("direct %s: at %s", on, now)
		}
	}
	d.stop()
	<-d.s.remote.done
	again, err := openRemote(d.s)
	if err != nil {
		t.Fatal(err)
	}
	again.directIP, again.directFirst = d.s.remote.directIP, d.s.remote.directFirst
	d.s.remote = again
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(func() { cancel(); <-again.done })
	if err := again.start(ctx, d.h); err != nil {
		t.Fatal(err)
	}
	d.device.CloseIdleConnections()
	if got := d.status(t, at, steer); got != http.StatusOK {
		t.Fatalf("after a restart: %d", got)
	}
	if err := again.forgetApp("demo"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.get("GET", at, steer, "", nil); err == nil || len(d.view().Devices) != 0 || d.port(scanKey("demo")) != 0 {
		t.Fatal("a removed app is still there")
	}
}

func TestWelcomeRefused(t *testing.T) {
	d := newDirect(t)
	if ways, ask := d.ways(t, "demo"); len(ways) != 0 || !ask || d.listeners() != 0 {
		t.Fatalf("an app lets devices in by itself: %v %v", ways, ask)
	}
	d.welcome(t, true)
	at, _ := d.reach(t)
	if _, ask := d.ways(t, "demo"); ask || d.scan(t, at, "", nil) || d.scan(t, at, invitation("", time.Now(), 0), nil) {
		t.Fatal("asked again, or let in with no invitation")
	}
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

// A device let in as it scanned works in the app, but has no part in its tasks
// or in what waits for an answer. A paired one has, as the app's page here.
func TestWelcomeNoTasks(t *testing.T) {
	e := newShell(t)
	out := fakeDriver(t, e)
	events := e.startWork(`{"description":"test","keep":true}`)
	id, _ := next(t, events, "turn").data["turn"].(string)
	if id == "" {
		t.Fatal("no task runs")
	}
	grantDemoDevice(e.s.remote)
	phone := e.s.remote.devices["phone"]
	ask := func(method, path, body string, want int) string {
		t.Helper()
		return strings.TrimSpace(e.writeOnDevice(method, path, body, false, want))
	}
	running := func() int {
		e.s.turns.mu.Lock()
		defer e.s.turns.mu.Unlock()
		return len(e.s.turns.order)
	}
	stop := `{"turn":"` + id + `"}`

	phone.Welcomed = true
	for path, want := range map[string]string{
		"/shell/work": `{"available":false}`, "/shell/turns": `{"turns":[]}`, "/shell/turns?app=demo": `{"turns":[]}`, "/boxes": `[]`, "/boxes?all=1": `[]`,
	} {
		if got := ask("GET", path, "", http.StatusOK); got != want {
			t.Errorf("%s: %s", path, got)
		}
	}
	for _, path := range []string{"/shell/turns?turn=" + id, "/boxes/any", "/shell/held/any"} {
		if got := ask("GET", path, "", http.StatusNotFound); strings.Contains(got, id) {
			t.Errorf("%s: %s", path, got)
		}
	}
	for path, body := range map[string]string{
		"/shell/work": `{"description":"test"}`, "/shell/turns": `{"app":"demo","prompt":"test"}`, "/shell/turns/stop": stop, "/shell//turns/stop": stop,
		"/shell/turns/answer": `{"id":"` + id + `-c1"}`, "/boxes/any/approve": `{}`, "/boxes/any/reject": `{}`, "/shell/held/any/settle": `{"arrived":true}`, "/shell/connections/demo/any/call": `{"name":"any"}`,
	} {
		ask("POST", path, body, http.StatusForbidden)
	}
	if n := running(); n != 1 || e.s.turns.byID[id].ended() {
		t.Fatalf("%d tasks, or the one that ran was stopped", n)
	}
	ask("PUT", "/shell/apps/demo/state", `{"value":1}`, http.StatusNoContent)

	phone.Welcomed = false
	if got := ask("GET", "/shell/work", "", http.StatusOK); got != `{"available":true}` {
		t.Errorf("a paired device: %s", got)
	}
	if got := ask("GET", "/shell/turns", "", http.StatusOK); !strings.Contains(got, id) {
		t.Errorf("a paired device sees %s", got)
	}
	ask("POST", "/shell/turns/stop", stop, http.StatusNoContent)
	finishWork(t, out, events, "stopped")
}

// A device paired over HTTPS keeps what it has: one that scans is another, with
// the pages alone.
func TestWelcomePaired(t *testing.T) {
	d := newDirect(t)
	d.pairDirect(`{"apps":["demo"]}`)
	paired := d.view().Devices[0]
	d.welcome(t, true)
	at, _ := d.reach(t)
	if !d.scan(t, at, d.invite(t), nil) {
		t.Fatal("not let in")
	}
	devices := d.view().Devices
	if len(devices) != 2 || devices[0].ID != paired.ID || devices[0].Welcomed || devices[0].Revision != paired.Revision || !devices[1].Scanned {
		t.Fatalf("the devices: %+v", devices)
	}
	d.welcome(t, false)
	if devices = d.view().Devices; len(devices) != 1 || devices[0].ID != paired.ID {
		t.Fatalf("after: %+v", devices)
	}
}

func TestWelcomeKeptAndFull(t *testing.T) {
	d, at := welcoming(t)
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
	localDirect(t, rm)
	views := func() []*Device {
		t.Helper()
		v, _ := r.s.remoteView()
		devices, _ := v["devices"].([]*Device)
		return devices
	}
	reach := func(app string) url.Values {
		t.Helper()
		ways, _ := r.ways(t, app)
		got := ways[len(ways)-1] // after this computer's own network
		f, err := url.ParseQuery(got.Welcome)
		if err != nil || got.Home != "https://"+r.homeHost || !strings.HasPrefix(got.App, "https://a") || len(ways) == 2 && !strings.HasPrefix(ways[0].App, "http://127.0.0.1:") {
			t.Fatalf("where %s is: %+v", app, ways)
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
	// Its page there works, sealed all the way, but the app's tasks aren't its.
	_, fragment, _ := strings.Cut(ask("key:a", "GET", web.Open+"demo", "").Header().Get("Location"), "#")
	pass, err := url.ParseQuery(fragment)
	if err != nil {
		t.Fatal(err)
	}
	rm.mu.Lock()
	id := rm.homeProofLocked("key:a").ID
	page := deviceRoute{origin: "https://" + rm.names["demo"], proof: "key:page"}
	rm.mu.Unlock()
	in := func(method, path, token string) *httptest.ResponseRecorder {
		q := httptest.NewRequestWithContext(t.Context(), method, page.origin+path, strings.NewReader(`{"description":"test"}`))
		q.Header.Set("Authorization", token)
		w := httptest.NewRecorder()
		rm.serveApp(w, q, r.h, "demo", page)
		return w
	}
	if w := in("GET", web.Enter+"?pass="+pass.Get("p"), ""); w.Header().Get("Location") != web.Launch {
		t.Fatalf("its pass: %d %v", w.Code, w.Header())
	}
	token := "Bearer " + rm.deviceToken(id, "demo", false)
	if read, begun := in("GET", "/shell/apps/demo/state", token), in("POST", "/shell/work", token); read.Code != http.StatusOK || begun.Code != http.StatusForbidden {
		t.Fatalf("the app's data: %d, a task it starts: %d %s", read.Code, begun.Code, begun.Body)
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
