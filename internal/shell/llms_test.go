package shell

import (
	"strings"
	"testing"

	"github.com/matapao/ytre/internal/identity"
)

// What a web app can use is one text for whoever makes one. A home serves it, and an app's own name doesn't.
func TestLLMs(t *testing.T) {
	r := newRemote(t)
	st, text, h := r.fetch("GET", homeName, "/llms.txt")
	if st != 200 || h.Get("Content-Type") != "text/plain; charset=utf-8" || h.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("/llms.txt: %d %v", st, h)
	}
	if text != appAPI || strings.Contains(text, "{product") || !strings.HasPrefix(text, "# Web apps for "+identity.This.Name+"\n") {
		t.Errorf("/llms.txt isn't what app_api says: %.80s", text)
	}
	for _, not := range [][2]string{{homeName, "/llms"}, {homeName, "/llms/"}, {homeName, "/llms.go"}, {pubName, "/llms.txt"}} {
		if st, _, _ := r.fetch("GET", not[0], not[1]); st != 404 {
			t.Errorf("%s%s: %d", not[0], not[1], st)
		}
	}
	if st, _, _ := r.fetch("POST", homeName, "/llms.txt"); st != 405 {
		t.Errorf("POST: %d", st)
	}
}
