package shell

import (
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
)

// again has the shell go to a hub that refused it again at once.
func (rm *remote) again() {
	rm.switching.Lock()
	defer rm.switching.Unlock()
	rm.disconnect()
	rm.hubAgain = time.Millisecond
}

// A shell the hub refuses doesn't say it is connected, and is once it is let in.
func TestHubRefusesForAWhile(t *testing.T) {
	h := newOperatorHub(t)
	r := newRemoteOn(t, h, "h1testhost", RemoteConf{})
	rm := r.s.remote
	rm.again()
	conf, _ := rm.confNow()
	creds := conf.hubFile(rm.dir, "host.creds")
	mine, err := os.ReadFile(creds) //nolint:gosec // the test's own file
	checkHubOperation(t, err)
	// The hub takes the sign-in, but lets it take another host's streams alone.
	others, err := os.ReadFile(h.hostCreds(t, "h2testhost"))
	checkHubOperation(t, err)
	checkHubOperation(t, os.WriteFile(creds, others, 0o600)) //nolint:gosec // the test's own file
	if res, _ := r.do("PUT", "/shell/remote", `{"on":true}`, nil); res.StatusCode != 204 {
		t.Fatalf("on: %d", res.StatusCode)
	}
	if v, _ := r.s.remoteView(); v["on"] != true || v["connected"] != false {
		t.Fatalf("refused, it says on: %v, connected: %v", v["on"], v["connected"])
	}
	person := stream(t, http.DefaultClient, r.base+"/shell/remote/events", map[string]string{"Authorization": "Bearer " + r.token})
	until(t, person, `"connected":false`)
	checkHubOperation(t, os.WriteFile(creds, mine, 0o600)) //nolint:gosec // the test's own file
	until(t, person, `"connected":true`)
	if st, _, _ := r.at(pubName, "GET", "/apps/other/", "", nil); st != 200 {
		t.Fatalf("let in, an app answers %d", st)
	}
}

// A client that was closed for good is replaced, and the other road stays.
func TestClosedClientIsReplaced(t *testing.T) {
	r := newRemoteControl(t)
	rm := r.s.remote
	rm.again()
	if res, _ := r.do("PUT", "/shell/remote", `{"on":true}`, nil); res.StatusCode != 204 {
		t.Fatalf("on: %d", res.StatusCode)
	}
	at := func(i int) (nc *nats.Conn, connected bool, ring <-chan struct{}) {
		rm.mu.Lock()
		defer rm.mu.Unlock()
		return rm.hub[i], rm.atHubLocked(), rm.ring
	}
	for closed, other := range []int{1, 0} {
		before, _, _ := at(closed)
		stays, _, _ := at(other)
		before.Close()
		for {
			now, connected, ring := at(closed)
			if connected && now != before {
				break
			}
			select {
			case <-ring:
			case <-time.After(5 * time.Second):
				t.Fatalf("road %d is not at the hub again", closed)
			}
		}
		if now, _, _ := at(other); now != stays {
			t.Errorf("road %d went with road %d", other, closed)
		}
	}
	if st, _, _ := r.at(pubName, "GET", "/apps/other/", "", nil); st != 200 {
		t.Fatalf("back, an app answers %d", st)
	}
}
