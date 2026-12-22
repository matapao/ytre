package shell

// What a device keeps of the apps the person chose to keep on it: each one's
// files, and a small home that opens them, in its browser's own storage, so
// they open while this computer can't be reached. The shell lists the files;
// the pages here store them (ui/keeping.ts), and a worker answers with them
// (ui/keep-worker.ts). Never an answer of the API, a token or an app's data.
//
// A list is the whole of what is kept at an address, and its build changes
// with it, so a device converges on it from whatever it has. What is no longer
// kept, a device drops when it next reaches this computer: nothing here can
// reach a device that is away.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/matapao/ytre/internal/web"
)

// maxKept is the most of one app a device keeps, and maxKeptFiles the most
// files. A larger app isn't kept.
const (
	maxKept      = 100 << 20
	maxKeptFiles = 2000
)

// keeps says whether the person chose to keep app on the device.
func (d *Device) keeps(app string) bool { return d.reaches(app) && slices.Contains(d.Keep, app) }

// canKeep says whether a device can keep anything, the way it came: its
// browser stores only for an HTTPS address, and the page host's worker
// already has a wrapped one's.
func (via deviceRoute) canKeep() bool { return via.secure() && via.proof == "" }

// keepList is the whole of what a device keeps at one address: where each
// path's file is, by the path a page asks for.
type keepList struct {
	Build string            `json:"build"`
	Files map[string]string `json:"files"`
	Apps  []homeApp         `json:"apps,omitempty"` // at its home alone
}

// homeApp is an app as a device's home has it while this computer is away.
type homeApp struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Icon string `json:"icon,omitempty"` // at the home
	Page string `json:"page"`           // at the app's own address
}

// homeKept are the shell's files that the kept home is made of. Its page
// stands in for the home's own.
var homeKept = map[string]string{
	"/": "/shell/kept.html", "/shell/shell.css": "/shell/shell.css", "/shell/icon.svg": "/shell/icon.svg",
	"/shell/manifest.json": "/shell/manifest.json", "/shell/js/kept.js": "/shell/js/kept.js", "/shell/js/dom.js": "/shell/js/dom.js",
	"/shell/js/home.js": "/shell/js/home.js", "/shell/js/icons.js": "/shell/js/icons.js", "/shell/js/keeping.js": "/shell/js/keeping.js", "/shell/js/layout.js": "/shell/js/layout.js",
	"/shell/js/words.js": "/shell/js/words.js",
}

// ownBuild changes with any of the shell's own files.
var ownBuild = sync.OnceValue(func() string {
	h := sha256.New()
	_ = fs.WalkDir(pageFiles, "page", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := pageFiles.ReadFile(name)
		_, _ = fmt.Fprintf(h, "%s\x00%d\x00", name, len(b))
		_, _ = h.Write(b)
		return err
	})
	return hex.EncodeToString(h.Sum(nil))
})

func (l *keepList) seal(more string) {
	b, _ := json.Marshal(struct { // a map's keys are in order
		Own, More string
		*keepList
	}{ownBuild(), more, l})
	l.Build = hashOf(string(b))[:32]
}

var errKeepLarge = errors.New("the app is too large to keep on a device")

// keptFiles lists app's files: what its page may load from its own address
// with no answer of the API among it. The caller holds revMu.
func (s *shell) keptFiles(app string) (*keepList, error) {
	root, err := confinedRoot(appDir(s.data, app))
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	l := &keepList{Files: map[string]string{}}
	var left int64 = maxKept
	stamp := sha256.New()
	err = fs.WalkDir(root.FS(), ".", func(rel string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case rel == ".":
			return nil
		case dotted(rel) && d.IsDir():
			return fs.SkipDir
		case dotted(rel) || d.IsDir():
			return nil
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() {
			return err // the address serves no link
		}
		if left -= info.Size(); left < 0 || len(l.Files) >= maxKeptFiles {
			return errKeepLarge
		}
		_, _ = fmt.Fprintf(stamp, "%s\x00%d\x00%d\x00", rel, info.Size(), info.ModTime().UnixNano())
		if strings.ContainsAny(rel, "\\:") {
			return nil // the address serves none
		}
		at := (&url.URL{Path: "/apps/" + app + "/" + rel}).EscapedPath()
		l.Files[at] = at
		if path.Base(rel) == "index.html" {
			l.Files[strings.TrimSuffix(at, "index.html")] = at
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, module := range web.Modules() {
		l.Files[module] = module
	}
	l.seal(hex.EncodeToString(stamp.Sum(nil)))
	return l, nil
}

// keptHome is what a device keeps at its home: the home that opens the
// apps, and their icons.
func keptHome(apps []seatApp, via deviceRoute) *keepList {
	l := &keepList{Files: map[string]string{}}
	var stamp strings.Builder
	for _, a := range apps {
		if a.Keep == nil {
			continue
		}
		k := homeApp{ID: a.ID, Name: a.Name, Page: a.Keep.Origin + "/apps/" + a.ID + "/"}
		if a.Keep.icon {
			k.Icon = strings.TrimPrefix(a.Icon, via.origin)
			l.Files[k.Icon] = k.Icon
		}
		stamp.WriteString(a.Keep.Build) // an icon is one of the app's files
		l.Apps = append(l.Apps, k)
	}
	if len(l.Apps) == 0 {
		return nil
	}
	maps.Copy(l.Files, homeKept)
	l.seal(stamp.String())
	return l
}

// keeping serves what the pages that keep an app or the home ask, at that
// address, and says whether the request was for that. list is nil when
// nothing is kept there.
func keeping(w http.ResponseWriter, r *http.Request, list func() *keepList) bool {
	p := r.URL.Path
	if p != web.Keep && p != web.Keeping && p != web.KeepModule && p != web.Keeper {
		return false
	}
	var l *keepList
	if r.Method == http.MethodGet {
		l = list()
	}
	if l == nil {
		http.NotFound(w, r)
		return true
	}
	h := w.Header()
	switch p {
	case web.Keep:
		web.SameOriginOnly(h)
		writeJSON(w, http.StatusOK, l)
	case web.Keeping:
		web.KeepPage(h)
		h.Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><meta charset="utf-8"><script type="module" src="` + web.KeepModule + `"></script>`))
	default:
		file := "keeping.js"
		if p == web.Keeper {
			file = "keep-worker.js"
			h.Set("Service-Worker-Allowed", "/")
		}
		b, err := pageFiles.ReadFile("page/js/" + file)
		if err != nil {
			http.NotFound(w, r)
			return true
		}
		h.Set("Content-Type", "text/javascript; charset=utf-8")
		// The response is a fixed, embedded script. The request supplies no bytes.
		// nosemgrep: go.lang.security.audit.xss.no-direct-write-to-responsewriter.no-direct-write-to-responsewriter
		_, _ = w.Write(b)
	}
	return true
}

// dropScript, on the page a device no longer known here gets at its home,
// asks the worker at each address that kept something to drop it, and the
// home's own. An address without one answers nothing.
const dropScript = `addEventListener("DOMContentLoaded", async () => {
let kept = {};
try { kept = JSON.parse(localStorage.getItem("webapps-kept")) || {}; } catch {}
for (const { origin } of Object.values(kept)) {
const f = document.createElement("iframe");
f.hidden = true;
f.src = origin + "` + web.Drop + `";
document.body.append(f);
}
addEventListener("message", (e) => {
if (e.data !== "webapps:dropped") return;
for (const id of Object.keys(kept)) if (kept[id].origin === e.origin) delete kept[id];
localStorage.setItem("webapps-kept", JSON.stringify(kept));
});
for (const name of await caches.keys()) if (name.startsWith("webapps-kept-")) await caches.delete(name);
const worker = await navigator.serviceWorker.getRegistration("/");
if (worker?.active?.scriptURL === location.origin + "` + web.Keeper + `") await worker.unregister();
});`
