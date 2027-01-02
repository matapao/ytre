package shell

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/matapao/ytre/internal/web"
)

// ways is what app's page on the computer hears of where other devices find it.
func (e *shellEnv) ways(t *testing.T, app string) ([]wayIn, bool) {
	t.Helper()
	res, b := e.do("GET", web.Reach, "", map[string]string{"Host": strings.TrimPrefix(e.s.appOrigin(app), "http://"), "Authorization": ""})
	var got struct {
		Ways []wayIn
		Ask  bool
	}
	if res.StatusCode != http.StatusOK || json.Unmarshal([]byte(b), &got) != nil || got.Ways == nil {
		t.Fatalf("where %s is: %d %s", app, res.StatusCode, b)
	}
	return got.Ways, got.Ask
}

// reach is the first of demo's.
func (e *shellEnv) reach(t *testing.T) (at, home string) {
	t.Helper()
	if ways, _ := e.ways(t, "demo"); len(ways) != 0 {
		return ways[0].App, ways[0].Home
	}
	return "", ""
}

func TestReachDirect(t *testing.T) {
	d := newDirect(t)
	if at, home := d.reach(t); at != "" || home != "" {
		t.Fatalf("reached with every way off: %q %q", at, home)
	}
	home, _ := d.pairDirect(`{"apps":["demo"]}`)
	at, by := d.reach(t)
	if at != "https://127.0.0.1:"+strconv.Itoa(d.port("demo")) || by != "" {
		t.Fatalf("directly: %q %q", at, by)
	}
	// Another origin's page, the shell's own and a device are told nothing.
	host := strings.TrimPrefix(d.s.appOrigin("demo"), "http://")
	if res, _ := d.do("GET", web.Reach, "", map[string]string{"Host": host, "Origin": "https://evil.example"}); res.StatusCode != http.StatusNotFound {
		t.Fatalf("another site's page: %d", res.StatusCode)
	}
	if res, _ := d.do("GET", web.Reach, "", nil); res.StatusCode != http.StatusNotFound {
		t.Fatalf("the shell's page: %d", res.StatusCode)
	}

	// The first scan: the page asked for is what opens, once the device has a
	// pass. No address on the way has a fragment, so the browser keeps the link's.
	const page = "/apps/demo/index.html"
	base, next := at, page
	for range 6 {
		res, err := d.get("GET", base, next, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode == http.StatusOK {
			break
		}
		to, err := url.Parse(res.Header.Get("Location"))
		if err != nil || res.StatusCode/100 != 3 || to.Fragment != "" {
			t.Fatalf("from %s: %d to %q", next, res.StatusCode, res.Header.Get("Location"))
		}
		if to.Host != "" {
			base = to.Scheme + "://" + to.Host
		}
		if base != at && base != home {
			t.Fatalf("led to %s", base)
		}
		next = to.RequestURI()
	}
	if base != at || next != page {
		t.Fatalf("ended at %s%s", base, next)
	}
	if res, err := d.get("GET", at, web.Reach, "", nil); err != nil || res.StatusCode == http.StatusOK {
		t.Fatalf("a device asks: %v %v", res, err)
	}
	if res, _ := d.do("PUT", "/shell/remote/direct", `{"on":false}`, nil); res.StatusCode != http.StatusNoContent {
		t.Fatal("direct off failed")
	}
	if at, _ := d.reach(t); at != "" {
		t.Fatalf("reached with direct off: %q", at)
	}
}

func TestReachThroughHub(t *testing.T) {
	r := newRemoteOn(t, newOperatorHub(t), "h1testhost", RemoteConf{})
	at, home := r.reach(t)
	r.s.remote.mu.Lock()
	name := r.s.remote.names["demo"]
	r.s.remote.mu.Unlock()
	if name == "" || at != "https://"+name || home != "" {
		t.Fatalf("through the hub: %q %q", at, home)
	}
	localDirect(t, r.s.remote)
	if res, _ := r.do("PUT", "/shell/remote/direct", `{"on":true}`, nil); res.StatusCode != http.StatusNoContent {
		t.Fatal("direct on failed")
	}
	if at, _ := r.reach(t); !strings.HasPrefix(at, "https://127.0.0.1:") {
		t.Fatalf("both ways on: %q", at)
	}
}

func TestReachWrapped(t *testing.T) {
	h := testOperatorHub(t, true)
	h.startEnrollment(t, true)
	e := newShell(t)
	enrollShell(t, e.s.remote, h.enrollment(t, channelCertificate(t, x509.ExtKeyUsageClientAuth)))
	rm, err := openRemote(e.s)
	checkHubOperation(t, err)
	e.s.remote = rm
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(func() { cancel(); <-rm.done })
	checkHubOperation(t, rm.start(ctx, e.h))
	at, home := e.reach(t)
	if !strings.HasPrefix(at, "https://a") || !strings.HasPrefix(home, "https://h") {
		t.Fatalf("a wrapped app: %q %q", at, home)
	}
}

func TestAppPage(t *testing.T) {
	for p, want := range map[string]string{
		"/apps/demo/pad.html": "/apps/demo/pad.html", "/apps/demo/pad/": "/apps/demo/pad/", "/apps/demo/": "", "/apps/demo": "", "": "",
		"/apps/other/pad.html": "", "/apps/demo/../other/": "", "/apps/demo//evil.example": "", "//evil.example/apps/demo/x": "",
		"https://evil.example/apps/demo/x": "", `/apps/demo/\evil.example`: "", "/shell/apps": "",
	} {
		if got := appPage("demo", p); got != want {
			t.Errorf("%q: %q", p, got)
		}
	}
}
