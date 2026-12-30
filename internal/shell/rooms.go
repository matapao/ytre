package shell

// Rooms: an app's pages' live messaging (internal/rooms), one socket a page
// at /.webapps/rooms on its app's origin, as a page here, on a device or on
// a public name opens it. The same rooms whichever way: a page here and one
// on another device meet in them.

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"strings"

	"github.com/matapao/ytre/internal/web"
)

// pageOriginKey is the origin a page that reached the shell through the
// gateway has: its links are of it.
type pageOriginKey struct{}

// Only the authenticated browser channel sets this value. Neither an
// Origin header nor a device cookie can select the stream transport.
type roomDeviceKey struct{}

func withRoomDevice(ctx context.Context, device []byte) context.Context {
	return context.WithValue(ctx, roomDeviceKey{}, sha256.Sum256(device))
}

// pageSocket admits a request for one of an app's live sockets: from the
// app's own page, of the app as it is now. It answers any other and says
// false. The app comes from its current host, never from what is sent.
func (s *shell) pageSocket(w http.ResponseWriter, r *http.Request) (string, bool) {
	app, _ := s.origin(r)
	if app == "" {
		http.NotFound(w, r)
		return "", false
	}
	if !web.OriginIsOrAbsent(r, "http://"+r.Host) {
		http.Error(w, "the app's own page alone", http.StatusForbidden)
		return "", false
	}
	if _, ok := s.verifiedApp(app); !ok {
		refuseChanged(w, r)
		return "", false
	}
	return app, true
}

// liveApp is what a page's live socket stays usable by: its app holds its
// host, no replacement holds the app, and on a device the device still
// reaches the app as it did. It keeps nothing of the request that opened it.
type liveApp struct {
	s      *shell
	app    string
	host   string
	device *Device // nil for a page on this computer
}

func (s *shell) liveApp(r *http.Request, app string) liveApp {
	d, _ := r.Context().Value(deviceKey{}).(*Device)
	return liveApp{s: s, app: app, host: r.Host, device: d}
}

func (l liveApp) current() bool {
	// A reset publishes the new host before retiring the previous sockets.
	// Never wait while a replacement holds the app.
	lease := l.s.appAccess(l.app)
	if !lease.TryRLock() {
		return false
	}
	defer lease.RUnlock()
	a, ok := l.s.hostApp(l.host)
	return ok && a == l.app && (l.device == nil || l.s.remote != nil && l.s.remote.stillReaches(l.device, l.app))
}

// streamDevice is the device a page's live socket comes from through the
// device's channel, as a stream: approved, through the hub, not a guest, and
// reaching app now. nil for any other.
func (s *shell) streamDevice(r *http.Request, app string) *Device {
	d, _ := r.Context().Value(deviceKey{}).(*Device)
	if d == nil || d.Direct || !d.Approved || d.GuestView != "" || !s.deviceCurrent(r, app) {
		return nil
	}
	return d
}

// roomsSocket is a page's socket to its app's rooms.
func (s *shell) roomsSocket(w http.ResponseWriter, r *http.Request) {
	app, ok := s.pageSocket(w, r)
	if !ok {
		return
	}
	var page string
	if web.FromPage(r) {
		page, _ = r.Context().Value(pageOriginKey{}).(string)
		if page == "" {
			page = "http://" + strings.ToLower(r.Host)
		}
	}
	// Checked while holding the rooms lock: it never waits, and keeps no
	// lease for the socket.
	current := s.liveApp(r, app).current
	if key, ok := r.Context().Value(roomDeviceKey{}).([32]byte); ok {
		d := s.streamDevice(r, app)
		if d == nil {
			http.NotFound(w, r)
			return
		}
		binding := fmt.Sprintf("%s:%d:%x", d.ID, d.Revision, key)
		s.rooms.ServeStream(w, r, app, page, binding, current)
		return
	}
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	// At its public name anyone may be; a device's page and one on this computer are the owner's.
	if _, forwarded := r.Context().Value(pageOriginKey{}).(string); forwarded && r.Context().Value(deviceKey{}) == nil {
		s.rooms.ServePublic(w, r, app, page, current)
		return
	}
	s.rooms.ServeCurrent(w, r, app, page, current)
}
