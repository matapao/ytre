package shell

import (
	"regexp"
	"strings"
	"testing"

	"github.com/matapao/ytre/internal/identity"
)

// A home serves the texts for whoever makes a web app, as app_api gives them. An app's own name doesn't.
func TestReference(t *testing.T) {
	r := newRemote(t)
	for path, want := range map[string]struct{ text, title string }{
		"/llms.txt":      {appAPI, "# Web apps for " + identity.This.Name + "\n"},
		"/llms-data.txt": {dataAPI, "# Split views and QR codes in " + identity.This.Name + ", and saved data and other sites without `app.js`\n"},
		"/llms-work.txt": {workAPI, "# Tools, agent runtimes and services for web apps in " + identity.This.Name + "\n"},
	} {
		st, text, h := r.fetch("GET", homeName, path)
		if st != 200 || h.Get("Content-Type") != "text/plain; charset=utf-8" || h.Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("%s: %d %v", path, st, h)
		}
		if text != want.text || !strings.HasPrefix(text, want.title) {
			t.Errorf("%s isn't what app_api says: %.80s", path, text)
		}
		if st, _, _ := r.fetch("GET", pubName, path); st != 404 {
			t.Errorf("an app's own name has %s: %d", path, st)
		}
		if st, _, _ := r.fetch("POST", homeName, path); st != 405 {
			t.Errorf("POST %s: %d", path, st)
		}
		// Readers cut a text at 20,000 characters, where a distribution's longer name and address have to fit too. Some
		// leave out what stands between angle brackets.
		if n := len([]rune(text)); n > 19870 {
			t.Errorf("%s has %d characters", path, n)
		}
		if tag := regexp.MustCompile(`<[^\s<>][^<>\n]*>`).FindString(text); tag != "" {
			t.Errorf("%s has %q", path, tag)
		}
		if left := regexp.MustCompile(`\{(?:product.*?|site)\}`).FindString(text); left != "" {
			t.Errorf("%s still has %s", path, left)
		}
	}
	for _, path := range []string{"/llms", "/llms/", "/reference.go"} {
		if st, _, _ := r.fetch("GET", homeName, path); st != 404 {
			t.Errorf("%s: %d", path, st)
		}
	}
}
