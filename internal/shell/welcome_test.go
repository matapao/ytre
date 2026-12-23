package shell

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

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
	d.welcome(t, true)
	at, _ = d.reach(t)
	d.welcome(t, on)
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
	res, err = d.get("GET", at, steer, "", nil)
	if err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("the page: %v %v", res, err)
	}
	if got := res.Header.Get("Content-Security-Policy"); !strings.HasPrefix(got, "frame-ancestors 'self';") {
		t.Fatalf("who frames the app's pages: %q", got)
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
	// Its pass is good at its own door alone, and nobody else has one there.
	secure := "https://127.0.0.1:" + strconv.Itoa(d.s.remote.listenerFor("demo"))
	if got := d.status(t, secure, steer); at == secure || !strings.HasPrefix(at, "http://") || got != http.StatusSeeOther {
		t.Fatalf("at the app's own address: %d", got)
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
	if d.invite(t) != "" {
		t.Fatal("an app lets devices in by itself")
	}
	if _, err := d.get("GET", at, steer, "", nil); err == nil {
		t.Fatal("the plain door is open with nobody to let in")
	}
	d.welcome(t, true)
	if d.invite(t) == "" || d.scan(t, at, "", nil) || d.scan(t, at, invitation("", time.Now(), 0), nil) {
		t.Fatal("let in with no invitation")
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

// A device paired and given the app has its pass at the app's own address, and
// is as any other at the plain door: what is sent there lets nobody in as it.
func TestWelcomePaired(t *testing.T) {
	d := newDirect(t)
	d.pairDirect(`{"apps":["demo"]}`)
	d.welcome(t, true)
	at, _ := d.reach(t)
	paired := d.view().Devices[0].ID
	rm := d.s.remote
	rm.mu.Lock()
	rm.entryTokens["pass"] = entryToken{device: paired, app: "demo", until: time.Now().Add(time.Minute)}
	rm.mu.Unlock()
	if got := d.status(t, at, web.Enter+"?pass=pass"); got != http.StatusForbidden {
		t.Fatalf("a paired device's pass at the plain door: %d", got)
	}
	if got := d.status(t, at, steer); got != http.StatusUnauthorized {
		t.Fatalf("a paired device at the plain door: %d", got)
	}
	if !d.scan(t, at, d.invite(t), nil) || len(d.view().Devices) != 2 {
		t.Fatal("not let in as any other")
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
