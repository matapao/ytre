package channel

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os/exec"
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
	// devices, interrupted reply, empty reply and one canceled stream. The
	// current client has one more, after a first POST that nobody answered.
	want := int64(33)
	if client == "./client.js" {
		want++
	}
	if got := calls.Load(); got != want {
		t.Fatalf("got %d dispatches, want %d", got, want)
	}
}

func TestChallengeLifetime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var s Server
		b := digest{1}
		x := &exchange{binding: b}
		id := digest{2}
		if !s.remember(id, x) || s.remember(id, x) || s.take(id, digest{}) != nil {
			t.Fatal("duplicate or different endpoint")
		}
		if s.take(id, b) != x || s.take(id, b) != nil {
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
		if len(s.waiting) != 0 || s.take(id, b) != nil {
			t.Fatal("expired key remained usable")
		}
	})
}

func TestRejectEnvelope(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	client, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var s Server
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
	} {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/channel", bytes.NewReader(append([]byte{1}, client.PublicKey().Bytes()...)))
			req.Header.Set("Origin", "https://page.test")
			req.Header.Set("Content-Type", "application/octet-stream")
			change(req)
			w := httptest.NewRecorder()
			s.Serve(w, req, key, nil)
			if w.Code != http.StatusBadRequest || w.Body.Len() > 0 || len(s.waiting) != 0 {
				t.Fatal("accepted invalid handshake")
			}
		})
	}
	// Full: 128 exchanges, or 128 MiB read at once.
	for name, full := range map[string]func(){
		"exchanges": func() { s.active = maxActive },
		"read":      func() { s.active, s.buffered = 0, maxBytes },
	} {
		full()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/channel", bytes.NewReader(append([]byte{1}, client.PublicKey().Bytes()...)))
		req.Header.Set("Origin", "https://page.test")
		req.Header.Set("Content-Type", "application/octet-stream")
		w := httptest.NewRecorder()
		s.Serve(w, req, key, nil)
		if w.Code != http.StatusBadRequest || len(s.waiting) != 0 {
			t.Fatalf("%s: accepted past the bound", name)
		}
	}
}

// A reply is at most 1 GiB, in at most 2^20 records.
func TestReplyBound(t *testing.T) {
	for _, r := range []*reply{{total: maxReply}, {count: maxRecords}} {
		if err := r.record([]byte{1}); err == nil || !r.closed {
			t.Fatalf("%+v: a record past the bound", r)
		}
	}
}
