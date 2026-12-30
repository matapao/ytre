package shell

import (
	_ "embed"
	"net/http"
	"strings"
	"time"

	"github.com/matapao/ytre/internal/identity"
	"github.com/matapao/ytre/internal/web"
)

// The reference for whoever makes a web app, a person or a system: what an app consists of, what its pages can and can't
// do and the interfaces they have. It is text that is served, and nothing here calls a model. appText has what most apps
// use, with the module app.js, dataText QR codes and saved data without that module, and workText the interfaces for
// tools, agent runtimes and services.
var (
	//go:embed llms.txt
	appText string
	//go:embed llms-data.txt
	dataText string
	//go:embed llms-work.txt
	workText string
)

// appAPI, dataAPI and workAPI are the texts as they are given, each at its address and from the tool app_api.
var appAPI, dataAPI, workAPI = reference(appText), reference(dataText), reference(workText)

// reference is a text with this build's name in it, and the distribution's site for each {site}: the text is also read
// away from where it was served, where only a whole address leads anywhere.
func reference(text string) string {
	site := ""
	if identity.This.Site != "" {
		site = "https://" + identity.This.Site
	}
	return strings.ReplaceAll(identity.Say(text), "{site}", site)
}

func serveReference(text string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Type", "text/plain; charset=utf-8")
		web.NoSniff(h)
		web.Text(h)
		h.Set("Cache-Control", "no-cache")
		http.ServeContent(w, r, "", time.Time{}, strings.NewReader(text))
	}
}
