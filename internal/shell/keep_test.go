package shell

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"crypto/tls"
	"crypto/x509"
	"encoding/base64"

	"github.com/matapao/ytre/internal/web"
)

// pairDirect is a device paired and approved over HTTPS on this computer's
// own network, with the access given: its home's address and its ID.
func (d *directEnv) pairDirect(access string) (home, id string) {
	d.t.Helper()
	if res, _ := d.do("PUT", "/shell/remote/direct", `{"on":true}`, nil); res.StatusCode != 204 {
		d.t.Fatalf("direct on: %d", res.StatusCode)
	}
	res, b := d.do("POST", "/shell/remote/code", access, nil)
	var c struct{ Code, DirectCert string }
	if res.StatusCode != 200 || json.Unmarshal([]byte(b), &c) != nil {
		d.t.Fatalf("a code: %d %s", res.StatusCode, b)
	}
	der, _ := base64.StdEncoding.DecodeString(c.DirectCert)
	root, err := x509.ParseCertificate(der)
	if err != nil {
		d.t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(root)
	d.device.Transport = &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS13}}
	home = "https://127.0.0.1:" + strconv.Itoa(d.port(deviceHome))
	form := url.Values{"code": {c.Code}, "name": {"Phone"}}.Encode()
	if res, err := d.get("POST", home, web.Pair, form, map[string]string{"Content-Type": "application/x-www-form-urlencoded", "Origin": home}); err != nil || res.StatusCode != 303 {
		d.t.Fatalf("pairing: %v %v", res, err)
	}
	id = d.view().Devices[0].ID
	if res, _ := d.do("POST", "/shell/remote/devices/"+id+"/approve", `{"revision":1,"code":"`+d.s.remote.confirmCode(id)+`"}`, nil); res.StatusCode != 204 {
		d.t.Fatalf("approving: %d", res.StatusCode)
	}
	return home, id
}

// read is what the device gets at base+path, whole.
func (d *directEnv) read(base, path, token string) (int, string, http.Header) {
	d.t.Helper()
	req, err := http.NewRequestWithContext(d.t.Context(), "GET", base+path, nil)
	if err != nil {
		d.t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := d.device.Do(req)
	if err != nil {
		d.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b), res.Header
}

type seatKept struct {
	Keep string
	Apps []seatApp
}

func (d *directEnv) seatApps(home string) seatKept { return d.seatAppsAt(home, "/shell/apps") }

func (d *directEnv) seatAppsAt(home, path string) (got seatKept) {
	d.t.Helper()
	_, b, _ := d.read(home, "/shell/seat", "")
	var seat struct{ Token string }
	if json.Unmarshal([]byte(b), &seat) != nil || seat.Token == "" {
		d.t.Fatalf("its seat: %s", b)
	}
	if st, b, _ := d.read(home, path, seat.Token); st != 200 || json.Unmarshal([]byte(b), &got) != nil {
		d.t.Fatalf("its apps: %d %s", st, b)
	}
	return got
}

// A device keeps nothing until the person chooses an app for it, one it
// reaches. Then the app's own address lists its files and nothing else, its
// home lists the page that opens it, and both serve every file they list.
func TestKeepOnDevice(t *testing.T) {
	d := newDirect(t)
	installAnother(t, d.shellEnv, `{"id":"other","name":"Other"}`)
	dir := filepath.Join(d.data, "apps", "demo")
	if err := os.MkdirAll(filepath.Join(dir, "sound"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"sound/rain.txt": "rain", "sound/F# 100%.txt": "sharp", "sound/index.html": "more", ".secret": "hidden"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	home, id := d.pairDirect(`{"apps":["demo"]}`)
	if d.view().Devices[0].Keep != nil {
		t.Fatal("a device keeps an app nobody chose for it")
	}
	if got := d.seatApps(home); got.Keep != "" || len(got.Apps) != 1 || got.Apps[0].Keep != nil {
		t.Fatalf("nothing kept: %+v", got)
	}
	for _, p := range []string{web.Keep, web.Keeping, web.KeepModule, web.Keeper} {
		if st, _, _ := d.read(home, p, ""); st != 404 {
			t.Fatalf("%s with nothing kept: %d", p, st)
		}
	}

	device := "/shell/remote/devices/" + id
	if res, _ := d.do("PUT", device, `{"revision":2,"apps":["demo"],"keep":["other"]}`, nil); res.StatusCode != 400 {
		t.Fatalf("keeping an app it doesn't reach: %d", res.StatusCode)
	}
	if res, _ := d.do("PUT", device, `{"revision":2,"apps":["demo","other"],"keep":["demo"]}`, nil); res.StatusCode != 204 {
		t.Fatalf("keeping demo: %d", res.StatusCode)
	}
	got := d.seatApps(home)
	var keep *seatKeep
	for _, a := range got.Apps {
		if a.ID == "demo" {
			keep = a.Keep
		} else if a.Keep != nil {
			t.Fatalf("%s is kept too", a.ID)
		}
	}
	base := "https://127.0.0.1:" + strconv.Itoa(d.port("demo"))
	if keep == nil || got.Keep == "" || keep.Build == "" || keep.Origin != base {
		t.Fatalf("demo kept: %+v %+v", got, keep)
	}
	// A home that only follows its apps is told nothing of it.
	if got := d.seatAppsAt(home, "/shell/apps?status"); got.Keep != "" || len(got.Apps) != 2 || got.Apps[0].Keep != nil || got.Apps[1].Keep != nil {
		t.Fatalf("followed: %+v", got)
	}

	// The page that stores it, by the pass its home gives.
	st, _, h := d.read(base, web.Keeping, "")
	if st != 303 || h.Get("Location") != home+web.Open+"demo?keep" {
		t.Fatalf("without its cookie: %d %s", st, h.Get("Location"))
	}
	_, _, h = d.read(home, web.Open+"demo?keep", "")
	at := strings.TrimPrefix(h.Get("Location"), base)
	if _, _, h = d.read(base, at, ""); h.Get("Location") != web.Keeping {
		t.Fatalf("the pass leads to %s", h.Get("Location"))
	}
	st, b, h := d.read(base, web.Keeping, "")
	if st != 200 || !strings.Contains(b, web.KeepModule) || !strings.Contains(h.Get("Content-Security-Policy"), "frame-ancestors 'self' "+home) {
		t.Fatalf("the page that stores it: %d %s %v", st, b, h)
	}
	if st, _, h := d.read(base, web.Keeper, ""); st != 200 || h.Get("Service-Worker-Allowed") != "/" {
		t.Fatalf("its worker: %d %v", st, h)
	}

	list := func(base string) (l keepList) {
		t.Helper()
		st, b, _ := d.read(base, web.Keep, "")
		if st != 200 || json.Unmarshal([]byte(b), &l) != nil {
			t.Fatalf("the list at %s: %d %s", base, st, b)
		}
		for at, file := range l.Files {
			if strings.Contains(at, ".secret") || strings.HasPrefix(at, "/shell/turns") {
				t.Fatalf("kept: %s", at)
			}
			if st, body, h := d.read(base, file, ""); st != 200 || strings.Contains(body, d.token) || h.Get("Cache-Control") != "no-store" {
				t.Fatalf("%s for %s: %d %v", file, at, st, h)
			}
		}
		return l
	}
	app := list(base)
	if app.Build != keep.Build || app.Files["/apps/demo/"] != "/apps/demo/index.html" || app.Files["/apps/demo/sound/rain.txt"] == "" ||
		app.Files["/apps/demo/index.html"] == "" || app.Files["/apps/demo/sound/"] != "/apps/demo/sound/index.html" || app.Files["/apps/demo/sound/F%23%20100%25.txt"] == "" ||
		app.Files[web.AppModule] == "" || app.Files[web.NamesModule] == "" || app.Apps != nil {
		t.Fatalf("demo's list: %+v", app)
	}
	away := list(home)
	if away.Build != got.Keep || len(away.Apps) != 1 || away.Apps[0].ID != "demo" || away.Apps[0].Page != base+"/apps/demo/" {
		t.Fatalf("its home's list: %+v", away)
	}

	// Another build once a file changes, there and at the home.
	if err := os.WriteFile(filepath.Join(dir, "sound", "rain.txt"), []byte("heavy rain"), 0o600); err != nil {
		t.Fatal(err)
	}
	if l := list(base); l.Build == app.Build || list(home).Build == away.Build {
		t.Fatal("the same build of other files")
	}

	// While it can't be read, the home is told that it is kept still.
	manifest, err := readAppFile(dir, "app.json")
	if err != nil {
		t.Fatal(err)
	}
	d.touch("demo", "app.json", string(manifest[:len(manifest)/2]))
	if got := d.seatApps(home); got.Keep != " demo" || len(got.Apps) != 1 {
		t.Fatalf("demo, half written: %+v", got)
	}
	d.touch("demo", "app.json", string(manifest))
	if got := d.seatApps(home); got.Keep != list(home).Build || len(got.Apps) != 2 {
		t.Fatalf("demo, whole again: %+v", got)
	}

	// No longer kept: nothing is listed. No longer known: the page says to drop it.
	if res, _ := d.do("PUT", device, `{"revision":3,"apps":["demo"]}`, nil); res.StatusCode != 204 {
		t.Fatalf("no longer kept: %d", res.StatusCode)
	}
	if st, _, _ := d.read(base, web.Keep, ""); st != 404 || d.seatApps(home).Keep != "" {
		t.Fatalf("still listed: %d", st)
	}
	if st, _, _ := d.read(base, web.Drop, ""); st != 204 {
		t.Fatalf("an address without a worker, asked to drop: %d", st)
	}
	if res, _ := d.do("DELETE", device, `{"revision":4}`, nil); res.StatusCode != 204 {
		t.Fatalf("forgetting: %d", res.StatusCode)
	}
	if st, b, h := d.read(home, "/", ""); st != 401 || !strings.Contains(b, web.Drop) || !strings.Contains(h.Get("Content-Security-Policy"), "frame-src https:") {
		t.Fatalf("its home, forgotten: %d %s", st, b)
	}
}

// A form another website sends to a device's home comes without the cookie. It drops nothing the device keeps.
func TestOnlyAVisitDrops(t *testing.T) {
	e := newShell(t)
	via := deviceRoute{origin: "https://x.test"}
	for method, want := range map[string]bool{"GET": true, "POST": false} {
		w := httptest.NewRecorder()
		e.s.remote.serveHome(w, httptest.NewRequestWithContext(t.Context(), method, via.origin+"/", nil), via)
		if drops := strings.Contains(w.Body.String(), web.Drop); w.Code != http.StatusUnauthorized || drops != want {
			t.Errorf("%s from a device not known here: %d, drops %v", method, w.Code, drops)
		}
	}
}

// Over plain HTTP, a device keeps nothing.
func TestKeepNeedsHTTPS(t *testing.T) {
	for via, want := range map[deviceRoute]bool{
		{origin: "https://x.test"}: true, {origin: "https://10.0.0.2:1", direct: true}: true,
		{origin: "http://10.0.0.2:1", direct: true}: false, {origin: "https://x.test", proof: "key"}: true,
	} {
		if via.canKeep() != want {
			t.Errorf("%+v keeps: %v", via, !want)
		}
	}
	d := Device{Apps: []string{"demo"}, Keep: []string{"demo", "other"}}
	if !d.keeps("demo") || d.keeps("other") {
		t.Error("a device keeps what it doesn't reach")
	}
	d.GuestView = "x"
	if d.keeps("demo") {
		t.Error("a guest keeps an app")
	}
}

// An app over a limit can't be chosen, and one that has grown past it is no
// longer listed. A folder's page is one file at two addresses.
func TestKeepLimit(t *testing.T) {
	d := newDirect(t)
	dir := filepath.Join(d.data, "apps", "demo")
	fill := func(kind string, n int) {
		t.Helper()
		for i := range n {
			d.touch("demo", kind+strconv.Itoa(i), "")
		}
	}
	for i := range maxKeptFiles/4 + 1 {
		page := "page" + strconv.Itoa(i)
		if err := os.Mkdir(filepath.Join(dir, page), 0o700); err != nil {
			t.Fatal(err)
		}
		d.touch("demo", filepath.Join(page, "index.html"), "")
	}
	fill("file", maxKeptFiles/2)
	home, id := d.pairDirect(`{"apps":["demo"],"keep":["demo"]}`)
	_, _, h := d.read(home, web.Open+"demo?keep", "")
	base := "https://127.0.0.1:" + strconv.Itoa(d.port("demo"))
	d.read(base, strings.TrimPrefix(h.Get("Location"), base), "")
	check := func(what string, kept bool) {
		t.Helper()
		st, _, _ := d.read(base, web.Keep, "")
		if got := d.seatApps(home); len(got.Apps) != 1 || (got.Apps[0].Keep != nil) != kept || (st == 200) != kept || !kept && st != 404 {
			t.Fatalf("%s: %+v, %d", what, got, st)
		}
		if kept {
			return
		}
		for method, path := range map[string]string{"PUT": "/shell/remote/devices/" + id, "POST": "/shell/remote/code"} {
			body := `{"apps":["demo"],"keep":["demo"]` + map[string]string{"PUT": `,"revision":2`}[method] + `}`
			if res, b := d.do(method, path, body, nil); res.StatusCode != http.StatusRequestEntityTooLarge {
				t.Fatalf("%s, chosen by %s: %d %s", what, method, res.StatusCode, b)
			}
		}
	}
	check("an app within the limits", true)
	large := filepath.Join(dir, "large.bin")
	d.touch("demo", "large.bin", "")
	if err := os.Truncate(large, maxKept+1); err != nil {
		t.Fatal(err)
	}
	check("an app of too many bytes", false)
	if err := os.Remove(large); err != nil {
		t.Fatal(err)
	}
	fill("more", maxKeptFiles/4)
	check("an app of too many files", false)
}

// The kept home imports nothing it doesn't keep.
func TestKeptHomeIsWhole(t *testing.T) {
	imports := regexp.MustCompile(`from "\./([\w-]+\.js)"`)
	loads := regexp.MustCompile(`(?:src|href)="(/shell/[^"]+\.(?:js|css|svg|json))"`)
	page, err := pageFiles.ReadFile("page/kept.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range loads.FindAllStringSubmatch(string(page), -1) {
		if homeKept[m[1]] == "" {
			t.Errorf("kept.html loads %s", m[1])
		}
	}
	for at := range homeKept {
		if name, ok := strings.CutPrefix(at, "/shell/js/"); ok {
			b, err := pageFiles.ReadFile("page/js/" + name)
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range imports.FindAllStringSubmatch(string(b), -1) {
				if homeKept["/shell/js/"+m[1]] == "" {
					t.Errorf("%s imports %s", name, m[1])
				}
			}
		}
	}
}
