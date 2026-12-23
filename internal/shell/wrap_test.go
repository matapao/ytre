package shell

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/matapao/ytre/internal/pagehost"
	"github.com/matapao/ytre/internal/web"
)

func TestWrappedRequestBoundary(t *testing.T) {
	outer := httptest.NewRequestWithContext(t.Context(), "POST", "/", nil)
	outer.Header.Set("Authorization", "Bearer outer")
	outer.Header.Set("Cookie", "not-a-device")
	parse := func(s string) (*http.Request, error) {
		return wrappedRequest(outer, "only.test", []byte("device"), []byte(s+"\n"))
	}
	for _, bad := range []string{
		`{"method":"GET","path":"https://other.test/"}`, `{"method":"CONNECT","path":"/"}`,
		`{"method":"GET","path":"//other"}`, `{"method":"GET","path":"/a/../shell/seat"}`,
		`{"method":"GET","path":"/.webapps%2fopen/demo"}`, `{"method":"GET","path":"/apps/demo%2F(1)"}`, `{"method":"GET","path":"/%2e%2e/"}`,
		`{"method":"GET","path":"/","path":"/apps/demo/"}`, `{"method":"GET","path":"/","host":"other"}`,
		`{"method":"GET","path":"/","headers":{"accept":"oops\r\ncookie: secret"}}`,
	} {
		if _, err := parse(bad); err == nil {
			t.Error("accepted ambiguous request", bad)
		}
	}
	for _, k := range []string{"host", "origin", "cookie", "upgrade", "x-forwarded-for", "x-webapps-proof", "proxy-authorization"} {
		if _, err := parse(`{"method":"GET","path":"/","headers":{"` + k + `":"a"}}`); err == nil {
			t.Error("accepted", k)
		}
	}
	req, err := parse(`{"method":"GET","path":"/apps/demo/","headers":{"x-webapps-instance":"cursor","if-match":"rev"}}`)
	if err != nil || req.Host != "only.test" || req.Header.Get("Origin") != "https://only.test" || req.Header.Get("Cookie") != "" ||
		req.Header.Get("Authorization") != "" || req.Header.Get("X-WebApps-Instance") != "cursor" || req.Header.Get("If-Match") != "rev" {
		t.Fatalf("lost the request boundary: %v", err)
	}
	// What a browser leaves as it is in an address.
	req, err = parse(`{"method":"GET","path":"/apps/demo/Photo%20(1)!'*[2]|3.svg"}`)
	if err != nil || req.URL.Path != "/apps/demo/Photo (1)!'*[2]|3.svg" {
		t.Fatalf("a file by its name: %v", err)
	}
}

func TestWrappedBrowserIdentity(t *testing.T) {
	rm := &remote{dir: t.TempDir()}
	checkHubOperation(t, rm.ensureChannelKeyLocked())
	pin := rm.wrapped.pin
	rm.wrapped.key = nil
	checkHubOperation(t, rm.ensureChannelKeyLocked())
	if pin != rm.wrapped.pin {
		t.Fatal("changed key on restart")
	}
	rm.names = map[string]string{deviceHome: "p.example.test"}
	rm.wrapped.key = nil
	checkHubOperation(t, os.Remove(filepath.Join(rm.dir, "browser-key.pem")))
	if rm.ensureChannelKeyLocked() == nil {
		t.Fatal("replaced missing browser signing key")
	}
}

// Node runs the real WebCrypto client through the same mTLS gateway used
// by an external MCP client. Only the test HTTP client's dialer is local.
func TestWrappedDevice(t *testing.T) {
	r := newWrappedRemote(t)
	installAnother(t, r.shellEnv, `{"id":"other","name":"Other"}`)
	r.touch("demo", "Photo (1).svg", "<svg/>")
	manifest, err := readAppFile(appDir(r.data, "demo"), "app.json")
	checkHubOperation(t, err)
	r.touch("demo", "app.json", strings.Replace(string(manifest), "{", `{"sandboxed":["game"],`, 1))
	checkHubOperation(t, os.Mkdir(filepath.Join(appDir(r.data, "demo"), "game"), 0o700))
	r.touch("demo", filepath.Join("game", "index.html"), "<script>play()</script>")
	rm := r.s.remote
	direct, link := r.code()
	u, err := url.Parse(link)
	checkHubOperation(t, err)
	f, err := url.ParseQuery(u.Fragment)
	checkHubOperation(t, err)
	if u.Path != "/" || u.RawQuery != "" || u.Host != r.homeHost || f.Get("h") != pagehost.WorkerHash() ||
		f.Get("n") != rm.conn || f.Get("k") != rm.wrapped.pin || f.Get("c") == "" || f.Get("c") == direct {
		t.Fatal("bad page link")
	}
	upstream := issuerOf(rm.conn) + web.Channel
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		data, err := io.ReadAll(req.Body)
		if err != nil || req.Method != "POST" || bytes.Contains(data, []byte("private-marker")) || bytes.Contains(data, []byte("demo/state")) {
			t.Error("gateway received unexpected traffic")
			w.WriteHeader(400)
			return
		}
		post, err := http.NewRequestWithContext(req.Context(), "POST", upstream, bytes.NewReader(data))
		if err != nil {
			t.Error(err)
			return
		}
		post.Header.Set("Content-Type", "application/octet-stream")
		post.Header.Set("Origin", req.Header.Get("Origin"))
		res, err := r.control.Do(post)
		if err != nil {
			t.Error(err)
			return
		}
		defer func() { _ = res.Body.Close() }()
		b, err := io.ReadAll(res.Body)
		if err != nil || bytes.Contains(b, []byte("private-marker")) || res.Header.Get("Set-Cookie") != "" ||
			res.Header.Get("Access-Control-Allow-Origin") != req.Header.Get("Origin") {
			t.Error("gateway saw private reply, unexpected origin or incomplete response")
		}
		w.Header().Set("Content-Type", res.Header.Get("Content-Type"))
		w.WriteHeader(res.StatusCode)
		_, _ = w.Write(b)
	}))
	defer proxy.Close()
	ctx, stop := context.WithTimeout(t.Context(), 30*time.Second)
	defer stop()
	cmd := exec.CommandContext(ctx, "node", "testdata/wrapped.mjs")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	in, err := cmd.StdinPipe()
	checkHubOperation(t, err)
	defer func() { _ = in.Close() }()
	out, err := cmd.StdoutPipe()
	checkHubOperation(t, err)
	checkHubOperation(t, cmd.Start())
	events := bufio.NewScanner(out)
	enc := json.NewEncoder(in)
	checkHubOperation(t, enc.Encode([]string{proxy.URL, link, direct}))
	var id string
	for events.Scan() {
		switch events.Text() {
		case "approve":
			id = r.approve()
		case "keep":
			if res, b := r.do("PUT", "/shell/remote/devices/"+id, `{"apps":["demo"],"keep":["demo"],"revision":2}`, nil); res.StatusCode != 204 {
				t.Fatal("keeping an app", res.StatusCode, b)
			}
		case "forget":
			if res, _ := r.do("DELETE", "/shell/remote/devices/"+id, `{"revision":3}`, nil); res.StatusCode != 204 {
				t.Fatal("revoking device", res.StatusCode)
			}
			// The shell closes the device's connections. A browser sends again
			// on a new one when a kept one closes under it; Go's client doesn't
			// for a POST.
			r.control.CloseIdleConnections()
		default:
			t.Error("unknown test event")
			stop()
		}
		checkHubOperation(t, enc.Encode(true))
	}
	if err := cmd.Wait(); err != nil || id == "" {
		t.Fatalf("browser grant test: %v %s", err, stderr.String())
	}
}

func TestWrappedKeysByApproval(t *testing.T) {
	rm := newShell(t).s.remote
	rm.conf.Wrap = "p.example.test"
	rm.names[deviceHome] = "habcdefghijklmnopqrstuvwxyz.p.example.test"
	rm.names["demo"] = "aabcdefghijklmnopqrstuvwxyz.p.example.test"
	rm.off = false
	home := deviceRoute{origin: "https://" + rm.names[deviceHome], proof: "key:first"}
	app := deviceRoute{origin: "https://" + rm.names["demo"], proof: "key:app"}
	pair := func(via deviceRoute) *Device {
		t.Helper()
		code := rm.newCode(scope{All: true}).wrapped
		if code == "" {
			t.Fatal("no pairing code")
		}
		id, _, err := rm.redeem(code, "test", via)
		checkHubOperation(t, err)
		rm.mu.Lock()
		defer rm.mu.Unlock()
		rm.devices[id].Approved = true
		return rm.devices[id]
	}
	first := pair(home)
	if _, _, err := rm.redeem(rm.newCode(scope{All: true}).wrapped, "duplicate", home); err == nil {
		t.Fatal("the same Home key claimed a second approval")
	}
	otherHome := deviceRoute{origin: home.origin, proof: "key:second"}
	second := pair(otherHome)
	enter := func(d *Device, via, child deviceRoute, want int) string {
		t.Helper()
		w := httptest.NewRecorder()
		rm.open(w, httptest.NewRequestWithContext(t.Context(), "GET", "/", nil), d, "demo", via)
		u, err := url.Parse(w.Header().Get("Location"))
		checkHubOperation(t, err)
		f, err := url.ParseQuery(u.Fragment)
		checkHubOperation(t, err)
		if f.Get("p") == "" || f.Get("b") == "" || f.Get("o") != home.origin {
			t.Fatal("missing launch binding")
		}
		w = httptest.NewRecorder()
		rm.enter(w, httptest.NewRequestWithContext(t.Context(), "GET", web.Enter+"?pass="+f.Get("p"), nil), "demo", child)
		if w.Code != want {
			t.Fatalf("enter got %d, want %d", w.Code, want)
		}
		return f.Get("b")
	}
	one := enter(first, home, app, 303)
	if v := rm.wrappedDevice("demo", app); v == nil || v.ID != first.ID || first.Keys["demo"] != "" {
		t.Fatal("expected an in-memory app grant for the first approval")
	}
	if one == enter(second, otherHome, app, 403) {
		t.Fatal("both approvals used the same app binding")
	}
	otherApp := deviceRoute{origin: app.origin, proof: "key:app2"}
	enter(second, otherHome, otherApp, 303)
	if v := rm.wrappedDevice("demo", otherApp); v == nil || v.ID != second.ID {
		t.Fatal("second approval not isolated")
	}
	rm.mu.Lock()
	g := rm.wrapped.apps[app.proof]
	if strings.Contains(g.until.String(), "m=") {
		t.Error("its age doesn't count the time the computer sleeps")
	}
	g.until = time.Now().Add(-time.Second)
	rm.wrapped.apps[app.proof] = g
	rm.mu.Unlock()
	if rm.wrappedDevice("demo", app) != nil || rm.wrappedDevice("demo", otherApp) == nil {
		t.Fatal("expiry affected the wrong approval")
	}
	enter(first, home, app, 303)
	// An app that goes takes nothing of another's with it. What the person
	// changes counts at once, for the device they changed.
	checkHubOperation(t, rm.forgetApp("other"))
	if rm.wrappedDevice("demo", app) == nil || rm.wrappedDevice("demo", otherApp) == nil {
		t.Fatal("cut off as another app went")
	}
	rm.mu.Lock()
	second.All, second.Apps = false, []string{"other"}
	first.Serve, first.Keep = []string{"demo"}, []string{"demo"}
	rm.mu.Unlock()
	if rm.wrappedDevice("demo", otherApp) != nil || rm.wrappedDevice("demo", app) == nil {
		t.Fatal("a change counted for the wrong device")
	}
	read := rm.wrappedDevice("demo", app)
	checkHubOperation(t, rm.forgetApp("demo"))
	if rm.wrappedDevice("demo", app) != nil {
		t.Fatal("an app that went is still open")
	}
	if !read.serves("demo") || !read.keeps("demo") {
		t.Fatal("the device a request read changed under it")
	}

	// The person approved this one as they made its code, so its page gives no name.
	code := rm.newCode(scope{All: true, Approved: true, Label: "Box"}).wrapped
	req := httptest.NewRequestWithContext(t.Context(), "POST", web.Pair, strings.NewReader(url.Values{"name": {""}, "code": {code}}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	box := deviceRoute{origin: home.origin, proof: "key:box"}
	rm.pair(w, req, box)
	if d := rm.wrappedDevice(deviceHome, box); w.Code != 303 || d == nil || !d.Approved || d.Label != "Box" {
		t.Fatalf("a device with no one at it: %d %+v", w.Code, d)
	}
}
