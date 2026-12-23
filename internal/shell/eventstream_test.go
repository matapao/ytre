package shell

import (
	"net/http"
	"net/http/httptest"
	"os"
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
// channel.
func TestWrappedResponseLimit(t *testing.T) {
	var limit time.Time
	out := &wrappedResponse{limit: func(at time.Time) error { limit = at; return nil }}
	at := time.Now()
	if err := http.NewResponseController(noStore{out}).SetWriteDeadline(at); err != nil || limit != at {
		t.Fatal(limit, err)
	}
}
