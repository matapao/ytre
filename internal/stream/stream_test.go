package stream

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func record(kind byte, body []byte) []byte {
	return append(binary.BigEndian.AppendUint32([]byte{kind}, uint32(len(body))), body...) //nolint:gosec // G115: test frames are small
}

func TestMalformed(t *testing.T) {
	for _, b := range [][]byte{
		nil, {1}, {1, 0, 0, 0, 1}, {0, 0, 0, 0, 0}, {3, 0, 0, 0, 0}, {4, 0, 0, 0, 1, 1},
		{2, 255, 255, 255, 255}, bytes.Repeat([]byte{4, 0, 0, 0, 0}, maxFrames+1),
	} {
		if parseBatch(b, 1<<20) != nil {
			t.Errorf("accepted malformed batch of length %d", len(b))
		}
	}
	var s Set
	for _, req := range []*http.Request{
		httptest.NewRequestWithContext(t.Context(), "GET", "/", nil),
		httptest.NewRequestWithContext(t.Context(), "HEAD", "/", nil),
		httptest.NewRequestWithContext(t.Context(), "POST", "/", strings.NewReader("unframed")),
		httptest.NewRequestWithContext(t.Context(), "POST", "/?key=x", nil),
	} {
		w := httptest.NewRecorder()
		if req.Method == "POST" {
			s.Post(w, req, "device", nil)
		} else if _, ok := s.Accept(w, req, "device"); ok {
			t.Fatal("accepted")
		}
		if w.Code != 404 {
			t.Fatalf("unexpected request: %d", w.Code)
		}
	}
}

func FuzzBatch(f *testing.F) {
	f.Add([]byte{4, 0, 0, 0, 0, 1, 0, 0, 0, 2, '{', '}', 2, 0, 0, 0, 3, 1, 2, 3})
	f.Add([]byte{2, 255, 255, 255, 255})
	f.Fuzz(func(t *testing.T, input []byte) {
		frames := parseBatch(input, 1<<20)
		if frames == nil {
			return
		}
		if len(frames) == 0 || len(frames) > maxFrames {
			t.Fatal("invalid batch size")
		}
		var encoded []byte
		for _, frame := range frames {
			kind := input[len(encoded)]
			if frame.typ != websocket.MessageType(kind) {
				t.Fatal("unexpected frame type")
			}
			encoded = append(encoded, record(kind, frame.b)...)
		}
		if !bytes.Equal(encoded, input) {
			t.Fatal("ambiguous framing")
		}
	})
}

// stuck is a connection whose reader stopped: a write ends at its deadline, and
// without one it never would.
type stuck struct {
	http.ResponseWriter
	deadline time.Time
	cleared  bool
}

func (s *stuck) SetWriteDeadline(t time.Time) error {
	s.deadline, s.cleared = t, t.IsZero()
	return nil
}

func (s *stuck) Write([]byte) (int, error) {
	if s.deadline.IsZero() {
		panic("a write without a deadline")
	}
	return 0, os.ErrDeadlineExceeded
}

func TestDeadline(t *testing.T) {
	w := &stuck{ResponseWriter: httptest.NewRecorder()}
	if err := writeFrame(w, kindPing, nil); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("a stuck reader: %v", err)
	}
	if left := time.Until(w.deadline); left <= 0 || left > WriteWait {
		t.Fatalf("its deadline is in %v", left)
	}
	var s Set
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	req.Header.Set("Accept", "application/octet-stream")
	if _, ok := s.Accept(w, req, "device"); ok {
		t.Fatal("a stream that can't be written opened")
	}
	if !w.cleared {
		t.Fatal("the stream left its deadline on the connection")
	}
}

// Messages arrive in order across batches, a POST for another binding or out
// of turn is refused, a frame is at most what the server sets, and a page
// silent for two pings is gone.
func TestConn(t *testing.T) {
	s := Set{MaxFrame: 16}
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	req.Header.Set("Accept", "application/octet-stream")
	c, ok := s.Accept(rec, req, "device")
	if !ok {
		t.Fatal("not opened")
	}
	key := rec.Body.Bytes()[5:21]
	post := func(n uint32, binding string, body []byte, want int) {
		t.Helper()
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		if want != 204 {
			cancel() // what is refused waits for no reader
		}
		b := append(binary.BigEndian.AppendUint32(bytes.Clone(key), n), body...)
		r := httptest.NewRequestWithContext(ctx, "POST", "/", bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/octet-stream")
		w := httptest.NewRecorder()
		done := make(chan struct{})
		go func() {
			s.Post(w, r, binding, nil)
			close(done)
		}()
		if want == 204 {
			typ, got, err := c.Read(t.Context())
			if err != nil || typ != websocket.MessageText || string(got) != "hi" {
				t.Fatalf("read %v %q %v", typ, got, err)
			}
		}
		<-done
		if w.Code != want {
			t.Fatalf("post %d: %d, want %d", n, w.Code, want)
		}
	}
	msg := record(1, []byte("hi"))
	post(0, "other", msg, 404)
	post(1, "device", msg, 409)
	post(0, "device", append(record(4, nil), msg...), 204)
	post(1, "device", msg, 204)
	post(2, "device", record(2, make([]byte, 17)), 400)
	if err := c.Write(t.Context(), websocket.MessageBinary, []byte{1, 2}); err != nil {
		t.Fatal(err)
	}
	if err := c.Write(t.Context(), websocket.MessageBinary, make([]byte, 19)); !errors.Is(err, io.ErrShortBuffer) {
		t.Fatalf("wrote a frame over the largest: %v", err)
	}
	for range 2 {
		if err := c.Ping(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.Ping(t.Context()); !errors.Is(err, ErrClosed) {
		t.Fatalf("a silent page stayed: %v", err)
	}
	if _, _, err := c.Read(t.Context()); !errors.Is(err, ErrClosed) {
		t.Fatal("read after the end")
	}
	post(2, "device", msg, 404)
}
