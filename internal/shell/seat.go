package shell

// A device's seat: at its home, the shell's own page, as this computer has
// it, with what a device may do there and nothing more. It opens the apps it
// reaches, alone or side by side, and the views it saved of them, its own
// alone. A guest has just one read-only View and no app access.
// One the person lets change apps (Device.Edit) also takes those apps
// back to a version, locks them and copies them. No turn starts from here:
// there is no assistant, no editor, no agent runtime of this computer's at all.
// An app's own page is served elsewhere (serveApp) and starts that app's turns.
// The devices, the settings and the computer's name are this computer's alone,
// and a device's that manages it (managing.go). The page leaves out what a
// device can't do, and the server refuses it all the same.

import (
	"crypto/subtle"
	"errors"
	"github.com/matapao/ytre/internal/web"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
)

// framerKey is the origin of a device's home, which frames an app's page at
// the app's own address for the device, as this computer's page frames it.
type framerKey struct{}

// homeToken is the token the shell's page on a device asks its home's API
// with: its page alone reads it (its origin's own), so a link from another
// site, which the device's cookie goes with, has none.
func (rm *remote) homeToken(d *Device) string {
	return rm.deviceToken(d.ID, deviceHome, d.Direct)
}

// seat serves the device d at its home, reached one way: the shell's page,
// and what the page asks of the shell as a device may.
func (rm *remote) seat(w http.ResponseWriter, r *http.Request, d *Device, via deviceRoute) {
	// Its own page frames the opening of an app here, on the way to the app's
	// own address.
	web.FramedBy(w.Header())
	p := path.Clean("/" + r.URL.Path)
	get := r.Method == http.MethodGet || r.Method == http.MethodHead
	guest := d.GuestView != ""
	if guest {
		web.SameOriginOnly(w.Header())
		if !via.secure() || !web.OriginIsOrAbsent(r, via.origin) {
			http.Error(w, "origin not allowed", http.StatusForbidden)
			return
		}
		if r.URL.EscapedPath() != p || r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
	}
	if !guest && keeping(w, r, func() *keepList {
		apps, _, ok := rm.seatList(d, r.Host, via, true)
		if !ok {
			return nil
		}
		return keptHome(apps, via)
	}) {
		return
	}
	switch {
	case get && p == "/shell/manifest.json" && r.URL.Query().Has(web.Start):
		rm.startManifest(w, d, via)
		return
	case get && homeFile(p):
		rm.asPerson(w, r, false)
		return
	case get && p == "/shell/seat":
		web.SameOriginOnly(w.Header())
		info := map[string]any{"seat": "device", "label": d.Label, "edit": d.Edit, "manage": d.Manage, "token": rm.homeToken(d)}
		if guest {
			info["guestView"], info["edit"] = d.GuestView, false
		}
		writeJSON(w, 200, info)
		return
	case guest && p != "/shell/webviews":
		http.NotFound(w, r)
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+rm.homeToken(d))) != 1 {
		http.Error(w, "only the page here asks this", http.StatusUnauthorized)
		return
	}
	if !guest && !web.OriginIsOrAbsent(r, via.origin) {
		http.Error(w, "origin not allowed", http.StatusForbidden)
		return
	}
	if guest {
		// Always read the immutable ID again. A deleted View cannot
		// be recovered by keeping a home tab or its token open.
		v, err := rm.s.webViewByID(d.GuestView)
		if err != nil || !rm.stillReaches(d, deviceHome) {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, 200, map[string]any{"views": []webView{v}})
		return
	}
	may := func(view string) bool { return seesView(d, view) }
	switch {
	case d.Manage && managed(r.Method, p):
		rm.asPerson(w, r.WithContext(fromDevice(r.Context(), d)), true)
	case r.Method == http.MethodGet && p == "/shell/name":
		writeJSON(w, 200, map[string]any{"name": rm.s.namer.Name(), "named": true})
	case r.Method == http.MethodGet && p == "/shell/apps":
		rm.seatApps(w, r, d, via)
	case r.Method == http.MethodGet && p == "/shell/serving":
		// The whole of it each time: what the home keeps open, and what of
		// that a page serves now.
		serve := rm.held(d)
		writeJSON(w, 200, map[string]any{"serve": serve, "serving": rm.serving(d, serve)})
	case r.Method == http.MethodGet && p == "/shell/views":
		rm.s.listViews(w, d.ID, may)
	case r.Method == http.MethodPost && p == "/shell/views":
		rm.s.saveView(w, r, d.ID, may)
	case r.Method == http.MethodDelete && strings.HasPrefix(p, "/shell/views/"):
		rm.s.removeView(w, strings.TrimPrefix(p, "/shell/views/"), d.ID)
	case d.Edit:
		rm.seatEdit(w, r, d, p)
	default:
		http.NotFound(w, r)
	}
}

// held is what d's home keeps open: each app d may serve that is installed
// and declares operations. A device that may serve none opens none.
func (rm *remote) held(d *Device) []string {
	apps := []string{}
	for _, app := range d.Serve {
		if a, ok := rm.s.installed(app); ok && d.serves(app) && len(a.operations) != 0 {
			apps = append(apps, app)
		}
	}
	return apps
}

// serving is what of held, d's, a page on d serves now. Its home opens again
// the page of any other, which closed or stopped answering.
func (rm *remote) serving(d *Device, held []string) []string {
	return slices.DeleteFunc(slices.Clone(held), func(app string) bool {
		return rm.s.ops == nil || !rm.s.ops.Holding(app, rm.s.stamp(app, deviceActor(d.ID)))
	})
}

// seesView says whether d may show and keep a view: one of apps it reaches,
// each one, and an app being made only when it may make them.
func seesView(d *Device, view string) bool {
	apps, making := viewApps(view)
	if len(apps) == 0 || (making && !d.Edit) {
		return false
	}
	for _, a := range apps {
		if !d.reaches(a) {
			return false
		}
	}
	return true
}

// seatApp is an app as a device's page has it: its pictures at the device's
// home, and its address there, which opens it (web.Open).
type seatApp struct {
	ID           string   `json:"id"`
	Installation string   `json:"installation"`
	Build        string   `json:"build"`
	Name         string   `json:"name"`
	Version      string   `json:"version,omitempty"`
	Description  string   `json:"description,omitempty"`
	Icon         string   `json:"icon,omitempty"`
	Shots        []string `json:"shots,omitempty"`
	Video        string   `json:"video,omitempty"`
	URL          string   `json:"url"`
	Locked       bool     `json:"locked,omitempty"`
	Maker        bool     `json:"maker,omitempty"`
	CopyOf       string   `json:"copyOf,omitempty"`
	// Keep: the device keeps its files (keep.go). Nil when it doesn't.
	Keep *seatKeep `json:"keep,omitempty"`
}

// shot is where the device's home has the app's shot number i.
func (a *seatApp) shot(origin string, i int) string {
	return origin + web.Icon + a.ID + "/" + strconv.Itoa(i)
}

// seatVideo is where a device's home has an app's video, after its icon's path.
const seatVideo = "video"

// seatKeep is where a device keeps an app, and which build of its files.
type seatKeep struct {
	Origin string `json:"origin"`
	Build  string `json:"build"`
	icon   bool   // its icon is among them
}

// seatApps answers the apps d reaches; with what the shell keeps of each
// (locks, copies) when it may change them. A home that only follows them asks
// with ?status, and gets nothing of what the device keeps. The others get, in
// keep, the build of the home that opens the kept apps, "" for none, and after
// it each app that is kept and can't be read now, which stays as it is there.
func (rm *remote) seatApps(w http.ResponseWriter, r *http.Request, d *Device, via deviceRoute) {
	apps, unread, ok := rm.seatList(d, r.Host, via, r.URL.RawQuery != "status")
	if !ok {
		http.Error(w, "the device changed", http.StatusForbidden)
		return
	}
	got := map[string]any{"apps": apps, "edit": d.Edit, "page": ownBuild()}
	build := ""
	if home := keptHome(apps, via); home != nil {
		build = home.Build
	}
	if keep := strings.Join(append([]string{build}, unread...), " "); keep != "" {
		got["keep"] = keep
	}
	writeJSON(w, 200, got)
}

// seatList is the apps d reaches, for one that reached this computer at host.
// With keep, also what it keeps of them, for which each one's files are read,
// and unread, those it keeps that can't be read or have no address now.
// ok is false when the person changed the device meanwhile.
func (rm *remote) seatList(d *Device, host string, via deviceRoute, keep bool) (apps []seatApp, unread []string, ok bool) {
	revMu.RLock()
	rm.mu.Lock()
	current := rm.devices[d.ID]
	if ok = current != nil && current.Revision == d.Revision; ok {
		d = current.snapshot() // without an app replaced since the request read it
	}
	rm.mu.Unlock()
	if !ok {
		revMu.RUnlock()
		return nil, nil, false
	}
	if keep = keep && via.canKeep(); keep {
		unread = slices.DeleteFunc(slices.Clone(d.Keep), func(app string) bool { return !d.keeps(app) })
	}
	read := func(app string) {
		unread = slices.DeleteFunc(unread, func(one string) bool { return one == app })
	}
	meta := rm.s.metaSnapshot()
	apps = []seatApp{}
	for _, a := range rm.s.Apps() {
		if !d.reaches(a.ID) {
			continue
		}
		m := checkedMeta(rm.s.data, a.ID, meta)
		if !rm.s.validApp(a, m) {
			continue
		}
		sa := seatApp{ID: a.ID, Name: a.Name, Version: a.Version, Description: a.Description, URL: via.origin + web.Open + a.ID,
			Installation: m.Installation, Build: rm.s.appAccess(a.ID).build}
		if d.Edit {
			sa.Locked, sa.Maker = m.Locked, m.Maker
		}
		if from := m.CopyOf; d.Edit && d.reaches(from) {
			sa.CopyOf = from
		}
		if a.Icon != "" {
			sa.Icon = via.origin + web.Icon + a.ID
		}
		for i := range a.Shots {
			sa.Shots = append(sa.Shots, sa.shot(via.origin, i))
		}
		if a.Video != "" {
			sa.Video = via.origin + web.Icon + a.ID + "/" + seatVideo
		}
		if keep && d.keeps(a.ID) {
			l, err := rm.s.keptFiles(a.ID)
			if err == nil {
				sa.Keep = &seatKeep{Build: l.Build, icon: iconTypes[lowerExt(a.Icon)] && l.Files[(&url.URL{Path: a.Icon}).EscapedPath()] != ""}
			} else if errors.Is(err, errKeepLarge) {
				read(a.ID)
			}
		}
		apps = append(apps, sa)
	}
	revMu.RUnlock()
	// An app may be given its address first now, which waits for the listeners.
	for i, a := range apps {
		if a.Keep == nil {
			continue
		}
		if a.Keep.Origin = rm.appOrigin(a.ID, host, via); a.Keep.Origin == "" {
			apps[i].Keep = nil
			continue
		}
		read(a.ID)
	}
	return apps, unread, true
}

// seatEdit serves a device that may change apps: the versions of the apps it
// reaches, their lock, and copies of them, asked of the shell as the person
// asks them. Never a turn.
func (rm *remote) seatEdit(w http.ResponseWriter, r *http.Request, d *Device, p string) {
	app, rest := "", ""
	if after, ok := strings.CutPrefix(p, "/shell/apps/"); ok {
		app, rest, _ = strings.Cut(after, "/")
	}
	if !appID.MatchString(app) || !d.reaches(app) {
		http.NotFound(w, r)
		return
	}
	// The forwarded route runs with the owner's token. Check before dispatch
	// and again in checkEditor while replacement is excluded.
	if !d.Edit || !rm.stillReaches(d, app) {
		http.NotFound(w, r)
		return
	}
	switch m := r.Method; {
	case m == http.MethodGet && (rest == "revisions" || strings.HasPrefix(rest, "revisions/")),
		m == http.MethodPost && (rest == "restore" || rest == "copy"),
		m == http.MethodPut && rest == "lock":
		rm.asPerson(w, r.WithContext(fromDevice(r.Context(), d)), true)
	default:
		http.NotFound(w, r)
	}
}

var errCopyGrant = errors.New("could not save the device's access to the copy")

// Keep the grant and the copied app in the same publication. If saving the
// grant fails, publishApp restores the files, metadata, history and graph.
func (s *shell) publishCopy(src string, app AppInfo, files []string, d *Device) error {
	data := s.data
	finish := func() error { return recordLocalApp(data, app.ID, src) }
	if d == nil {
		return publishApp(data, app, s, files, finish, nil)
	}
	rm := s.remote
	if rm == nil {
		return errCopyGrant
	}
	rm.mu.Lock()
	defer rm.mu.Unlock()
	kept := rm.devices[d.ID]
	if kept == nil || gone(kept) || !kept.Approved || kept.Revision != d.Revision || !kept.Edit || !kept.reaches(src) {
		return errChanged
	}
	before := *kept
	err := publishApp(data, app, s, files, finish, func() error {
		if kept.reaches(app.ID) {
			return nil
		}
		kept.Apps = append(slices.Clone(kept.Apps), app.ID)
		kept.Revision++
		if err := rm.saveLocked(); err != nil {
			return errCopyGrant
		}
		return nil
	})
	if err != nil && kept.Revision != before.Revision {
		*kept = before
		if rm.saveLocked() != nil {
			rm.revokedLocked()
		}
	}
	return err
}

// asPerson asks the shell what the device's page asked, as this computer's
// page asks it: the page's own files (api false), with nothing of the
// device's passed on; or its API, with the person's token.
func (rm *remote) asPerson(w http.ResponseWriter, r *http.Request, api bool) {
	q := r.Clone(r.Context())
	q.Host, q.RemoteAddr, q.TLS = rm.s.addr, "127.0.0.1:0", nil
	q.Header.Del("Cookie")
	q.Header.Del("Origin")
	q.Header.Del("Authorization")
	// Forward exactly the path authorized above, without alternate
	// escaped segments that the receiving mux could route differently.
	q.URL.Path, q.URL.RawPath = path.Clean("/"+r.URL.Path), ""
	if api {
		q.Header.Set("Authorization", "Bearer "+rm.s.token)
	}
	rm.next.ServeHTTP(noStore{w}, q)
}
