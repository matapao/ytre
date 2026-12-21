// Package stream carries a page's messages as one streamed response and
// ordered POSTs, for a page whose worker encrypts its fetches and so can't
// open a WebSocket. A Conn reads and writes as a WebSocket does, so what
// serves pages has one code path for both.
//
// The response starts with a random capability. Every POST carries it and
// the next batch number, then one or more frames. A frame is a kind byte, a
// big-endian uint32 size and that many bytes, in both directions. Neither the
// capability nor anything else that admits a stream goes in a URL.
package stream

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// Frame kinds. Text and binary are a WebSocket's.
const (
	kindOpen  = 0
	kindClose = 3
	kindPing  = 4
)

const (
	maxBatch  = 8 << 20
	maxFrames = 128
)

// The times a page's connection lives by, either way it comes: a ping this
// often, and a reader that stopped reading goes after WriteWait.
const (
	KeepAlive = 25 * time.Second
	WriteWait = 10 * time.Second
)

// Socket is a page's connection: a WebSocket, or a Conn.
type Socket interface {
	Read(context.Context) (websocket.MessageType, []byte, error)
	Write(context.Context, websocket.MessageType, []byte) error
	Ping(context.Context) error
	Close(websocket.StatusCode, string) error
	CloseNow() error
}

// ErrClosed is a stream that ended.
var ErrClosed = errors.New("stream closed")

type frame struct {
	typ websocket.MessageType
	b   []byte
}

// Set is the open streams of one server, by capability.
type Set struct {
	MaxFrame int // the largest frame either way
	mu       sync.Mutex
	conns    map[[16]byte]*Conn
}

// Conn is one page's stream.
type Conn struct {
	set     *Set
	key     [16]byte
	binding string
	w       http.ResponseWriter
	gone    <-chan struct{} // the response's request ended
	in      chan []frame
	batch   []frame // only Read touches it
	post    sync.Mutex
	next    uint32
	wmu     sync.Mutex
	missed  int // guarded by wmu
	done    chan struct{}
	once    sync.Once
}

// Accept answers a GET that opens a stream bound to binding, which says
// whose it is: the device, the app and the page the server checked. Anything
// else is answered not found.
func (s *Set) Accept(w http.ResponseWriter, r *http.Request, binding string) (*Conn, bool) {
	if r.Method != http.MethodGet || r.Header.Get("Accept") != "application/octet-stream" ||
		binding == "" || r.URL.RawQuery != "" || r.URL.ForceQuery {
		http.NotFound(w, r)
		return nil, false
	}
	c := &Conn{set: s, binding: binding, w: w, gone: r.Context().Done(), in: make(chan []frame), done: make(chan struct{})}
	_, _ = rand.Read(c.key[:])
	s.mu.Lock()
	if s.conns == nil {
		s.conns = map[[16]byte]*Conn{}
	}
	s.conns[c.key] = c
	s.mu.Unlock()
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	if err := c.write(kindOpen, c.key[:]); err != nil {
		_ = c.CloseNow()
		return nil, false
	}
	return c, true
}

// Post takes a POST of frames for a stream bound to binding, while current
// says the stream may still be used.
func (s *Set) Post(w http.ResponseWriter, r *http.Request, binding string, current func() bool) {
	if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/octet-stream" ||
		binding == "" || r.URL.RawQuery != "" || r.URL.ForceQuery {
		http.NotFound(w, r)
		return
	}
	var head [20]byte
	if _, err := io.ReadFull(r.Body, head[:]); err != nil {
		http.Error(w, "missing stream", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	c := s.conns[[16]byte(head[:16])]
	s.mu.Unlock()
	if c == nil || subtle.ConstantTimeCompare([]byte(c.binding), []byte(binding)) != 1 || current != nil && !current() {
		http.NotFound(w, r)
		return
	}
	if !c.post.TryLock() {
		w.WriteHeader(http.StatusConflict)
		return
	}
	defer c.post.Unlock()
	if c.next != binary.BigEndian.Uint32(head[16:]) || c.next == ^uint32(0) {
		w.WriteHeader(http.StatusConflict)
		return
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBatch))
	if err != nil {
		http.Error(w, "invalid batch", http.StatusBadRequest)
		return
	}
	batch := parseBatch(b, s.maxFrame())
	if batch == nil {
		http.Error(w, "invalid frames", http.StatusBadRequest)
		return
	}
	select {
	case <-r.Context().Done():
	case <-c.done:
		http.NotFound(w, r)
	case c.in <- batch:
		c.next++
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Set) maxFrame() int {
	if s.MaxFrame <= 0 {
		return 1 << 20
	}
	return s.MaxFrame
}

// parseBatch is the frames of a POST, or nil unless it is a whole batch of
// text, binary and empty ping frames, each at most most bytes.
func parseBatch(b []byte, most int) []frame {
	var frames []frame
	for len(b) != 0 {
		if len(b) < 5 || len(frames) == maxFrames {
			return nil
		}
		typ, n := websocket.MessageType(b[0]), binary.BigEndian.Uint32(b[1:])
		valid := typ == websocket.MessageText || typ == websocket.MessageBinary || typ == kindPing && n == 0
		if !valid || int64(n) > int64(most) || int(n) > len(b)-5 {
			return nil
		}
		// What is read may outlive the request. Keep only its own bytes.
		frames = append(frames, frame{typ: typ, b: bytes.Clone(b[5 : 5+n])})
		b = b[5+n:]
	}
	return frames
}

// Read is the next text or binary message from the page.
func (c *Conn) Read(ctx context.Context) (websocket.MessageType, []byte, error) {
	for {
		for len(c.batch) > 0 {
			f := c.batch[0]
			c.batch = c.batch[1:]
			if f.typ != kindPing {
				return f.typ, f.b, nil
			}
		}
		select {
		case b := <-c.in:
			c.wmu.Lock()
			c.missed = 0
			c.wmu.Unlock()
			c.batch = b
		case <-c.done:
			return 0, nil, ErrClosed
		case <-c.gone:
			_ = c.CloseNow()
			return 0, nil, ErrClosed
		case <-ctx.Done():
			return 0, nil, ctx.Err()
		}
	}
}

// Write sends a message to the page.
func (c *Conn) Write(_ context.Context, typ websocket.MessageType, b []byte) error {
	if typ != websocket.MessageText && typ != websocket.MessageBinary {
		return errors.New("stream: text or binary only")
	}
	return c.write(byte(typ), b)
}

// Ping asks the page for a sign of life. A page that sent nothing since the
// two pings before it is gone.
func (c *Conn) Ping(context.Context) error {
	c.wmu.Lock()
	missed := c.missed
	c.missed++
	c.wmu.Unlock()
	if missed >= 2 {
		_ = c.CloseNow()
		return ErrClosed
	}
	return c.write(kindPing, nil)
}

// Close tells the page why the stream ends, and ends it.
func (c *Conn) Close(code websocket.StatusCode, reason string) error {
	if code >= 1000 && code < 5000 {
		_ = c.write(kindClose, append(binary.BigEndian.AppendUint16(nil, uint16(code)), reason...))
	}
	return c.CloseNow()
}

// CloseNow ends the stream. The handler that accepted it calls it before it
// returns, after which nothing writes to its response.
func (c *Conn) CloseNow() error {
	c.once.Do(func() {
		c.set.mu.Lock()
		delete(c.set.conns, c.key)
		c.set.mu.Unlock()
		c.wmu.Lock()
		close(c.done)
		_ = http.NewResponseController(c.w).SetWriteDeadline(time.Time{}) // the connection's next request has its own
		c.wmu.Unlock()
	})
	return nil
}

func (c *Conn) write(kind byte, b []byte) error {
	if len(b) > c.set.maxFrame()+2 { // a close frame's code
		return io.ErrShortBuffer
	}
	c.wmu.Lock()
	defer c.wmu.Unlock()
	select {
	case <-c.done:
		return ErrClosed
	default:
	}
	if err := writeFrame(c.w, kind, b); err != nil {
		go func() { _ = c.CloseNow() }()
		return err
	}
	return nil
}

// writeFrame writes one frame within WriteWait: as on a socket, a reader that
// stopped reading goes. Where a connection has no deadlines, its own end is
// the limit.
func writeFrame(w http.ResponseWriter, kind byte, b []byte) error {
	h := [5]byte{kind}
	binary.BigEndian.PutUint32(h[1:], uint32(len(b))) //nolint:gosec // G115: bounded by the largest frame, far below 4 GiB
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Now().Add(WriteWait))
	// Frames a script reads, sent as octet-stream with nosniff: never a page.
	// nosemgrep: go.lang.security.audit.xss.no-direct-write-to-responsewriter.no-direct-write-to-responsewriter
	if _, err := w.Write(h[:]); err != nil {
		return err
	}
	if len(b) > 0 {
		// nosemgrep: go.lang.security.audit.xss.no-direct-write-to-responsewriter.no-direct-write-to-responsewriter
		if _, err := w.Write(b); err != nil {
			return err
		}
	}
	return rc.Flush()
}
