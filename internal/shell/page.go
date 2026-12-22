package shell

import (
	"bytes"
	"net/http"
	"strings"
	"time"

	"github.com/matapao/ytre/internal/identity"
	"github.com/matapao/ytre/internal/web"
)

// namedPages are the page's files that say what the shell is called: each
// @NAME@, @PROGRAM@, @SITE@, @PRIVACY@ and @TERMS@ in them is the distribution's. By their path in the page.
var namedPages = func() map[string][]byte {
	fill := strings.NewReplacer("@NAME@", identity.This.Name, "@PROGRAM@", identity.This.Program, "@SITE@", identity.This.Site, "@PRIVACY@", identity.This.Privacy, "@TERMS@", identity.This.Terms)
	pages := map[string][]byte{}
	for _, file := range []string{"index.html", "kept.html", "license.html", "manifest.json", "setup.html"} {
		b, err := pageFiles.ReadFile("page/" + file)
		if err != nil {
			panic(err)
		}
		pages[file] = []byte(fill.Replace(string(b)))
	}
	return pages
}()

// servePage serves the page's files under prefix, and index.html at prefix itself.
func servePage(prefix string, files http.Handler) http.Handler {
	files = http.StripPrefix(strings.TrimSuffix(prefix, "/"), files)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		web.Unframed(w.Header())
		file := strings.TrimPrefix(r.URL.Path, prefix)
		switch file {
		case "":
			file = "index.html"
		case "index.html":
			file = "" // the file server leads to the folder, which is where it is
		}
		if b, ok := namedPages[file]; ok {
			http.ServeContent(w, r, file, time.Time{}, bytes.NewReader(b))
			return
		}
		files.ServeHTTP(w, r)
	})
}
