package shell

// An app's pages' live connections, for names, wires and operations: which page
// may open one, from this computer, a device or a public address, and for how
// long it holds.

import (
	"context"
	"crypto/sha256"
	"net/http"

	"github.com/matapao/ytre/internal/web"
)

// pageOriginKey is the origin a page that reached the shell through the
// gateway has: its links are of it.
type pageOriginKey struct{}

// Only the authenticated browser channel sets this value. Neither an
// Origin header nor a device cookie can select the stream transport.
type channelDeviceKey struct{}

func withChannelDevice(ctx context.Context, device []byte) context.Context {
	return context.WithValue(ctx, channelDeviceKey{}, sha256.Sum256(device))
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
