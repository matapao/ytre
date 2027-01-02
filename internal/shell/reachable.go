package shell

import (
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/matapao/ytre/internal/web"
)

// reachable tells an app's page on this computer where other devices find the
// app now, the way to prefer first. An address lets nobody in: a device is
// still paired, approved and given the app, unless the person lets devices in
// as they scan (welcome.go): then the invitation for that comes with it. Until
// they do, ask says that they could be asked (ui/joining.ts).
func (s *shell) reachable(w http.ResponseWriter, r *http.Request) {
	app, known := s.origin(r)
	if !known || app == "" || r.Context().Value(deviceKey{}) != nil || !web.OriginIsOrAbsent(r, "http://"+r.Host) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	web.SameOriginOnly(w.Header())
	ways, ask := []wayIn{}, false
	if s.remote != nil {
		ways, ask = s.remote.whereIs(app)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ways": ways, "ask": ask})
}

// wayIn is one way for the person's other devices to an app: its origin, their
// home's where they have to come by it (a wrapped page proves the device
// there), and what the link carries to let one in, if app has them.
type wayIn struct {
	App     string `json:"app"`
	Home    string `json:"home,omitempty"`
	Welcome string `json:"welcome,omitempty"`
	Seal    string `json:"seal,omitempty"` // what seals its pages' names there, over HTTP
}

// whereIs is the ways to app now. One whose code lets devices in has this
// computer's own networks, where a device needs nothing first, and then the
// hub. Any other has the one way that devices paired by: directly while that
// is on, else through the hub. ask: the person could let devices in, and
// doesn't yet.
func (rm *remote) whereIs(app string) (ways []wayIn, ask bool) {
	ways = []wayIn{}
	rm.mu.Lock()
	key, wifi, atHub := rm.welcome[app], rm.wifi, rm.atHubLocked()
	rm.mu.Unlock()
	if key != "" {
		invite := invitation(key, time.Now(), 0)
		for _, link := range rm.scanLinks(app) {
			ways = append(ways, wayIn{App: link, Welcome: invite, Seal: scanSeal(key, invite)})
		}
		if atHub {
			if hub := rm.throughHub(app); hub.Welcome != "" {
				ways = append(ways, hub)
			}
		}
		if len(ways) != 0 {
			return ways, false
		}
	}
	if port := rm.listenerFor(app); port != 0 && wifi != nil {
		if links := rm.directLinks(port, wifi); len(links) > 0 {
			ways = append(ways, wayIn{App: links[0]})
		}
	}
	if len(ways) == 0 {
		if hub := rm.throughHub(app); hub.App != "" {
			ways = append(ways, hub)
		}
	}
	return ways, key == "" && (len(rm.scanAddresses()) != 0 || len(ways) != 0)
}

// throughHub is the way to app through the hub: none while it isn't joined or is off.
func (rm *remote) throughHub(app string) (way wayIn) {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	if !rm.joined || rm.off || rm.persistFailed {
		return wayIn{}
	}
	if rm.names[app] == "" || rm.names[deviceHome] == "" {
		rm.nameLocked(app)
		rm.nameLocked(deviceHome)
		if rm.saveLocked() != nil {
			return wayIn{}
		}
	}
	if rm.names[app] == "" || rm.names[deviceHome] == "" {
		return wayIn{}
	}
	if rm.conf.Wrap != "" {
		way.Home = "https://" + rm.names[deviceHome]
		if key := rm.welcome[app]; key != "" && rm.wrapped.key != nil && rm.conn != "" {
			way.Welcome = strings.TrimPrefix(rm.wrapped.fragment(rm.conn, url.Values{"c": {hubInvitation(key, time.Now(), 0)}}), "/#")
		}
	}
	way.App = "https://" + rm.names[app]
	return way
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
