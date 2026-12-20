package shell

// Operations: what an app's pages serve and call (internal/operations), on
// one connection a page opens at /.webapps/operations on its app's origin,
// here or on a device. Calls go through a broker inside the program (indre
// x/call), each page's connection with its app's grant, and every change to
// an app's document or folders is published to the pages that follow it.

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/coder/websocket"
	"github.com/matapao/indre/x/local"

	"github.com/matapao/ytre/internal/operations"
	pagestream "github.com/matapao/ytre/internal/stream"
)

const (
	operationsPath   = "/.webapps/operations"    // a page's connection
	operationsModule = "/.webapps/operations.js" // its client
)

// livePath is a connection a page keeps open: the shell never holds an
// app's lease while it lasts.
func livePath(p string) bool { return p == roomsPath || p == wiresPath || p == operationsPath }

// pageTokenKey is the token a page on a device has, which serveApp found:
// the page's first message carries it in place of the app's own.
type pageTokenKey struct{}

// openOperations starts indre's local broker, with no roads, and what
// serves the pages on it.
func (s *shell) openOperations(ctx context.Context) error {
	b, err := local.Start(local.Config{})
	if err != nil {
		return err
	}
	p, err := operations.New(b, s.stateNow)
	if err != nil {
		_ = b.Close()
		return err
	}
	s.ops, s.opStreams = p, &pagestream.Set{MaxFrame: operations.MaxMessage}
	context.AfterFunc(ctx, func() {
		p.Close()
		_ = b.Close()
	})
	return nil
}

// declareOperations makes app's operations those its app.json declares now.
func (s *shell) declareOperations(app AppInfo) {
	if s.ops == nil {
		return
	}
	if err := s.ops.Declare(app.ID, app.operations); err != nil {
		slog.Warn("operations unavailable", "app", app.ID, "err", err)
	}
}

// stamp is who acted, as the pages see it: the same for the same app and
// actor, and nothing about either.
func (s *shell) stamp(app, who string) string {
	m := hmac.New(sha256.New, []byte(s.token))
	m.Write([]byte("from\x00" + app + "\x00" + who))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil)[:16])
}

// actor is who made the request r: a device, or a page or the person here.
func actor(r *http.Request) string {
	if d, _ := r.Context().Value(deviceKey{}).(*Device); d != nil {
		return "device\x00" + d.ID
	}
	return "here\x00" + callerOf(r)
}

// stateNow is app's document as it is now, as a state event.
func (s *shell) stateNow(app string) []byte {
	st := s.state(app)
	if st == nil {
		return nil
	}
	st.mu.Lock()
	_, rev, err := st.read()
	st.mu.Unlock()
	if err != nil {
		return nil
	}
	return operations.StateEvent(app, "document", "", map[string]string{"etag": rev})
}

// changed publishes that who changed app's subject.
func (s *shell) changed(app, subject, who string, data any) {
	if s.ops != nil {
		s.ops.Changed(app, operations.StateEvent(app, subject, s.stamp(app, who), data))
	}
}

func (s *shell) operationsSocket(w http.ResponseWriter, r *http.Request) {
	app, _ := s.origin(r)
	if app == "" || s.ops == nil {
		http.NotFound(w, r)
		return
	}
	if !originMatchesOrAbsent(r, "http://"+r.Host) {
		http.Error(w, "the app's own page alone", http.StatusForbidden)
		return
	}
	if _, ok := s.verifiedApp(app); !ok {
		refuseChanged(w, r)
		return
	}
	d, _ := r.Context().Value(deviceKey{}).(*Device)
	want, onDevice := r.Context().Value(pageTokenKey{}).(string)
	if d != nil && (!onDevice || want == "") {
		http.NotFound(w, r)
		return
	}
	host := r.Host
	current := func() bool {
		// As rooms: never wait while a replacement holds the app.
		lease := s.appAccess(app)
		if !lease.TryRLock() {
			return false
		}
		defer lease.RUnlock()
		a, ok := s.hostApp(host)
		return ok && a == app && s.deviceCurrent(r, app)
	}
	who := s.stamp(app, "here\x00"+app) // the app's page, by its token
	if d != nil {
		who = s.stamp(app, actor(r))
	}
	verify := func(token string) (operations.Identity, bool) {
		expected := want
		if !onDevice {
			expected = s.appToken(app)
		}
		if token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(expected)) != 1 {
			return operations.Identity{}, false
		}
		sum := sha256.Sum256([]byte(app + "\x00" + token))
		return operations.Identity{App: app, From: who, Key: string(sum[:]), Current: current}, true
	}
	if key, ok := r.Context().Value(roomDeviceKey{}).([32]byte); ok {
		// Through the device's channel: a stream, bound to the device.
		if d == nil || d.Direct || !d.Approved || d.GuestView != "" || !s.deviceCurrent(r, app) {
			http.NotFound(w, r)
			return
		}
		binding := fmt.Sprintf("operations:%s:%s:%d:%x", app, d.ID, d.Revision, key)
		if r.Method == http.MethodPost {
			s.opStreams.Post(w, r, binding, current)
			return
		}
		c, ok := s.opStreams.Accept(w, r, binding)
		if !ok {
			return
		}
		s.ops.Serve(r.Context(), c, verify)
		return
	}
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{operations.Protocol}})
	if err != nil {
		return
	}
	if ws.Subprotocol() != operations.Protocol {
		_ = ws.Close(websocket.StatusPolicyViolation, "the protocol is "+operations.Protocol)
		return
	}
	ws.SetReadLimit(operations.MaxMessage)
	s.ops.Serve(r.Context(), ws, verify)
}
