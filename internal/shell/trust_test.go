package shell

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/matapao/ytre/internal/web"
)

// A device that comes directly over HTTPS is shown how to trust this
// computer's certificate until an app's address answers it, and its form
// after that. No other device is asked to, and a wrong code tells nothing.
func TestPairingWaitsForTrust(t *testing.T) {
	d := newDirect(t)
	if res, _ := d.do("PUT", "/shell/remote/direct", `{"on":true}`, nil); res.StatusCode != 204 {
		t.Fatalf("direct on: %d", res.StatusCode)
	}
	rm := d.s.remote
	page := func(code string, via deviceRoute) string {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, web.Pair+"?code="+code, nil)
		r.Host = strings.TrimPrefix(strings.TrimPrefix(via.origin, "https://"), "http://")
		rm.pair(w, r, via)
		if w.Code != 200 || !strings.Contains(w.Body.String(), "<form") {
			t.Fatalf("the page to pair: %d %s", w.Code, w.Body)
		}
		return w.Body.String()
	}
	direct := deviceRoute{origin: "https://127.0.0.1:4721", direct: true}
	const steps = `id="untrusted" hidden`

	demo := scope{Apps: []string{"demo"}}
	got := page(rm.newCode(demo).code, direct)
	probe := rm.appOrigin("demo", "127.0.0.1:4721", direct) + web.Launch
	if !strings.Contains(got, steps) || !strings.Contains(got, `fetch("`+probe+`"`) || !strings.Contains(got, "trusted && false") {
		t.Fatalf("no steps, or not asking %s: %s", probe, got)
	}
	// One approved as it was made is sent by the page, once that is trusted.
	ready := demo
	ready.Approved, ready.Label = true, "Screen"
	if got := page(rm.newCode(ready).code, direct); !strings.Contains(got, steps) || !strings.Contains(got, "trusted && true") {
		t.Fatalf("a code approved as it was made: %s", got)
	}

	rm.newCode(demo)
	for name, got := range map[string]string{
		"a wrong code":  page("AAAAAAAA", direct),
		"over old HTTP": page(rm.newCode(demo).code, deviceRoute{origin: "http://127.0.0.1:4721", direct: true}),
		"through a hub": page(rm.newCode(demo).code, deviceRoute{origin: "https://home.example.test"}),
	} {
		if strings.Contains(got, steps) || strings.Contains(got, "fetch(") {
			t.Errorf("%s: asked to trust a certificate: %s", name, got)
		}
	}
}
