package shell

// Public addresses: the home and the apps this shell serves to anyone through
// the gateway, as a web server does. Each gets its own files, and an app's
// pages the names they meet by. The person's API, an app's API, device pairing and every app package
// the operator doesn't offer (offered.go) stay private.

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/matapao/ytre/internal/identity"
	"github.com/matapao/ytre/internal/names"
	"github.com/matapao/ytre/internal/web"
)

// publicApp is an app on the public home: what its tile shows and where it opens.
type publicApp struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Version     string     `json:"version,omitempty"`
	Description string     `json:"description,omitempty"`
	Icon        string     `json:"icon,omitempty"`
	Shots       []string   `json:"shots,omitempty"`
	Video       string     `json:"video,omitempty"`
	Parts       *filmParts `json:"parts,omitempty"`
	People      int        `json:"people,omitempty"`
	Controller  string     `json:"controller,omitempty"`
	Phone       string     `json:"phone,omitempty"`
	URL         string     `json:"url"`
}

// publicApps are the public apps installed, by name.
func (rm *remote) publicApps() []publicApp {
	revMu.RLock()
	defer revMu.RUnlock()
	out := []publicApp{}
	conf, _ := rm.confNow()
	for name, id := range conf.Public {
		a, ok := rm.s.verifiedApp(id)
		if !ok || metaOf(rm.s.data, id).Installation != conf.Installations[id] {
			continue
		}
		a.at("https://" + name)
		out = append(out, publicApp{ID: a.ID, Name: a.Name, Version: a.Version, Description: a.Description, Icon: a.Icon, Shots: a.Shots,
			Video: a.Video, Parts: a.Parts, People: a.People, Controller: a.Controller, Phone: a.Phone, URL: a.URL})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// publicInstaller is one of the distribution's installers the public home offers:
// for a system and a kind of processor, and where it is downloaded. Without a
// URL, the system is shown as coming soon.
type publicInstaller struct {
	System  string `json:"system"`
	Arch    string `json:"arch,omitempty"`
	URL     string `json:"url,omitempty"`
	Version string `json:"version,omitempty"`
	Signing string `json:"signing,omitempty"`
}

// The systems and processors an installer is for, as installers/build.sh names them.
var (
	installerSystems = map[string]bool{"macos": true, "windows": true, "linux": true, "raspberrypi": true}
	installerArchs   = map[string]bool{"": true, "universal": true, "x64": true, "amd64": true, "arm64": true}
)

// publicInstallers are the installers the home's operator lists in
// installers.json beside remote.json, in its order. A list that isn't one, or
// an entry that isn't as above with an https address or none, offers none.
func (rm *remote) publicInstallers() []publicInstaller {
	out := []publicInstaller{}
	b, err := readStored(filepath.Join(rm.dir, "installers.json"), 64<<10)
	if err != nil {
		return out
	}
	var list []publicInstaller
	if err := json.Unmarshal(b, &list); err != nil || len(list) > 16 {
		slog.Warn("installers.json is not a list of at most 16 installers", "err", err)
		return out
	}
	for _, in := range list {
		signingOK := in.Signing == "" || in.Signing == "unsigned" || in.Signing == "notarized" && in.System == "macos"
		u, err := url.Parse(in.URL)
		if !signingOK || !installerSystems[in.System] || !installerArchs[in.Arch] ||
			in.URL != "" && (err != nil || len(in.URL) > 2048 || u.Scheme != "https" || u.Host == "" || u.User != nil) {
			slog.Warn("installers.json has an installer it can't offer", "system", in.System, "arch", in.Arch)
			return []publicInstaller{}
		}
		in.URL = u.String() // a space in the name as a browser asks for it
		out = append(out, in)
	}
	return out
}

// Only the distribution's own installers, and only while the operator lists
// them for this home. Match the original request target, never a cleaned path.
// Both the filename on disk and the download name come from this fixed list.
func (rm *remote) listedInstaller(r *http.Request, name string) (file, media string) {
	for _, d := range [...]struct{ suffix, system, arch, media string }{
		{".dmg", "macos", "universal", "application/x-apple-diskimage"},
		{"-linux-amd64.run", "linux", "amd64", "application/octet-stream"},
		{"-linux-arm64.run", "linux", "arm64", "application/octet-stream"},
		{"-windows-x64-setup.exe", "windows", "x64", "application/octet-stream"},
		{"-windows-arm64-setup.exe", "windows", "arm64", "application/octet-stream"},
		{"-raspberrypi.img.xz", "raspberrypi", "arm64", "application/x-xz"},
	} {
		download := identity.This.Name + d.suffix
		target := "/" + url.PathEscape(download)
		if r.Host != name || r.RequestURI != target {
			continue
		}
		for _, entry := range rm.publicInstallers() {
			if entry.System == d.system && entry.Arch == d.arch && entry.URL == "https://"+name+target {
				return download, d.media
			}
		}
	}
	return "", ""
}

func (rm *remote) serveInstaller(w http.ResponseWriter, r *http.Request, name string) {
	w.Header().Set("Cache-Control", "no-store")
	file, media := rm.listedInstaller(r, name)
	if file == "" {
		file, media = rm.offeredPackage(r, name)
	}
	if file == "" {
		http.NotFound(w, r)
		return
	}
	root, err := confinedRoot(rm.dir)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer func() { _ = root.Close() }()
	f, err := treeFile(root, "downloads/"+file)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer func() { _ = f.Close() }()
	w.Header().Set("Content-Type", media)
	w.Header().Set("Content-Disposition", `attachment; filename="`+file+`"`)
	http.ServeContent(w, r, file, time.Time{}, f)
}

// serveText serves a page the home's operator puts beside remote.json, the
// privacy policy or the terms: a page of its own, with no script and nothing
// loaded from elsewhere.
func (rm *remote) serveText(w http.ResponseWriter, r *http.Request, file string) {
	b, err := readStored(filepath.Join(rm.dir, file), 256<<10)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	web.Text(h)
	h.Set("Cache-Control", "no-cache")
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(b))
}

// homeFile admits only the home page, its modules, its installable assets and what a web app can use.
func homeFile(p string) bool {
	switch p {
	case "/", "/shell/shell.css", "/shell/icon.svg", "/shell/manifest.json", "/shell/apple-touch-icon.png",
		"/shell/icon-192.png", "/shell/icon-512.png", "/shell/icon-maskable-512.png", "/shell/kept.html", "/shell/license.html", "/shell/notices.txt",
		"/llms.txt", "/llms-data.txt", "/llms-work.txt":
		return true
	}
	return strings.HasPrefix(p, "/shell/js/") && strings.HasSuffix(p, ".js")
}

// Forward the same path that was checked, preserving directory links.
func pagePath(r *http.Request) string {
	p := path.Clean("/" + r.URL.Path)
	if strings.HasSuffix(r.URL.Path, "/") && p != "/" {
		p += "/"
	}
	return p
}

func appPageFile(app, p string) bool {
	return p == "/apps/"+app || strings.HasPrefix(p, "/apps/"+app+"/") || web.PublicModule(p)
}

// public serves the public home or an app on its own public name.
func (rm *remote) public(w http.ResponseWriter, r *http.Request, next http.Handler, name, app string, home bool) {
	h := w.Header()
	web.HTTPSOnly(h)
	web.SameOriginReferrer(h)
	web.NoSniff(h)
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "only files here", http.StatusMethodNotAllowed)
		return
	}
	p := pagePath(r)
	local, page := "", ""
	if !home {
		// publicFor may have matched a previous installation. Capture the
		// exact local host while the public name still belongs to this app.
		lease := rm.s.appAccess(app)
		lease.RLock()
		conf, _ := rm.confNow()
		current := conf.Public[name] == app && metaOf(rm.s.data, app).Installation == conf.Installations[app]
		local = strings.TrimPrefix(rm.s.appOrigin(app), "http://")
		lease.RUnlock()
		if !current {
			http.NotFound(w, r)
			return
		}
	}
	switch {
	case !home && p == web.Names, home && r.Method == http.MethodGet && p == "/shell/steer":
		page = "https://" + name
		if !web.OriginIs(r, page) {
			http.Error(w, "origin not allowed", http.StatusForbidden)
			return
		}
		// After the upgrade HTTP will no longer close this connection.
		// Register before dispatch, and refuse upgrades during shutdown.
		if c, ok := r.Context().Value(connKey{}).(net.Conn); ok {
			rm.mu.Lock()
			if rm.off || rm.publicPages == nil {
				rm.mu.Unlock()
				http.Error(w, "relay is off", http.StatusServiceUnavailable)
				return
			}
			rm.publicPages[c] = true
			rm.mu.Unlock()
			defer func() {
				rm.mu.Lock()
				delete(rm.publicPages, c)
				rm.mu.Unlock()
			}()
		} else if home {
			http.Error(w, "missing relay connection", http.StatusServiceUnavailable)
			return
		}
		if home {
			// A colon can never occur in an app ID. Each public home has
			// names of its own even if the configured name changes.
			rm.s.names.Serve(w, r, names.Access{App: "home:" + name, Current: func() bool {
				conf, joined := rm.confNow()
				return joined && conf.Home == name && r.Context().Err() == nil
			}})
			return
		}
	case home && p == "/shell/public":
		web.Unframed(h)
		h.Set("Cache-Control", "no-cache")
		writeJSON(w, 200, map[string]any{"name": rm.s.namer.Name(), "apps": rm.publicApps(), "installers": rm.publicInstallers()})
		return
	case home && p == wellKnown:
		rm.serveOffered(w, r)
		return
	case home && (p == "/privacy" || p == "/terms"):
		rm.serveText(w, r, p[1:]+".html")
		return
	case home && homeFile(p):
		web.Unframed(h)
		local = rm.s.addr
	case home:
		rm.serveInstaller(w, r, name)
		return
	case !home && p == "/":
		http.Redirect(w, r, "/apps/"+app+"/", http.StatusFound)
		return
	case !home && appPageFile(app, p):
		// Opened from the home, in its frame, or on its own.
		var framers []string
		if conf, _ := rm.confNow(); conf.Home != "" {
			origin := "https://" + conf.Home
			h.Set("WebApps-Home", origin)
			framers = append(framers, origin)
		}
		web.FramedBy(h, framers...)
	default:
		http.NotFound(w, r)
		return
	}
	// As the page or the app's files are served here, with nothing of the
	// visitor's passed on: no cookie, no token.
	q := r.Clone(context.WithValue(r.Context(), pageOriginKey{}, page))
	q.Host, q.RemoteAddr, q.TLS = local, "127.0.0.1:0", nil
	q.URL.Path, q.URL.RawPath = p, ""
	q.Header.Del("Cookie")
	q.Header.Del("Authorization")
	q.Header.Del("Origin")
	if page != "" && web.FromPage(r) { // only a verified page
		q.Header.Set("Origin", "http://"+local)
	}
	next.ServeHTTP(w, q)
}
