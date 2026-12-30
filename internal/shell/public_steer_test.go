package shell

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/matapao/ytre/internal/web"
)

func TestPublicSteering(t *testing.T) {
	r := newRemote(t)
	visitor := *r.device
	visitor.Timeout = 0
	const path = "/shell/steer"
	const socket = "wss://" + homeName + path
	const home = "https://" + homeName
	const app = "https://" + pubName
	for _, origins := range [][]string{nil, {""}, {"null"}, {app}, {home, home}, {home, app}, {home + "/"}, {home + ":443"}, {"http://" + homeName}} {
		if _, st := namesAt(t, &visitor, socket, origins...); st != http.StatusForbidden {
			t.Fatalf("steering from %q: %d", origins, st)
		}
	}
	if _, st := namesAt(t, &visitor, "wss://"+pubName+path, app); st != http.StatusNotFound {
		t.Fatalf("steering on the app: %d", st)
	}
	if res, _ := r.do("GET", path, "", nil); res.StatusCode != http.StatusNotFound {
		t.Fatalf("steering on the local shell: %d", res.StatusCode)
	}
	code, _ := r.code()
	if r.pair(code) != http.StatusSeeOther {
		t.Fatal("pair")
	}
	r.approve()
	if st, _, _ := r.home("GET", path, "", r.seat()); st != http.StatusNotFound {
		t.Fatalf("steering on an approved device: %d", st)
	}

	screen := pageAt(t, &visitor, socket, home, "screen", r.token)
	phone := pageAt(t, &visitor, socket, home, "phone", "")
	wall := pageAt(t, &visitor, "wss://"+pubName+web.Names, app, "wall", "")
	if screen.own || phone.own {
		t.Fatal("a public home's page has names of the home's own")
	}
	// Even with an invitation, a screen's names are of its home alone.
	at, theirs := "~"+screen.id+".p1", "~"+wall.id+".p1"
	invited := func(at string) fields { return fields{"at": at, "invite": pageKey("ticket")} }
	screen.ask("invite", invited(at))
	wall.refused("gone", "enter", invited(at))
	wall.ask("invite", invited(theirs))
	phone.refused("gone", "enter", invited(theirs))
	phone.ask("enter", invited(at))
	phone.ask("listen", fields{"names": []string{at + ".screen"}})
	screen.send(at+".screen", phone.id, "123456")
	phone.hears(at+".screen", screen.id, "123456")
	if res, _ := r.do("PUT", "/shell/remote", `{"on":false}`, nil); res.StatusCode != http.StatusNoContent {
		t.Fatalf("relay off: %d", res.StatusCode)
	}
	screen.closed()
	phone.closed()
}

func TestPublicAppHomeOrigin(t *testing.T) {
	r := newRemote(t)
	if err := os.Mkdir(filepath.Join(appDir(r.data, "other"), "walls"), 0o700); err != nil {
		t.Fatal(err)
	}
	r.touch("other", "walls/catalog.json", "{}")
	const catalog = "/apps/other/walls/catalog.json"
	const origin = "https://" + homeName
	for _, path := range []string{"/apps/other/", catalog} {
		st, _, h := r.fetch("GET", pubName, path)
		if st != 200 || h.Get("WebApps-Home") != origin || h.Get("Content-Security-Policy") != "frame-ancestors 'self' "+origin {
			t.Fatalf("public app %s: %d %v", path, st, h)
		}
	}
	if _, _, h := r.fetch("GET", homeName, "/shell/public"); h.Get("WebApps-Home") != "" {
		t.Fatal("public home advertised a parent")
	}
	host := strings.TrimPrefix(r.s.appOrigin("other"), "http://")
	if res, _ := r.do("GET", catalog, "", map[string]string{"Host": host}); res.StatusCode != 200 || res.Header.Get("WebApps-Home") != "" {
		t.Fatalf("local app: %d %v", res.StatusCode, res.Header)
	}
}
