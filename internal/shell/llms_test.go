package shell

import (
	"strings"
	"testing"

	"github.com/matapao/ytre/internal/identity"
)

// The guide is one text with every file it tells to copy, whole, and each is alone too. Only a home serves them.
func TestLLMs(t *testing.T) {
	r := newRemote(t)
	st, guide, h := r.fetch("GET", homeName, "/llms.txt")
	if st != 200 || h.Get("Content-Type") != "text/plain; charset=utf-8" || h.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("the guide: %d %v", st, h)
	}
	if strings.Contains(guide, "@NAME@") || !strings.HasPrefix(guide, "# Build a web app for "+identity.This.Name+",") {
		t.Errorf("the guide doesn't say what the shell is called: %.80s", guide)
	}
	for _, part := range llmsParts {
		st, body, h := r.fetch("GET", homeName, "/llms/"+part.file)
		if st != 200 || h.Get("Content-Type") != "text/plain; charset=utf-8" {
			t.Errorf("%s: %d %v", part.file, st, h)
		}
		if !strings.HasSuffix(body, "\n") || strings.Contains(body, "~~~~") || !strings.Contains(guide, "~~~~"+part.lang+"\n"+body+"~~~~\n") {
			t.Errorf("%s isn't whole in the guide", part.file)
		}
	}
	for _, not := range [][2]string{{homeName, "/llms"}, {homeName, "/llms/"}, {homeName, "/llms/guide.txt"}, {pubName, "/llms.txt"}, {pubName, "/llms/webapps.js"}} {
		if st, _, _ := r.fetch("GET", not[0], not[1]); st != 404 {
			t.Errorf("%s%s: %d", not[0], not[1], st)
		}
	}
	if st, _, _ := r.fetch("POST", homeName, "/llms.txt"); st != 405 {
		t.Errorf("POST: %d", st)
	}
}
