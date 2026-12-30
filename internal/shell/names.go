package shell

// Names: what an app's pages meet by (internal/names), one connection a page at
// /.webapps/names on its app's origin, as a page here, on a device or at a
// public address opens it. The same names whichever way.

import (
	"fmt"
	"net/http"

	"github.com/matapao/ytre/internal/names"
	"github.com/matapao/ytre/internal/web"
)

// namesSocket is a page's connection to its app's names: a socket, or on a
// device that comes through the hub a stream through its channel. The app's own
// names are for the pages that wirePage admits, by the token they say they have.
func (s *shell) namesSocket(w http.ResponseWriter, r *http.Request) {
	app, ok := s.pageSocket(w, r)
	if !ok {
		return
	}
	// Checked while holding the lock of the names: it never waits, and keeps no
	// lease for the connection.
	access := names.Access{App: app, Current: s.liveApp(r, app).current}
	if page, ok := s.wirePage(r); ok {
		access.Own = page.owns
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
