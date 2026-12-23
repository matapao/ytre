package shell

// Sealed apps: a locked app runs only as it was locked. As an app is locked,
// by the person or by its maker (app.json "editable": false, as it is
// installed), the shell keeps the SHA-256 of each of its files; it serves
// the app while they are as they were, and refuses its page once one was
// changed, taken away or added outside ytre: a page anyone opens from the
// folder in some browser runs there, but not in ytre. An app its maker
// locked stays locked: the person can't unlock or copy it, and only what
// comes after it where it came from replaces it. The sums are kept in the
// data folder, beside the app: they stop a change by hand or by
// another program, not someone who changes both.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/matapao/ytre/internal/identity"
)

// errMakerLocked: an app its maker keeps as it is.
var errMakerLocked = errors.New("its maker keeps this app as it is: it can't be changed or unlocked, and only what comes after it where it came from replaces it; install another beside it instead")

// errNoMakerLock: a maker's lock in an app.json that is saved, not installed.
var errNoMakerLock = errors.New(identity.Say(`app.json can't say "editable": false here, as nobody could change the app again. Lock it in {product} instead`))

// byMaker says whether its app.json says that its maker keeps the app as it is.
func (a AppInfo) byMaker() bool { return a.Editable != nil && !*a.Editable }

func sealFile(data, id string) string { return filepath.Join(data, "seals", id+".json") }

// filesOf is each file of the app under root, by its slash path, as a package
// has them.
func filesOf(root *os.Root) ([]string, error) {
	var out []string
	err := walkFiles(root, notServed, func(rel string, d fs.DirEntry) error {
		if !d.IsDir() {
			out = append(out, rel)
		}
		return nil
	})
	return out, err
}

// sumsOf is the SHA-256 of each file of the app in dir, by its slash path.
func sumsOf(dir string) (map[string]string, error) {
	root, err := confinedRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	files, err := filesOf(root)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, rel := range files {
		if out[rel], err = hashFile(root, rel); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func hashFile(root *os.Root, rel string) (string, error) {
	f, err := appFile(root, rel)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// seal keeps the sums of the app id as it is now.
func seal(data, id string) error {
	sums, err := sumsOf(appDir(data, id))
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(sums, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(sealFile(data, id)), 0o700); err != nil {
		return err
	}
	return writeAtomic(sealFile(data, id), b)
}

func unseal(data, id string) error {
	if err := os.Remove(sealFile(data, id)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// setLock locks the app as it is now, or unlocks it. A seal and a lock without
// each other close the app, so what fails halfway is taken back. revMu is held.
func setLock(data, id string, locked bool) error {
	was := metaOf(data, id).Locked
	set := func(on bool) error {
		return setMeta(data, id, func(m *appMeta) { m.Locked = on })
	}
	if !locked {
		if err := set(false); err != nil {
			return err
		}
		err := unseal(data, id)
		if err != nil && was {
			err = errors.Join(err, set(true))
		}
		return err
	}
	if was {
		return nil
	}
	if err := seal(data, id); err != nil {
		return err
	}
	err := set(true)
	if err != nil {
		err = errors.Join(err, unseal(data, id))
	}
	return err
}

// sealAsMade locks the app just installed as its maker says (editable:
// false), or, once its maker no longer says so, unlocks it; one the person
// locked is sealed again as it is now.
func sealAsMade(data string, app AppInfo) error {
	m := metaOf(data, app.ID)
	switch {
	case app.byMaker():
		if err := setMeta(data, app.ID, func(m *appMeta) { m.Locked, m.Maker, m.LockedVersion = true, true, app.Version }); err != nil {
			return err
		}
		return seal(data, app.ID)
	case m.Maker:
		if err := setMeta(data, app.ID, func(m *appMeta) { m.Locked, m.Maker, m.LockedVersion = false, false, "" }); err != nil {
			return err
		}
		return unseal(data, app.ID)
	case m.Locked:
		return seal(data, app.ID)
	}
	return nil
}

// replaceable says whether the installed app id may be replaced by what
// came from src: not one the person locked; one its maker locked only by
// what comes after it where it came from.
func (m appMeta) replaceable(src *source) error {
	switch {
	case !m.Locked:
		return nil
	case m.Maker && sameSource(m.Source, src):
		return nil
	case m.Maker:
		return errMakerLocked
	}
	return errLocked
}

func readSums(data, id string) map[string]string {
	b, err := readStored(sealFile(data, id), -1)
	if err != nil {
		return nil
	}
	var sums map[string]string
	if json.Unmarshal(b, &sums) != nil {
		return map[string]string{} // a seal no one can read: nothing is as it was
	}
	return sums
}

// A missing seal requires explicit recovery. Never trust a fresh digest
// just because the earlier verification record is unreadable.
func (s *shell) filesChanged(id string, m appMeta) bool {
	if m.Installation == "unavailable" {
		return true
	}
	if !m.Locked {
		_, err := os.Lstat(sealFile(s.data, id))
		return !errors.Is(err, fs.ErrNotExist)
	}
	want := readSums(s.data, id)
	if want["app.json"] == "" {
		return true
	}
	now, err := sumsOf(appDir(s.data, id))
	return err != nil || !maps.Equal(now, want)
}

func (s *shell) verifiedApp(id string) (AppInfo, bool) {
	app, ok := s.installed(id)
	if !ok || !s.validApp(app, metaOf(s.data, id)) {
		return AppInfo{}, false
	}
	return app, true
}

func (s *shell) validApp(app AppInfo, m appMeta) bool {
	return approvedReach(app, m) && !s.filesChanged(app.ID, m) && (!m.Locked || hex.EncodeToString(app.manifestSum[:]) == readSums(s.data, app.ID)["app.json"])
}

func (s *shell) activeApp(id string) bool {
	if id == "" || id == yours || id == "shell" {
		return true
	}
	_, ok := s.verifiedApp(id)
	return ok
}

// servedPath is the file of an app's an address asks for: "" or a folder's
// own path ending in "/" for a page.
func servedPath(urlPath, id string) string {
	rel := strings.TrimPrefix(urlPath, "/apps/"+id+"/")
	clean := strings.TrimPrefix(path.Clean("/"+rel), "/")
	if rel == "" || strings.HasSuffix(rel, "/") {
		if clean == "" {
			return ""
		}
		return clean + "/"
	}
	return clean
}

// refuseChanged answers for an app changed outside ytre: its page says so,
// in the person's language.
func refuseChanged(w http.ResponseWriter, r *http.Request) {
	text := "This app was changed outside {product}, so {product} doesn't run it. Install it again from where it came."
	if pageLanguage(r) == "nb" {
		text = "Denne appen ble endret utenfor {product}, så {product} kjører den ikke. Installer den på nytt fra der den kom fra."
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusConflict)
	// The page is constant but for the program's own name.
	// nosemgrep: go.lang.security.audit.xss.no-io-writestring-to-responsewriter.no-io-writestring-to-responsewriter
	_, _ = io.WriteString(w, `<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width">`+
		`<body style="font:16px system-ui,sans-serif;margin:2rem;max-width:36rem;line-height:1.5"><p>`+identity.Say(text)+`</p></body>`)
}

// Automatic updates require a demonstrably later dotted numeric release.
// Unordered version labels are never silently treated as upgrades.
func numericVersion(s string) bool {
	_, ok := versionParts(s)
	return ok
}
func newer(next, previous string) bool {
	a, ok := versionParts(next)
	if !ok {
		return false
	}
	b, ok := versionParts(previous)
	if !ok {
		return false
	}
	return later(a, b)
}
func versionParts(s string) ([]uint64, bool) {
	var out []uint64
	for item := range strings.SplitSeq(strings.TrimPrefix(s, "v"), ".") {
		n, err := strconv.ParseUint(item, 10, 64)
		if err != nil {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}
func later(a, b []uint64) bool {
	for i := range max(len(a), len(b)) {
		var x, y uint64
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y {
			return x > y
		}
	}
	return false
}
