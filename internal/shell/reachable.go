package shell

import (
	"net/http"
	"net/url"
	"path"
	"strings"

	"github.com/matapao/ytre/internal/web"
)

// reachable tells an app's page on this computer where the person's other
// devices find the app now: directly while that is on, else through the hub,
// else nowhere. An address lets nobody in: a device is still paired, approved
// and given the app.
func (s *shell) reachable(w http.ResponseWriter, r *http.Request) {
	app, known := s.origin(r)
	if !known || app == "" || r.Context().Value(deviceKey{}) != nil || !web.OriginIsOrAbsent(r, "http://"+r.Host) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	web.SameOriginOnly(w.Header())
	at, home := "", ""
	if s.remote != nil {
		at, home = s.remote.whereIs(app)
	}
	writeJSON(w, http.StatusOK, map[string]string{"app": at, "home": home})
}

// whereIs is app's origin for the person's other devices, and their home's
// where they have to come by it (a wrapped page proves the device there).
func (rm *remote) whereIs(app string) (at, home string) {
	if port := rm.listenerFor(app); port != 0 {
		rm.mu.Lock()
		wifi := rm.wifi
		rm.mu.Unlock()
		if wifi != nil {
			if links := rm.directLinks(port, wifi); len(links) > 0 {
				return links[0], ""
			}
		}
	}
	rm.mu.Lock()
	defer rm.mu.Unlock()
	if !rm.joined || rm.off || rm.persistFailed {
		return "", ""
	}
	if rm.names[app] == "" || rm.names[deviceHome] == "" {
		rm.nameLocked(app)
		rm.nameLocked(deviceHome)
		if rm.saveLocked() != nil {
			return "", ""
		}
	}
	if rm.names[app] == "" || rm.names[deviceHome] == "" {
		return "", ""
	}
	if rm.conf.Wrap != "" {
		home = "https://" + rm.names[deviceHome]
	}
	return "https://" + rm.names[app], home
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
