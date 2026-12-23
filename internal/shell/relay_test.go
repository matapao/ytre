package shell

import (
	"bytes"
	"log"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nkeys"
)

// again has the shell go to a hub that refused it again at once.
func (rm *remote) again() {
	rm.switching.Lock()
	defer rm.switching.Unlock()
	rm.disconnect()
	rm.hubAgain = time.Millisecond
}

// lines hears each line of the log that has the words.
type lines struct {
	words string
	said  chan string
}

func (l lines) Write(b []byte) (int, error) {
	if bytes.Contains(b, []byte(l.words)) {
		l.said <- string(b)
	}
	return len(b), nil
}

func logged(t *testing.T, words string) <-chan string {
	t.Helper()
	before, out, flags := slog.Default(), log.Writer(), log.Flags()
	t.Cleanup(func() {
		slog.SetDefault(before)
		log.SetOutput(out)
		log.SetFlags(flags)
	})
	said := make(chan string, 1000)
	slog.SetDefault(slog.New(slog.NewTextHandler(lines{words, said}, nil)))
	return said
}

// A shell the hub refuses doesn't say it is connected, says once in the log
// why, and is connected once it is let in.
func TestHubRefusesForAWhile(t *testing.T) {
	for _, c := range []struct {
		name, why string
		more      uint64                                    // tries to wait for after the first
		refused   func(t *testing.T, h *operatorHub) string // its credentials' file
	}{
		{"the hub takes the sign-in, but lets it take another host's streams alone", "permissions violation", 3,
			func(t *testing.T, h *operatorHub) string { return h.hostCreds(t, "h2testhost") }},
		{"the hub refuses the sign-in", "authorization violation", 0, func(t *testing.T, _ *operatorHub) string {
			account, _ := hubKey(t, nkeys.CreateAccount)
			return (&operatorHub{account: account}).hostCreds(t, "h1testhost")
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			said := logged(t, "relay: the hub")
			h := newOperatorHub(t)
			r := newRemoteOn(t, h, "h1testhost", RemoteConf{})
			rm := r.s.remote
			rm.again()
			conf, _ := rm.confNow()
			creds := conf.hubFile(rm.dir, "host.creds")
			mine, err := os.ReadFile(creds) //nolint:gosec // the test's own file
			checkHubOperation(t, err)
			others, err := os.ReadFile(c.refused(t, h))
			checkHubOperation(t, err)
			checkHubOperation(t, os.WriteFile(creds, others, 0o600)) //nolint:gosec // the test's own file
			if res, _ := r.do("PUT", "/shell/remote", `{"on":true}`, nil); res.StatusCode != 204 {
				t.Fatalf("on: %d", res.StatusCode)
			}
			if v, _ := r.s.remoteView(); v["on"] != true || v["connected"] != false {
				t.Fatalf("refused, it says on: %v, connected: %v", v["on"], v["connected"])
			}
			select {
			case line := <-said:
				if !strings.Contains(strings.ToLower(line), c.why) {
					t.Errorf("the log says %s", line)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("the log doesn't say why")
			}
			tries := func() uint64 {
				v, err := h.server.Varz(nil)
				checkHubOperation(t, err)
				return v.TotalConnections
			}
			for enough, end := tries()+c.more, time.After(10*time.Second); tries() < enough; {
				select {
				case <-time.After(time.Millisecond):
				case <-end:
					t.Fatal("it isn't tried again")
				}
			}
			person := stream(t, http.DefaultClient, r.base+"/shell/remote/events", map[string]string{"Authorization": "Bearer " + r.token})
			until(t, person, `"connected":false`)
			checkHubOperation(t, os.WriteFile(creds, mine, 0o600)) //nolint:gosec // the test's own file
			until(t, person, `"connected":true`)
			if st, _, _ := r.at(pubName, "GET", "/apps/other/", "", nil); st != 200 {
				t.Fatalf("let in, an app answers %d", st)
			}
			select {
			case line := <-said:
				t.Errorf("tried again, the log says it again: %s", line)
			default:
			}
		})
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
