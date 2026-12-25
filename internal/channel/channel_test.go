package channel

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

// The current worker's side, and that of devices paired before it.
func TestWebCrypto(t *testing.T) {
	for _, client := range []string{"./client.js", "./testdata/client-v1.js"} {
		t.Run(client, func(t *testing.T) { testClient(t, client) })
	}
}

func testClient(t *testing.T, client string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pin, err := key.PublicKey.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	var s Server
	var calls atomic.Int64
	canceled := make(chan struct{})
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.Serve(w, r, key, func(device, data []byte, send func([]byte) error) error {
			calls.Add(1)
			if string(data) == "empty" {
				return nil
			}
			if err := send(device); err != nil {
				return err
			}
			switch string(data) {
			case "abort":
				return errors.New("interrupted")
			case "wait":
				select {
				case <-r.Context().Done():
					close(canceled)
				case <-ctx.Done():
				}
				return r.Context().Err()
			}
			return send(data)
		})
	}))
	defer h.Close()
	cmd := exec.CommandContext(ctx, "node", "client.test.mjs", client) //nolint:gosec // G204: client is one of two file names in this test
	cmd.Stdin = bytes.NewBufferString(h.URL + "/channel\n" + hex.EncodeToString(pin))
	if output, err := cmd.CombinedOutput(); err != nil {
		cancel()
		t.Fatalf("WebCrypto: %v\n%s", err, output)
	}
	select {
	case <-canceled:
	case <-ctx.Done():
		t.Fatal("reader cancellation did not cancel the handler")
	}
	// 3 successful marker exchanges, 7 tampered replies, 20 concurrent
	// devices, interrupted reply, empty reply and one canceled stream.
	if got := calls.Load(); got != 33 {
		t.Fatalf("got %d dispatches", got)
	}
}

func TestChallengeLifetime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var s Server
		b := digest{1}
		x := &exchange{binding: b}
		id := digest{2}
		if !s.remember(id, x) || s.remember(id, x) || s.take(id, digest{}, soon) != nil {
			t.Fatal("duplicate or different endpoint")
		}
		if s.take(id, b, soon) != x || s.take(id, b, soon) != nil {
			t.Fatal("challenge must be consumed exactly once")
		}
		for i := range maxPending {
			if !s.remember(digest{byte(i >> 8), byte(i)}, x) {
				t.Fatal("could not reserve slot")
			}
		}
		if s.remember(digest{4}, x) {
			t.Fatal("pending limit")
		}
		<-time.After(lifetime)
		synctest.Wait()
		if len(s.waiting) != 0 || s.take(id, b, lifetime) != nil {
			t.Fatal("expired key remained usable")
		}
	})
}

// Its age counts too when the computer slept meanwhile, or its clock was set.
func TestChallengeClocks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var s Server
		x := &exchange{binding: digest{1}}
		for name, c := range map[string]struct {
			size         int64
			after        time.Duration
			slept, setTo time.Duration // which only one of the clocks saw
			taken        bool
		}{
			"small, in time":        {size: overhead2 + recordSize, after: soon - 1, taken: true},
			"small, late":           {size: overhead2 + recordSize, after: soon},
			"large, in time":        {size: overhead2 + recordSize + 1, after: lifetime - 1, taken: true},
			"large, late":           {size: overhead2 + recordSize + 1, after: lifetime},
			"asleep meanwhile":      {size: overhead, after: 1, slept: soon},
			"the clock set back":    {size: overhead, after: soon, setTo: -time.Hour},
			"set back, but in time": {size: overhead, after: 1, setTo: -time.Hour, taken: true},
		} {
			id := digest([]byte(name + string(make([]byte, 32)))[:32])
			if !s.remember(id, x) {
				t.Fatal(name, "not remembered")
			}
			waits := func() *pending { // its timer may end it at the same moment
				s.mu.Lock()
				defer s.mu.Unlock()
				return s.waiting[id]
			}
			p := waits()
			p.wall = p.wall.Add(-c.slept - c.setTo)
			time.Sleep(c.after)
			if got := s.take(id, x.binding, arrival(c.size)); (got == x) != c.taken || waits() != nil {
				t.Errorf("%s: taken %v", name, got == x)
			}
		}
	})
}

// What was held back on the way isn't done at a later moment, while a large
// request has the time it takes to send.
func TestLateRequest(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		size  int
		after time.Duration
		done  bool
	}{{10, 0, true}, {10, soon - 1, true}, {10, soon, false}, {recordSize * 2, soon, true}, {recordSize * 2, lifetime, false}} {
		synctest.Test(t, func(t *testing.T) {
			var s Server
			done := false
			ask := func(body []byte) *httptest.ResponseRecorder {
				w := httptest.NewRecorder()
				s.Serve(w, post(t, body, func() {}), key, func(_, data []byte, _ func([]byte) error) error {
					done = len(data) == c.size
					return nil
				})
				return w
			}
			page, err := ecdh.P256().GenerateKey(rand.Reader)
			if err != nil {
				t.Fatal(err)
			}
			point := page.PublicKey().Bytes()
			body := sealed(t, key, page, ask(append([]byte{1}, point...)).Body.Bytes(), make([]byte, c.size))
			time.Sleep(c.after)
			if w := ask(body); done != c.done || (w.Code == http.StatusOK) != c.done {
				t.Errorf("%d bytes after %v: done %v, %d", c.size, c.after, done, w.Code)
			}
			if done = false; ask(body).Code != http.StatusBadRequest || done {
				t.Error("the same request once more")
			}
		})
	}
}

// sealed is a page's second POST with data, to the challenge in answer.
func sealed(t *testing.T, key *ecdsa.PrivateKey, page *ecdh.PrivateKey, answer, data []byte) []byte {
	t.Helper()
	check := func(err error) {
		if t.Helper(); err != nil {
			t.Fatal(err)
		}
	}
	peer, err := ecdh.P256().NewPublicKey(answer[:pointSize])
	check(err)
	secret, err := page.ECDH(peer)
	check(err)
	bound, err := binding(version, key, "example.com", "/channel", "https://page.test")
	check(err)
	id := sha256.Sum256(slices.Concat(bound[:], page.PublicKey().Bytes(), answer[:pointSize]))
	var x exchange
	check(x.settle(secret, id))
	device, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	check(err)
	point, err := device.PublicKey.Bytes()
	check(err)
	hash := sha256.Sum256(data)
	proof := sha256.Sum256(slices.Concat([]byte(proofLabel), id[:], point, hash[:]))
	r, s, err := ecdsa.Sign(rand.Reader, device, proof[:])
	check(err)
	var sig [sigSize]byte
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return slices.Concat([]byte{2}, id[:], x.request.Seal(nil, nonce(0), slices.Concat(point, sig[:], data), id[:]))
}

// first is a page's first POST. It calls read whenever its body is read.
func first(t *testing.T, read func()) *http.Request {
	t.Helper()
	page, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return post(t, append([]byte{1}, page.PublicKey().Bytes()...), read)
}

// post is one POST of a page's with body.
func post(t *testing.T, body []byte, read func()) *http.Request {
	t.Helper()
	b := bytes.NewReader(body)
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/channel", b)
	r.Body = io.NopCloser(reader(func(p []byte) (int, error) { read(); return b.Read(p) }))
	r.Header.Set("Origin", "https://page.test")
	r.Header.Set("Content-Type", "application/octet-stream")
	return r
}

type reader func([]byte) (int, error)

func (f reader) Read(p []byte) (int, error) { return f(p) }

// Each is refused before any of its body is read.
func TestRejectEnvelope(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var s *Server
	for name, change := range map[string]func(*http.Request){
		"cookie":         func(r *http.Request) { r.Header.Add("Cookie", "a=b") },
		"bearer":         func(r *http.Request) { r.Header.Add("Authorization", "Bearer test") },
		"query":          func(r *http.Request) { r.URL.RawQuery = "x" },
		"get":            func(r *http.Request) { r.Method = "GET" },
		"no origin":      func(r *http.Request) { r.Header.Del("Origin") },
		"two origins":    func(r *http.Request) { r.Header.Add("Origin", "https://other.test") },
		"unknown length": func(r *http.Request) { r.ContentLength = -1 },
		"oversize":       func(r *http.Request) { r.ContentLength = maxRequest + overhead2 + 1 },
		"extra type":     func(r *http.Request) { r.Header.Add("Content-Type", "text/plain") },
		"exchanges":      func(*http.Request) { s.active = maxActive },
		"read at once":   func(*http.Request) { s.buffered = maxBytes },
	} {
		t.Run(name, func(t *testing.T) {
			s = new(Server)
			req := first(t, func() { t.Error("read") })
			change(req)
			w := httptest.NewRecorder()
			s.Serve(w, req, key, nil)
			if w.Code != http.StatusBadRequest || w.Body.Len() > 0 || len(s.waiting) != 0 {
				t.Fatal("accepted invalid handshake")
			}
		})
	}
}

// arriving is an answer whose request has until then to arrive.
type arriving struct {
	*httptest.ResponseRecorder
	until time.Time
}

func (a *arriving) SetReadDeadline(t time.Time) error {
	a.until = t
	return nil
}

func TestArrival(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		w := &arriving{ResponseRecorder: httptest.NewRecorder()}
		new(Server).Serve(w, first(t, func() {
			if left := time.Until(w.until); left != soon {
				t.Errorf("a request has %v to arrive", left)
			}
		}), key, nil)
		if w.Code != http.StatusOK || w.Body.Len() == 0 || !w.until.IsZero() {
			t.Errorf("%d, and the request still has until %v", w.Code, w.until)
		}
	})
}

// A reply is at most 1 GiB, in at most 2^20 records.
func TestReplyBound(t *testing.T) {
	for _, r := range []*reply{{total: maxReply}, {count: maxRecords}} {
		if err := r.record([]byte{1}); err == nil || !r.closed {
			t.Fatalf("%+v: a record past the bound", r)
		}
	}
}
