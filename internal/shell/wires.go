package shell

// Wires: the names an app's pages listen and send to, on a connection a page
// opens at /.webapps/wires on its app's origin, here or on a device. The
// messages are indre's wire protocol. Beside them the page says in text which
// names it wants, and may change that while the connection lasts.

import (
	"cmp"
	"context"
	"crypto/subtle"
	"encoding/binary"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/matapao/indre/group"
	"github.com/matapao/indre/mount"
	"github.com/matapao/indre/port"
	"github.com/matapao/indre/wire"
	"github.com/matapao/ytre/internal/gates"
	pagestream "github.com/matapao/ytre/internal/stream"
	"github.com/matapao/ytre/internal/web"
)

// wireSocket is a page's connection to its app's names: here, or on a device
// that reaches the app, where it is one socket or a stream through the
// device's channel. The same names whichever way. Browser WebSockets cannot
// set Authorization. Ask for the token once inside the socket, after
// subprotocol negotiation, never in a URL or cookie.
func (s *shell) wireSocket(w http.ResponseWriter, r *http.Request) {
	if !gates.LocalOnly(w, r) {
		return
	}
	page, ok := s.wirePage(r)
	if !ok {
		http.Error(w, "the app's own page alone", http.StatusForbidden)
		return
	}
	key, wrapped := r.Context().Value(channelDeviceKey{}).([32]byte)
	var binding string
	if wrapped {
		if s.streamDevice(r, page.app) == nil {
			http.NotFound(w, r)
			return
		}
		binding = fmt.Sprintf("wires:%s:%s:%d:%x", page.app, page.device.ID, page.device.Revision, key)
	}
	if r.Method == http.MethodPost && wrapped {
		s.wireStreams.Post(w, r, binding, page.current)
		return
	}
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	if !s.mayBind(page.app) {
		http.Error(w, "busy", http.StatusServiceUnavailable)
		return
	}
	bound := sync.OnceFunc(func() { s.bound(page.app) })
	defer bound()
	var c pagestream.Socket
	ctx := r.Context()
	if wrapped {
		conn, ok := s.wireStreams.Accept(w, r, binding)
		if !ok {
			return
		}
		c = conn
	} else {
		ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{wire.Protocol}})
		if err != nil {
			return
		}
		ws.SetReadLimit(wire.MaxMessage)
		c = ws
		if ws.Subprotocol() != wire.Protocol {
			_ = ws.CloseNow()
			return
		}
		if page.device == nil {
			ctx = context.WithoutCancel(ctx)
		}
	}
	defer func() { _ = c.CloseNow() }()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	b := s.bindWires(ctx, cancel, c, page)
	bound()
	if b == nil {
		return
	}
	defer b.close()
	if writeWire(ctx, c, websocket.MessageText, []byte("ok")) != nil {
		return
	}
	go keepWire(ctx, cancel, c, page)
	serveWires(ctx, c, b)
}

// wirePage is the page a connection for wires comes from.
type wirePage struct {
	liveApp
	token string // on a device, what its first message has in place of the app's token
	bare  bool   // it had none: a link opened it, such as a code scanned from a screen
}

// admits says whether a page with this token in its first message has names.
// A device's token isn't in an address that anyone else can make. So a page a
// link opened has none, and on a device the person paired it may still use the
// app's own names. Nothing of another app is reached.
func (p *wirePage) admits(token, want string) bool {
	if token == "" && p.device != nil && !p.device.Welcomed {
		p.bare = true
		return true
	}
	return want != "" && subtle.ConstantTimeCompare([]byte(token), []byte(want)) == 1
}

// owns says whether a page with this token has the app's own names, now.
func (p *wirePage) owns(token string) bool {
	lease := p.s.appAccess(p.app)
	lease.RLock()
	defer lease.RUnlock()
	return p.ownsLocked(token)
}

// ownsLocked is owns with the app's lease held.
func (p *wirePage) ownsLocked(token string) bool {
	origin, want := p.s.appAddress(p.app, metaOf(p.s.data, p.app))
	if p.device != nil {
		want = p.token
	}
	return web.SameOrigin("http://"+p.host, origin) && p.admits(token, want)
}

// wirePage admits a page of an app: from this computer with the app's own
// origin, and from a device as serveApp let it through. No other page that
// comes from outside has names, such as one at a public name.
func (s *shell) wirePage(r *http.Request) (wirePage, bool) {
	app, known := s.origin(r)
	if !known || app == "" || r.URL.RawQuery != "" || r.URL.ForceQuery {
		return wirePage{}, false
	}
	p := wirePage{liveApp: s.liveApp(r, app)}
	if p.device == nil {
		return p, r.Context().Value(pageOriginKey{}) == nil && web.OriginIs(r, "http://"+r.Host) && web.OriginIs(r, s.appOrigin(app))
	}
	p.token, _ = r.Context().Value(pageTokenKey{}).(string)
	return p, p.token != ""
}

// current says whether the page may still use its names. One here loses them
// with its session, as its app is replaced.
func (p wirePage) current() bool { return p.device == nil || p.liveApp.current() }

// keepWire notices a page that is gone, and a device that may no longer open
// the app, also while nothing is sent.
func keepWire(ctx context.Context, cancel context.CancelFunc, c pagestream.Socket, page wirePage) {
	defer cancel()
	t := time.NewTicker(pagestream.KeepAlive)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if !page.current() {
			return
		}
		ping, done := context.WithTimeout(ctx, pagestream.WriteWait)
		err := c.Ping(ping)
		done()
		if err != nil {
			return
		}
	}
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

// boundWire is one name a page has, under the id both ends know it by.
type boundWire struct {
	id   uint32
	name mount.Binding
	mux  *wire.Mux // its own, so that a name can come and go beside the others
}

// boundWires are the names one page has now. A page adds and removes names
// while the others go on. Only the goroutine that serves the page uses it.
type boundWires struct {
	s            *shell
	page         wirePage
	installation string
	cancel       context.CancelFunc
	wires        []boundWire // in the session's order, by id
	session      *mount.Session
	left         chan struct{} // closed as session is exchanged for another
	last         uint32        // the newest id given, refused or not. None is used twice
	turn         int
}

func (s *shell) bindWires(ctx context.Context, cancel context.CancelFunc, c pagestream.Socket, page wirePage) *boundWires {
	ctx, done := context.WithTimeout(ctx, 5*time.Second)
	defer done()
	kind, b, err := c.Read(ctx)
	var first struct {
		Token    string          `json:"token"`
		Names    []string        `json:"names"`
		Bindings []mount.Binding `json:"bindings"`
	}
	// Never interpret a requested authority (tool, target or approval) as
	// an ordinary subject by silently discarding fields.
	if err != nil || kind != websocket.MessageText || json.Unmarshal(b, &first, json.RejectUnknownMembers(true)) != nil ||
		(first.Names == nil) == (first.Bindings == nil) {
		return nil
	}
	for _, name := range first.Names {
		first.Bindings = append(first.Bindings, mount.Binding{Name: name})
	}

	// Do not hold this lock while waiting for traffic. A replacement takes it
	// exclusively and retires all bindings of the previous installation.
	lease := s.appAccess(page.app)
	lease.RLock()
	defer lease.RUnlock()
	if !page.ownsLocked(first.Token) {
		return nil
	}
	out := &boundWires{s: s, page: page, installation: s.wireHost(page.app), cancel: cancel}
	if out.installation == "" || !out.addLocked(first.Bindings) {
		return nil
	}
	return out
}

// add binds more names, all or none.
func (b *boundWires) add(names []mount.Binding) bool {
	lease := b.s.appAccess(b.page.app)
	lease.RLock()
	defer lease.RUnlock()
	return b.s.wireHost(b.page.app) == b.installation && b.addLocked(names)
}

// addLocked is add with the app's lease held. The names have ids after the
// last, in order, also when they are refused: the page counts them the same.
func (b *boundWires) addLocked(names []mount.Binding) bool {
	next := slices.Clone(b.wires)
	sources := make(map[string]string)
	allowed := len(names) != 0
	for _, name := range names {
		b.last++
		allowed = allowed && (!b.page.bare || !name.Export && name.From == "")
		if name.From != "" {
			if _, seen := sources[name.From]; !seen {
				sources[name.From] = b.source(name.From)
			}
			// A page names a source app, never a generation. The grant is
			// tied to both installations and one exact exported name.
			name.From = sources[name.From]
			allowed = allowed && name.From != ""
		}
		mux, err := wire.New(b.last)
		allowed = allowed && err == nil
		next = append(next, boundWire{id: b.last, name: name, mux: mux})
	}
	return allowed && b.exchange(next)
}

// source is the installation of another app that this page may name, or "". A
// device hears only of the apps it reaches.
func (b *boundWires) source(app string) string {
	if app == b.page.app || b.page.device != nil && !b.page.device.reaches(app) {
		return ""
	}
	return b.s.wireHost(app)
}

// remove ends names the page has. A session has at least one, so a page that
// wants none closes its connection.
func (b *boundWires) remove(ids []uint32) bool {
	next := slices.DeleteFunc(slices.Clone(b.wires), func(w boundWire) bool { return slices.Contains(ids, w.id) })
	if len(ids) == 0 || len(next) != len(b.wires)-len(ids) {
		return false
	}
	lease := b.s.appAccess(b.page.app)
	lease.RLock()
	defer lease.RUnlock()
	return b.s.wireHost(b.page.app) == b.installation && b.exchange(next)
}

// exchange has the session's names be next, or leaves them as they are. A
// session's names are fixed, so another takes its place, and nothing is sent
// between the two: what the page listened to before and after misses nothing
// and comes once. The app's lease is held, so the installation is the same.
func (b *boundWires) exchange(next []boundWire) bool {
	b.s.wireNames.Lock()
	defer b.s.wireNames.Unlock()
	if b.session != nil {
		b.drain()
		if b.session.Err() != nil {
			return false
		}
		close(b.left)
		b.session.Close()
	}
	before := b.wires
	if b.open(next) {
		return true
	}
	if b.session != nil && !b.open(before) {
		b.cancel()
	}
	return false
}

func (b *boundWires) open(wires []boundWire) bool {
	names := make([]mount.Binding, len(wires))
	for i, w := range wires {
		names[i] = w.name
	}
	session, err := b.s.wires.OpenWith(b.installation, names)
	if err != nil {
		return false
	}
	b.session, b.wires, b.left = session, wires, make(chan struct{})
	// Revocation must interrupt a blocked write too, including the first
	// reply. A socket that has stopped reading cannot hold the session open.
	go func(left <-chan struct{}, cancel context.CancelFunc) {
		<-session.Done()
		select {
		case <-left:
		default:
			cancel()
		}
	}(b.left, b.cancel)
	return true
}

func (b *boundWires) close() { b.session.Close() }

// drain takes what already came for the names there are.
func (b *boundWires) drain() {
	for {
		select {
		case msg := <-b.session.In():
			b.deliver(msg)
		default:
			return
		}
	}
}

// deliver queues what came for one of the page's names. A page too slow for
// what isn't optional hears so on that name, and has the others.
func (b *boundWires) deliver(msg mount.Message) {
	w := b.wires[msg.ID-1]
	if errors.Is(w.mux.Send(w.id, msg.Frame), port.ErrFull) && msg.Frame.Flags != wire.Droppable {
		_ = w.mux.Send(w.id, port.Frame{Flags: wire.Error, Bytes: []byte("reader too slow")})
	}
}

// receive takes a message from the page and publishes what it has, if the
// page is within what it may send.
func (b *boundWires) receive(msg []byte, within func(frames, size int) bool) error {
	id, _ := binary.Uvarint(msg)
	i, ok := slices.BinarySearchFunc(b.wires, id, func(w boundWire, id uint64) int { return cmp.Compare(uint64(w.id), id) })
	if !ok {
		return wire.ErrProtocol
	}
	w := b.wires[i]
	if _, err := w.mux.Receive(msg); err != nil {
		return err
	}
	f, ready := w.mux.Read(w.id)
	if !ready || f.Flags == wire.End || f.Flags == wire.Error {
		return nil // credit for what the page was sent, or a wire's end: neither goes to anyone
	}
	err := mount.ErrLimit
	if within(1, len(msg)) {
		b.s.wireNames.RLock()
		err = b.session.Publish(uint32(i+1), f) //nolint:gosec // G115: at most a session's names, 128
		b.s.wireNames.RUnlock()
	}
	if errors.Is(err, mount.ErrLimit) && f.Flags == wire.Droppable {
		return nil
	}
	return err
}

// change adds or removes names, as the page asks between its messages.
// Whether names were added is answered, before anything that comes on them.
func (b *boundWires) change(ctx context.Context, c pagestream.Socket, msg []byte) error {
	var asked struct {
		Add    []mount.Binding `json:"add"`
		Remove []uint32        `json:"remove"`
	}
	if json.Unmarshal(msg, &asked, json.RejectUnknownMembers(true)) != nil || (asked.Add == nil) == (asked.Remove == nil) {
		return wire.ErrProtocol
	}
	if asked.Remove != nil {
		if !b.remove(asked.Remove) {
			return wire.ErrProtocol
		}
		return nil
	}
	answer := "no"
	if b.add(asked.Add) {
		answer = "ok"
	}
	return writeWire(ctx, c, websocket.MessageText, []byte(answer))
}

// next is the next message to the page, one name after another.
func (b *boundWires) next() ([]byte, bool) {
	for range b.wires {
		b.turn = (b.turn + 1) % len(b.wires)
		if msg, ready := b.wires[b.turn].mux.Next(); ready {
			return msg, true
		}
	}
	return nil, false
}

func writeWire(ctx context.Context, c pagestream.Socket, kind websocket.MessageType, b []byte) error {
	ctx, cancel := context.WithTimeout(ctx, pagestream.WriteWait)
	defer cancel()
	return c.Write(ctx, kind, b)
}

// Only the socket reader runs separately. The owner serializes all mux
// changes, including credit returned after consuming an incoming message.
// What an app sends too much of in a second is dropped when it is optional,
// and closes the socket when it isn't: the page can connect again.
func serveWires(ctx context.Context, c pagestream.Socket, b *boundWires) {
	type message struct {
		kind websocket.MessageType
		b    []byte
	}
	input := make(chan message)
	go func() {
		defer close(input)
		for {
			kind, b, err := c.Read(ctx)
			if err != nil {
				return
			}
			select {
			case input <- message{kind, b}:
			case <-ctx.Done():
				return
			}
		}
	}()
	start := time.Now()
	frames, size := 0, 0
	within := func(more, bytes int) bool {
		if now := time.Now(); now.Sub(start) >= time.Second {
			start, frames, size = now, 0, 0
		}
		frames += more
		size += bytes
		return group.Connection.Allows(frames, size, 0)
	}
	for {
		select {
		case <-ctx.Done():
			return
		case msg := <-b.session.In():
			b.deliver(msg)
		case msg, ok := <-input:
			if !ok || !b.page.current() {
				return
			}
			err := mount.ErrLimit
			switch {
			case msg.kind == websocket.MessageBinary:
				err = b.receive(msg.b, within)
			case within(len(b.wires)+1, len(msg.b)): // each name is bound anew
				err = b.change(ctx, c, msg.b)
			}
			if errors.Is(err, mount.ErrLimit) {
				_ = c.Close(websocket.StatusTryAgainLater, "too much at once")
			}
			if err != nil {
				return
			}
		}
		for msg, ready := b.next(); ready; msg, ready = b.next() {
			if b.session.Err() != nil || !b.page.current() || writeWire(ctx, c, websocket.MessageBinary, msg) != nil {
				return
			}
		}
	}
}
