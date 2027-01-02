package shell

// Names: what an app's pages meet by (internal/names), one connection a page at
// /.webapps/names on its app's origin, as a page here, on a device or at a
// public address opens it. The same names whichever way.

import (
	"crypto/subtle"
	"fmt"
	"net/http"

	"github.com/matapao/ytre/internal/names"
	"github.com/matapao/ytre/internal/web"
)

// namesSocket is a page's connection to its app's names: a socket, or on a
// device that comes through the hub a stream through its channel. The app's own
// names are for the pages that ownPage admits, by the token they say they have.
func (s *shell) namesSocket(w http.ResponseWriter, r *http.Request) {
	app, ok := s.pageSocket(w, r)
	if !ok {
		return
	}
	// Checked while holding the lock of the names: it never waits, and keeps no
	// lease for the connection.
	access := names.Access{App: app, Current: s.liveApp(r, app).current}
	if page, ok := s.ownPage(r); ok {
		access.Own = page.owns
	}
	if seal, ok := r.Context().Value(pageSealKey{}).([]byte); ok {
		access.Seal = seal
	}
	if key, ok := r.Context().Value(channelDeviceKey{}).([32]byte); ok {
		d := s.streamDevice(r, app)
		if d == nil {
			http.NotFound(w, r)
			return
		}
		s.names.ServeStream(w, r, access, fmt.Sprintf("%s:%d:%x", d.ID, d.Revision, key))
		return
	}
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	if !web.FromPage(r) { // a browser says whose page opens a socket
		http.Error(w, "the app's own page alone", http.StatusForbidden)
		return
	}
	s.names.Serve(w, r, access)
}

// ownPage is a page that may have its app's own names.
type ownPage struct {
	liveApp
	token string // on a device, what its first message has in place of the app's token
}

// ownPage admits a page of an app: from this computer with the app's own
// origin, and from a device as serveApp let it through. No other page that
// comes from outside has the app's names, such as one at a public name.
func (s *shell) ownPage(r *http.Request) (ownPage, bool) {
	app, known := s.origin(r)
	if !known || app == "" || r.URL.RawQuery != "" || r.URL.ForceQuery {
		return ownPage{}, false
	}
	p := ownPage{liveApp: s.liveApp(r, app)}
	if p.device == nil {
		return p, r.Context().Value(pageOriginKey{}) == nil && web.OriginIs(r, "http://"+r.Host) && web.OriginIs(r, s.appOrigin(app))
	}
	p.token, _ = r.Context().Value(pageTokenKey{}).(string)
	return p, p.token != ""
}

// owns says whether a page with this token in its first message has the app's
// own names, now. A device's token isn't in an address that anyone else can
// make. So a page a link opened, such as a code scanned from a screen, has
// none, and on a device the person paired it may still use the app's own names.
func (p ownPage) owns(token string) bool {
	lease := p.s.appAccess(p.app)
	lease.RLock()
	defer lease.RUnlock()
	origin, want := p.s.appAddress(p.app, metaOf(p.s.data, p.app))
	if p.device != nil {
		want = p.token
	}
	if !web.SameOrigin("http://"+p.host, origin) {
		return false
	}
	if token == "" && p.device != nil && !p.device.Welcomed {
		return true
	}
	return want != "" && subtle.ConstantTimeCompare([]byte(token), []byte(want)) == 1
}
