package pairpage

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/matapao/ytre/internal/identity"
)

func get(t *testing.T, zone, path, language string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
	r.Header.Set("Accept-Language", language)
	Handler(zone).ServeHTTP(w, r)
	return w
}

func TestPage(t *testing.T) {
	for _, zone := range []string{"Custom.Private.Test", ""} {
		w := get(t, zone, "/", "")
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `data-zone="`+strings.ToLower(zone)+`"`) ||
			w.Header().Get("Referrer-Policy") != "no-referrer" || w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("the page lost its zone or privacy headers for %q", zone)
		}
	}
	for language, want := range map[string]string{
		"": "Trust ", "de-DE,de;q=0.9": "Trust ", "nb-NO,nb;q=0.9": "bruker sitt eget", "no": "bruker sitt eget", "nn-NO": "brukar sitt eige",
	} {
		body := get(t, "", "/", language).Body.String()
		if !strings.Contains(body, want) || !strings.Contains(body, identity.This.Name) || strings.Contains(body, "{product") {
			t.Errorf("%q: the page lacks %q or the product's name", language, want)
		}
	}
}

func TestScript(t *testing.T) {
	w := get(t, "", "/pair.js", "")
	source, err := files.ReadFile("pair.js")
	if err != nil || w.Code != http.StatusOK || w.Header().Get("Content-Type") != "text/javascript" ||
		w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Body.String() != string(source) {
		t.Fatal("only the embedded script is served as JavaScript")
	}
	if get(t, "", "/pair.html", "").Code != http.StatusNotFound {
		t.Error("a file was served at another path")
	}
}

// Which certificates the page offers, and which links it goes on to.
func TestOffers(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "node", "pair.test.mjs").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
