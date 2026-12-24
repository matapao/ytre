package shell

import (
	_ "embed"
	"net/http"
	"strings"
	"time"

	"github.com/matapao/ytre/internal/identity"
	"github.com/matapao/ytre/internal/web"
)

//go:embed llms.txt
var llms string

// appAPI says what a web app consists of, the rules its pages run under and the interfaces they can use. It is one
// text, for a person or a system that makes one: at /llms.txt, and from the tool app_api.
var appAPI = identity.Say(llms)

func serveLLMs(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Type", "text/plain; charset=utf-8")
	web.NoSniff(h)
	web.Text(h)
	h.Set("Cache-Control", "no-cache")
	http.ServeContent(w, r, "", time.Time{}, strings.NewReader(appAPI))
}
