package shell

import (
	"errors"
	"net/http"
	"time"
)

// A reader that stopped reading ends its stream of server-sent events, once
// what waits for it fills the connection: a device whose gateway vanished
// can't say that it went. A turn's reader gets longer, since a phone that
// sleeps for a while takes up the same turn again.
const (
	eventWait = 30 * time.Second
	turnWait  = 10 * time.Minute
)

// eventStream writes server-sent events, each write within the same time.
type eventStream struct {
	w      http.ResponseWriter
	within time.Duration
}

func openEventStream(w http.ResponseWriter, within time.Duration) eventStream {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(200)
	return eventStream{w, within}
}

// Write gives the reader the time again for each write.
func (s eventStream) Write(b []byte) (int, error) {
	s.limit()
	return s.w.Write(b)
}

// flush passes on what was written.
func (s eventStream) flush() error {
	s.limit()
	if err := http.NewResponseController(s.w).Flush(); !errors.Is(err, http.ErrNotSupported) {
		return err
	}
	return nil
}

// limit does nothing where a connection has no deadlines: its own end is then the limit.
func (s eventStream) limit() {
	_ = http.NewResponseController(s.w).SetWriteDeadline(time.Now().Add(s.within))
}

// end leaves the connection as it was, for its next request.
func (s eventStream) end() { _ = http.NewResponseController(s.w).SetWriteDeadline(time.Time{}) }
