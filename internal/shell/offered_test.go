package shell

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A public home offers the apps its operator lists, as any site offers apps to
// add, and no other package.
func TestOfferedApps(t *testing.T) {
	r := newRemote(t)
	dir := r.s.remote.dir
	if err := os.Mkdir(filepath.Join(dir, "downloads"), 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(file, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	missing := func(paths ...string) {
		t.Helper()
		for _, p := range paths {
			if st, _, _ := r.fetch("GET", homeName, p); st != 404 {
				t.Errorf("%s: %d", p, st)
			}
		}
	}
	write("downloads/notes.webapp", "the package")
	write("downloads/other.webapp", "unlisted")
	missing(wellKnown, "/notes.webapp")

	sum := sha256.Sum256([]byte("the package"))
	digest := hex.EncodeToString(sum[:])
	good := `{"name":"Home","apps":[{"id":"notes","name":"Notes","version":"1.0","icon":"https://` + pubName + `/apps/demo/icon.svg",` +
		`"package":"/notes.webapp","sha256":"` + digest + `","installed":true,"note":"private"}]}`
	write("webapps.json", good)
	st, b, h := r.fetch("GET", homeName, wellKnown)
	if st != 200 || strings.Contains(b, "private") || strings.Contains(b, "installed") || h.Get("Content-Type") != "application/json" {
		t.Fatalf("list: %d %s %v", st, b, h)
	}
	// As another ytre reads it, and then fetches the package.
	c, ok := readCatalogue([]byte(b), "https://"+homeName+wellKnown)
	if !ok || len(c.Apps) != 1 || c.Apps[0].Package != "https://"+homeName+"/notes.webapp" || c.Apps[0].SHA256 != digest {
		t.Fatalf("read: %+v", c)
	}
	if st, b, h := r.fetch("GET", homeName, "/notes.webapp"); st != 200 || b != "the package" || h.Get("X-Content-Type-Options") != "nosniff" ||
		h.Get("Content-Disposition") != `attachment; filename="notes.webapp"` {
		t.Errorf("package: %d %q %v", st, b, h)
	}
	missing("/other.webapp", "/webapps.json", "/downloads/notes.webapp", "/notes.webapp?", "/notes.webapp/", "/%6eotes.webapp", "/demo.webapp")
	for _, p := range []string{wellKnown, "/notes.webapp"} {
		if st, _, _ := r.fetch("GET", pubName, p); st != 404 {
			t.Errorf("a public app offered %s: %d", p, st)
		}
		if st, _, _ := r.fetch("POST", homeName, p); st != 405 {
			t.Errorf("POST %s: %d", p, st)
		}
	}
	for _, change := range [][2]string{
		{`"/notes.webapp"`, `"/../remote.json"`}, {`"/notes.webapp"`, `"https://example.com/notes.webapp"`},
		{`"id":"notes"`, `"id":"../notes"`}, {digest, digest[:40]}, {digest, ""}, {`"apps":[`, `"apps":[{},`}, {`}]}`, `}`},
	} {
		write("webapps.json", strings.Replace(good, change[0], change[1], 1))
		missing(wellKnown, "/notes.webapp")
	}
}

// A public home serves the privacy policy and the terms its operator puts
// there, as pages that run and load nothing, and no other name does.
func TestPublicTexts(t *testing.T) {
	for _, page := range []string{"privacy", "terms"} {
		t.Run(page, func(t *testing.T) { testPublicText(t, "/"+page, page+".html") })
	}
}

func testPublicText(t *testing.T, at, file string) {
	r := newRemote(t)
	if st, _, _ := r.fetch("GET", homeName, at); st != 404 {
		t.Fatalf("without one: %d", st)
	}
	const text = "<!doctype html><title>Text</title>"
	if err := os.WriteFile(filepath.Join(r.s.remote.dir, file), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	st, b, h := r.fetch("GET", homeName, at)
	if st != 200 || b != text || h.Get("Content-Type") != "text/html; charset=utf-8" ||
		!strings.HasPrefix(h.Get("Content-Security-Policy"), "default-src 'none'; ") {
		t.Fatalf("the page: %d %v", st, h)
	}
	for _, not := range [][2]string{{homeName, "/" + file}, {homeName, at + "/"}, {pubName, at}} {
		if st, _, _ := r.fetch("GET", not[0], not[1]); st != 404 {
			t.Errorf("%s%s: %d", not[0], not[1], st)
		}
	}
	if st, _, _ := r.fetch("POST", homeName, at); st != 405 {
		t.Errorf("POST: %d", st)
	}
}

// webapps.sh's own policy and terms fit what a public home serves.
func TestWebAppsTexts(t *testing.T) {
	for _, file := range []string{"privacy.html", "terms.html"} {
		b, err := readStored(filepath.Join("..", "..", "distributions", "webapps.sh", file), 256<<10)
		if err != nil {
			t.Fatal(err)
		}
		for _, not := range []string{"<script", "<link", "src=", "url(", "@import"} {
			if strings.Contains(string(b), not) {
				t.Errorf("%s has %s, which its page's rules refuse", file, not)
			}
		}
	}
}
