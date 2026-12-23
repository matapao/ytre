package shell

import (
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/matapao/ytre/internal/web"
)

// reachable tells an app's page on this computer where the person's other
// devices find the app now: directly while that is on, else through the hub,
// else nowhere. An address lets nobody in: a device is still paired, approved
// and given the app, unless the person lets devices in as they scan (welcome.go):
// then the invitation for that comes with it.
func (s *shell) reachable(w http.ResponseWriter, r *http.Request) {
	app, known := s.origin(r)
	if !known || app == "" || r.Context().Value(deviceKey{}) != nil || !web.OriginIsOrAbsent(r, "http://"+r.Host) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	web.SameOriginOnly(w.Header())
	at, home, welcome := "", "", ""
	if s.remote != nil {
		at, home, welcome = s.remote.whereIs(app)
	}
	writeJSON(w, http.StatusOK, map[string]string{"app": at, "home": home, "welcome": welcome})
}

// whereIs is app's origin for the person's other devices, and their home's
// where they have to come by it (a wrapped page proves the device there), and
// what the link carries to let one in, if app has them: through the hub, where
// a device needs nothing of this computer's, before directly.
func (rm *remote) whereIs(app string) (at, home, welcome string) {
	rm.mu.Lock()
	key := rm.welcome[app]
	wrapped := key != "" && rm.conf.Wrap != "" && rm.atHubLocked()
	rm.mu.Unlock()
	if wrapped {
		if at, home, welcome = rm.throughHub(app); welcome != "" {
			return at, home, welcome
		}
	}
	if port := rm.listenerFor(app); port != 0 {
		rm.mu.Lock()
		wifi := rm.wifi
		rm.mu.Unlock()
		if wifi != nil {
			if links := rm.directLinks(port, wifi); len(links) > 0 {
				if key != "" {
					welcome = invitation(key, time.Now(), 0)
				}
				return links[0], "", welcome
			}
		}
	}
	return rm.throughHub(app)
}

// throughHub is whereIs for a device that comes through the hub.
func (rm *remote) throughHub(app string) (at, home, welcome string) {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	if !rm.joined || rm.off || rm.persistFailed {
		return "", "", ""
	}
	if rm.names[app] == "" || rm.names[deviceHome] == "" {
		rm.nameLocked(app)
		rm.nameLocked(deviceHome)
		if rm.saveLocked() != nil {
			return "", "", ""
		}
	}
	if rm.names[app] == "" || rm.names[deviceHome] == "" {
		return "", "", ""
	}
	if rm.conf.Wrap != "" {
		home = "https://" + rm.names[deviceHome]
		if key := rm.welcome[app]; key != "" && rm.wrapped.key != nil && rm.conn != "" {
			welcome = strings.TrimPrefix(rm.wrapped.fragment(rm.conn, url.Values{"c": {hubInvitation(key, time.Now(), 0)}}), "/#")
		}
	}
	return "https://" + rm.names[app], home, welcome
}

// appPage is p if it is a page of app other than its front one, else "": what
// a device asked for before it had a pass, to be opened once it has. Only a
// path at the app's own address, so it leads nowhere else.
func appPage(app, p string) string {
	root := "/apps/" + app + "/"
	if !strings.HasPrefix(p, root) || p == root || strings.Contains(p, "\\") || strings.TrimSuffix(p, "/") != path.Clean(p) {
		return ""
	}
	return p
}

// withPage is to, asking for page as well.
func withPage(to, page string) string {
	if page == "" {
		return to
	}
	sep := "?"
	if strings.Contains(to, "?") {
		sep = "&"
	}
	return to + sep + "page=" + url.QueryEscape(page)
}
