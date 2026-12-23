package shell

import (
	"context"
	"crypto/subtle"
	"encoding/json/v2"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/matapao/indre/group"
	"github.com/matapao/indre/mount"
	"github.com/matapao/indre/port"
	"github.com/matapao/indre/wire"
	"github.com/matapao/ytre/internal/gates"
	"github.com/matapao/ytre/internal/web"
)

// Only the local app's own origin and token together can bind live subjects.
// Browser WebSockets cannot set Authorization. Ask for the token once inside
// the socket, after subprotocol negotiation, never in a URL or cookie.
func (s *shell) wireSocket(w http.ResponseWriter, r *http.Request) {
	if !gates.LocalOnly(w, r) {
		return
	}
	app, known := s.origin(r)
	if !known || app == "" || r.Context().Value(pageOriginKey{}) != nil || r.URL.RawQuery != "" ||
		!web.OriginIs(r, "http://"+r.Host) || !web.OriginIs(r, s.appOrigin(app)) {
		http.Error(w, "local app only", http.StatusForbidden)
		return
	}
	if !s.mayBind(app) {
		http.Error(w, "busy", http.StatusServiceUnavailable)
		return
	}
	bound := sync.OnceFunc(func() { s.bound(app) })
	defer bound()
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{wire.Protocol}})
	if err != nil {
		return
	}
	defer func() { _ = ws.CloseNow() }()
	ctx, cancel := context.WithCancel(context.WithoutCancel(r.Context()))
	defer cancel()
	session, ids := s.bindWires(ctx, ws, r.Host, app)
	bound()
	if session == nil {
		return
	}
	defer session.Close()
	// Revocation must interrupt a blocked write too, including the first
	// reply. A socket that has stopped reading cannot hold the session open.
	go func() {
		select {
		case <-session.Done():
			cancel()
		case <-ctx.Done():
		}
	}()
	m, err := wire.New(ids...)
	if err != nil || session.Err() != nil || writeWire(ctx, ws, websocket.MessageText, []byte("ok")) != nil {
		return
	}
	serveWires(ctx, ws, session, m)
}

// mayBind counts a page of app that is about to name its subjects, which it
// has 5 seconds to. As many may at once as an installation may have sessions,
// so no app can keep another out. bound ends the count.
func (s *shell) mayBind(app string) bool {
	s.bindingMu.Lock()
	defer s.bindingMu.Unlock()
	if s.binding[app] == mount.OwnSessions {
		return false
	}
	s.binding[app]++
	return true
}

func (s *shell) bound(app string) {
	s.bindingMu.Lock()
	defer s.bindingMu.Unlock()
	if s.binding[app]--; s.binding[app] == 0 {
		delete(s.binding, app)
	}
}

func (s *shell) bindWires(ctx context.Context, ws *websocket.Conn, host, app string) (*mount.Session, []uint32) {
	if ws.Subprotocol() != wire.Protocol {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	ws.SetReadLimit(wire.MaxMessage)
	kind, b, err := ws.Read(ctx)
	var binding struct {
		Token    string          `json:"token"`
		Names    []string        `json:"names"`
		Bindings []mount.Binding `json:"bindings"`
	}
	// Never interpret a requested authority (tool, target or approval) as
	// an ordinary subject by silently discarding fields.
	if err != nil || kind != websocket.MessageText || json.Unmarshal(b, &binding, json.RejectUnknownMembers(true)) != nil ||
		(binding.Names == nil) == (binding.Bindings == nil) {
		return nil, nil
	}

	// Do not hold this lock while waiting for traffic. A replacement takes it
	// exclusively and retires all bindings of the previous installation.
	lease := s.appAccess(app)
	lease.RLock()
	defer lease.RUnlock()
	settings := metaOf(s.data, app)
	origin, token := s.appAddress(app, settings)
	if !web.SameOrigin("http://"+host, origin) || subtle.ConstantTimeCompare([]byte(binding.Token), []byte(token)) != 1 {
		return nil, nil
	}
	if info, ok := s.installed(app); !ok || !s.validApp(info, settings) {
		return nil, nil
	}
	installation := s.browserHost(app, settings)
	var session *mount.Session
	if binding.Names != nil {
		session, err = s.wires.Open(installation, binding.Names)
	} else {
		sources := make(map[string]string)
		for i, b := range binding.Bindings {
			if b.From == "" {
				continue
			}
			if _, seen := sources[b.From]; !seen {
				sources[b.From] = s.wireHost(b.From)
			}
			if sources[b.From] == "" || b.From == app {
				return nil, nil
			}
			// A page names a source app, never a generation. The grant is
			// tied to both installations and one exact exported name.
			binding.Bindings[i].From = sources[b.From]
		}
		session, err = s.wires.OpenWith(installation, binding.Bindings)
	}
	if err != nil {
		return nil, nil
	}
	ids := make([]uint32, len(binding.Names)+len(binding.Bindings))
	for i := range ids {
		ids[i] = uint32(i + 1)
	}
	return session, ids
}

func writeWire(ctx context.Context, ws *websocket.Conn, kind websocket.MessageType, b []byte) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return ws.Write(ctx, kind, b)
}

// Only the socket reader runs separately. The owner serializes all mux
// changes, including credit returned after consuming an incoming message.
// What an app sends too much of in a second is dropped when it is optional,
// and closes the socket when it isn't: the page can connect again.
func serveWires(ctx context.Context, ws *websocket.Conn, session *mount.Session, m *wire.Mux) {
	input := make(chan []byte)
	go func() {
		defer close(input)
		for {
			kind, b, err := ws.Read(ctx)
			if err != nil || kind != websocket.MessageBinary {
				return
			}
			select {
			case input <- b:
			case <-ctx.Done():
				return
			}
		}
	}()
	busy := func() { _ = ws.Close(websocket.StatusTryAgainLater, "too much at once") }
	start := time.Now()
	frames, size := 0, 0
	for {
		select {
		case <-session.Done():
			return
		case msg := <-session.In():
			err := m.Send(msg.ID, msg.Frame)
			if errors.Is(err, port.ErrFull) && msg.Frame.Flags != wire.Droppable {
				err = m.Send(msg.ID, port.Frame{Flags: wire.Error, Bytes: []byte("reader too slow")})
			}
			if err != nil && !errors.Is(err, wire.ErrClosed) && !errors.Is(err, port.ErrFull) {
				return
			}
		case b, ok := <-input:
			if !ok {
				return
			}
			now := time.Now()
			if now.Sub(start) >= time.Second {
				start, frames, size = now, 0, 0
			}
			id, err := m.Receive(b)
			if err != nil {
				return
			}
			if id != 0 { // zero is credit for what the page was sent, which isn't of its own making
				frames++
			}
			size += len(b)
			if !group.Connection.Allows(frames, size, 0) {
				busy()
				return
			}
			if f, ready := m.Read(id); ready && f.Flags != wire.End && f.Flags != wire.Error {
				switch err := session.Publish(id, f); {
				case errors.Is(err, mount.ErrLimit) && f.Flags == wire.Droppable:
				case errors.Is(err, mount.ErrLimit):
					busy()
					return
				case err != nil:
					return
				}
			}
		}
		for b, ready := m.Next(); ready; b, ready = m.Next() {
			if session.Err() != nil || writeWire(ctx, ws, websocket.MessageBinary, b) != nil {
				return
			}
		}
	}
}
