package shell

import (
	"io"
	"net/http"
	"sync"

	"github.com/matapao/ytre/internal/jsonutil"
)

// Read exactly one bounded object before acquiring any write locks. A failed
// Decode may have populated part of dst. Never act on that partial request.
func readObject(w http.ResponseWriter, r *http.Request, limit int64, dst any) bool {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil || jsonutil.DecodeObject(raw, dst) != nil {
		writeJSON(w, 400, map[string]any{"error": "expected one JSON object within the size limit"})
		return false
	}
	return true
}

// Recheck the forwarding device after reading the change, before publishing
// it, and that a page has room on the disk for the n bytes it wants kept.
func (s *shell) mayWrite(w http.ResponseWriter, r *http.Request, n int64) bool {
	if !s.deviceCurrent(r, callerOf(r)) {
		http.NotFound(w, r)
		return false
	}
	if n <= 0 {
		return true
	}
	if err := s.roomFor(r)(uint64(n)); err != nil {
		writeJSON(w, 500, map[string]any{"error": err.Error()})
		return false
	}
	return true
}

// locked is what change answers, made with mu held.
func locked(mu sync.Locker, change func() (int, any)) (int, any) {
	mu.Lock()
	defer mu.Unlock()
	return change()
}

// Finish the change before writing to a potentially slow reader. Return errors
// as JSON, existing plain HTTP errors as strings, and no content as nil.
func lockedReply(w http.ResponseWriter, mu sync.Locker, change func() (int, any)) {
	code, result := locked(mu, change)
	switch v := result.(type) {
	case nil:
		w.WriteHeader(code)
	case string:
		http.Error(w, v, code)
	case error:
		writeJSON(w, code, map[string]any{"error": v.Error()})
	default:
		writeJSON(w, code, v)
	}
}
