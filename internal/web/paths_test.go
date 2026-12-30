package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

// Each module is served from its file, as a script that is never read as
// anything else; one whose file is missing isn't served.
func TestModules(t *testing.T) {
	files := fstest.MapFS{}
	for _, file := range modules {
		files[file] = &fstest.MapFile{Data: []byte("export const file = " + `"` + file + `"`)}
	}
	delete(files, "qr.js")
	if InstalledModule(Names) || InstalledModule(Wires) || InstalledModule(Keeper) {
		t.Error("a path that is no module passes for one")
	}
	mux := http.NewServeMux()
	ServeModules(mux, files)
	for p, file := range modules {
		if !strings.HasPrefix(p, "/.webapps/") || PublicModule(p) == InstalledModule(p) {
			t.Errorf("%s isn't a module of a page at a public address too, or of an installed app's page alone", p)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, p, nil))
		if file == "qr.js" {
			if w.Code != http.StatusNotFound {
				t.Errorf("%s without its file: %d", p, w.Code)
			}
			continue
		}
		h := w.Header()
		if w.Code != 200 || !strings.Contains(w.Body.String(), file) || h.Get("Content-Type") != "text/javascript; charset=utf-8" ||
			h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Cache-Control") != "no-cache" {
			t.Errorf("%s: %d %v %q", p, w.Code, h, w.Body)
		}
		w = httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodPost, p, nil))
		if w.Code != http.StatusMethodNotAllowed {
			t.Errorf("POST %s: %d", p, w.Code)
		}
	}
}
