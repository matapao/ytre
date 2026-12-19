package shell

import (
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// stuck is a connection whose reader stopped: it takes what fits, and then a
// write ends at its deadline. Without one it never would.
type stuck struct {
	*httptest.ResponseRecorder
	fits     int
	deadline time.Time
}

func (s *stuck) SetWriteDeadline(t time.Time) error {
	s.deadline = t
	return nil
}

func (s *stuck) Write(b []byte) (int, error) {
	if s.deadline.IsZero() {
		panic("a write without a deadline")
	}
	if s.fits--; s.fits < 0 {
		return 0, os.ErrDeadlineExceeded
	}
	return s.ResponseRecorder.Write(b)
}

func TestEventStreamEnds(t *testing.T) {
	get := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)

	// What changes is sent as it changes, until a write fails. Through the wrapper devices get, too.
	ring := make(chan struct{})
	close(ring)
	w := &stuck{ResponseRecorder: httptest.NewRecorder(), fits: 3}
	events(noStore{w}, get, func() (string, <-chan struct{}, bool) { return "1", ring, false })
	if got := w.Body.String(); got != strings.Repeat("data: 1\n\n", 3) || !w.Flushed || !w.deadline.IsZero() {
		t.Fatalf("a reader that stopped: %q, flushed %v, its deadline left at %v", got, w.Flushed, w.deadline)
	}

	// A turn that stops with its page is stopped when the page stops reading, and another goes on.
	for _, stops := range []bool{true, false} {
		cancelled := false
		tn := &turn{ID: "turn-1", spec: turnSpec{App: "a"}, cancel: func() { cancelled = true }, calls: map[string]chan funcAnswer{}}
		tn.cond = sync.NewCond(&tn.mu)
		tn.emit("text", map[string]any{"text": "hello"})
		w := &stuck{ResponseRecorder: httptest.NewRecorder()}
		(&turns{}).stream(w, get, tn, 0, stops)
		if cancelled != stops || !w.deadline.IsZero() {
			t.Fatalf("stops with its page %v: cancelled %v, its deadline left at %v", stops, cancelled, w.deadline)
		}
	}
}

// A time limit a handler sets reaches the connection through the encrypted
// channel, and a handler that sets none gets one for each record.
func TestWrappedResponseLimit(t *testing.T) {
	var limits []time.Duration
	var sent []int
	out := &wrappedResponse{header: make(http.Header),
		send:  func(b []byte) error { sent = append(sent, len(b)); return nil },
		limit: func(at time.Time) error { limits = append(limits, time.Until(at).Round(time.Minute)); return nil }}
	out.WriteHeader(200)
	if _, err := out.Write(make([]byte, 100<<10)); err != nil || len(sent) != 3 || sent[1] != 64<<10 || sent[2] != 36<<10 {
		t.Fatalf("records of %v: %v", sent, err)
	}
	if !slices.Equal(limits, []time.Duration{turnWait, turnWait, turnWait}) {
		t.Fatalf("without a limit of its own: %v", limits)
	}
	limits = nil
	c := http.NewResponseController(noStore{out}) // as a device's request is served
	if err := c.SetWriteDeadline(time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	_, _ = out.Write([]byte("x"))
	if err := c.SetWriteDeadline(time.Time{}); err != nil {
		t.Fatal(err)
	}
	_, _ = out.Write([]byte("x"))
	if !slices.Equal(limits, []time.Duration{time.Minute, turnWait, turnWait}) {
		t.Fatalf("with a limit of its own, then without: %v", limits)
	}
}
