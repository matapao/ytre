package shell

import (
	"bytes"
	"embed"
	"net/http"
	"strings"
	"time"

	"github.com/matapao/ytre/internal/identity"
	"github.com/matapao/ytre/internal/web"
)

//go:embed llms
var llmsFiles embed.FS

// llmsParts are the files an app copies from the guide, in its order: what each is written in, and what it is for.
var llmsParts = [...]struct{ file, lang, about string }{
	{"webapps.js", "js", "The features. It goes into the app."},
	{"controls.html", "html", "The phone's page. It goes into the app beside `index.html`, when a phone steers it."},
	{"webapps.py", "python", "Checks, serves and packs. It is not part of the app."},
}

// llmsTexts are /llms.txt, the guide to building a web app or moving one here with the files it copies whole in it,
// and each of those files alone. All are text, for a person or a system that reads one address and nothing more.
var llmsTexts = func() map[string][]byte {
	read := func(file string) string {
		b, err := llmsFiles.ReadFile("llms/" + file)
		if err != nil {
			panic(err)
		}
		return string(b)
	}
	texts := map[string][]byte{}
	guide := strings.ReplaceAll(read("guide.txt"), "@NAME@", identity.This.Name)
	for _, part := range llmsParts {
		body := read(part.file)
		texts["/llms/"+part.file] = []byte(body)
		guide += "\n### " + part.file + "\n\n" + part.about + "\n\n~~~~" + part.lang + "\n" + body + "~~~~\n"
	}
	texts["/llms.txt"] = []byte(guide)
	return texts
}()

func serveLLMs(w http.ResponseWriter, r *http.Request) {
	b, ok := llmsTexts[r.URL.Path]
	if !ok {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/plain; charset=utf-8")
	web.NoSniff(h)
	web.Text(h)
	h.Set("Cache-Control", "no-cache")
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(b))
}
