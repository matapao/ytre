package shell

// An app's revisions: each install, each turn in the app's editor that changed
// it and each going back is a version (versions.go), so every version is kept
// and what changed is which files differ, which the page compares. The
// versions are on this computer alone and never served. A copy of an app has
// its history and all, under an id of its own. The person can lock an app:
// then no system changes it, and it is not copied or put back.

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/matapao/ytre/internal/identity"
	"github.com/matapao/ytre/internal/textutil"
)

// revMu keeps one change at a time to any app's folder and versions.
var revMu sync.RWMutex

// revision is one version of an app, as the person reads it.
type revision struct {
	Hash    string    `json:"hash"`
	Message string    `json:"message"`
	At      time.Time `json:"at"`
	Files   int       `json:"files"`
}

var errLocked = errors.New(identity.Say("the app is locked: unlock it in {product} first"))

func appDir(data, id string) string { return filepath.Join(data, "apps", id) }
func revDir(data, id string) string { return filepath.Join(data, "revisions", id) }

// commitLocked keeps the app's folder as it is now as a version; "" when
// nothing changed. revMu is held.
func commitLocked(data, id, message string) (string, error) {
	return commitTo(data, data, id, message)
}

// head is the app's newest version, "" before its first.
func head(data, id string) string {
	revMu.RLock()
	defer revMu.RUnlock()
	newest, _ := newestOf(data, id)
	return newest
}

// revisions are the app's versions, the newest first, at most n.
func revisions(data, id string, n int) ([]revision, error) {
	revMu.Lock()
	defer revMu.Unlock()
	// An app installed before it had versions: as it is now, the first.
	if _, err := commitLocked(data, id, "As it was"); err != nil {
		return nil, err
	}
	lines, err := logOf(data, id)
	if err != nil {
		return nil, err
	}
	out := []revision{}
	for i := len(lines) - 1; i >= 0 && len(out) < n; i-- {
		l := lines[i]
		out = append(out, revision{Hash: l.Version, Message: strings.TrimSpace(l.Message), At: l.At, Files: l.Files})
	}
	return out, nil
}

// changes are the files a version, saved at at, changed from the one before it, with their
// text when with is true.
func changes(data, id, version, at string, with bool) ([]fileChange, error) {
	revMu.RLock()
	defer revMu.RUnlock()
	return changesOf(data, id, version, at, with)
}

// fileAt is the text of the file at path before and after version changed it.
func fileAt(data, id, version, path string) (fileChange, error) {
	files, err := changes(data, id, version, "", true)
	if err != nil {
		return fileChange{}, err
	}
	i := slices.IndexFunc(files, func(f fileChange) bool { return f.Path == path || f.From == path })
	if i < 0 {
		return fileChange{}, fmt.Errorf("that version didn't change %s", path)
	}
	return files[i], nil
}

// restoreRevision puts the app's files back as a version had them, as a version
// of its own: nothing after it is lost. chat is set when an AI chat asks for it.
func restoreRevision(data, id, version string, live *shell, check func(AppInfo) error, chat *chatEdit) (string, error) {
	revMu.Lock()
	defer revMu.Unlock()
	if metaOf(data, id).Locked {
		return "", errLocked
	}
	lines, err := logOf(data, id)
	if err != nil {
		return "", err
	}
	i, _, err := versionAt(data, lines, version, "")
	if err != nil {
		return "", err
	}
	message := lines[i].Message
	dest := appDir(data, id)
	tmp, err := aside(data)
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	if err := putFiles(data, version, tmp); err != nil {
		return "", err
	}
	app, err := readApp(tmp)
	if err != nil {
		return "", err
	}
	if app.ID != id {
		current, err := readApp(dest)
		if err != nil || current.ID != id || metaOf(data, id).CopyOf == "" {
			return "", errors.New("the revision belongs to another app")
		}
		if err := rewriteManifest(tmp, id, current.Name); err != nil {
			return "", err
		}
		app, err = readApp(tmp)
		if err != nil {
			return "", err
		}
	}
	if app.byMaker() {
		return "", errMakerLocked
	}
	if err := entryPage(tmp); err != nil {
		return "", err
	}
	if err := check(app); err != nil {
		return "", err
	}
	if !approvedReach(app, metaOf(data, id)) {
		return "", errNewReach
	}
	if err := chat.tried(dest, tmp); err != nil {
		return "", err
	}
	if _, err := commitLocked(data, id, "Before going back"); err != nil {
		return "", err
	}
	var rev string
	err = publishApp(data, app, live, []string{tmp}, func() error {
		var e error
		rev, e = commitLocked(data, id, "Back to: "+textutil.FirstLine(message))
		return e
	}, nil)
	live.published(id, rev, err)
	return rev, err
}

// headManifestSum is the SHA-256 of app.json in the app's newest version.
func headManifestSum(data, id string) (string, bool) {
	newest, err := newestOf(data, id)
	if err != nil || newest == "" {
		return "", false
	}
	return manifestSumOf(data, newest)
}

// manifestSumOf is the SHA-256 of app.json in a version.
func manifestSumOf(data, version string) (string, bool) {
	entries, err := readManifest(data, version)
	if err != nil {
		return "", false
	}
	i := slices.IndexFunc(entries, func(e entry) bool { return e.Path == "app.json" })
	if i < 0 {
		return "", false
	}
	return entries[i].SHA256, true
}

// mayHave says whether the app m is the record of may have the app.json app is
// read from: one with the reach the person approved, and with a maker's lock
// only if it was installed with one. Any other would close the app for good.
func mayHave(app AppInfo, m appMeta) bool {
	return approvedReach(app, m) && (m.Maker || !app.byMaker())
}

// mend puts the app.json of the app's newest version that has one it may have
// in place of the one in its folder, which is set aside with its history.
// revMu is held.
func mend(data, id string) error {
	lines, err := logOf(data, id)
	if err != nil {
		return err
	}
	m, dir := recordOf(data, id), appDir(data, id)
	for _, l := range slices.Backward(lines) {
		sum, ok := manifestSumOf(data, l.Version)
		if !ok {
			continue
		}
		b, err := readBlob(data, sum, maxManifest)
		if err != nil {
			continue
		}
		if app, err := appFrom(b); err != nil || app.ID != id || !mayHave(app, m) {
			continue
		}
		if err := moveAside(data, id, dir, []string{"app.json"}); err != nil {
			return err
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		return writeAtomic(filepath.Join(dir, "app.json"), b)
	}
	return errors.New("none of its versions has one it may have")
}

// mendApps mends, as ytre starts, each app without an app.json it may have, as
// a turn that was cut off can leave it: the person couldn't go back from it. One
// that can be read stays in an app that is locked, where no turn worked, and in
// one without a record of what it may have. It opens an app left half locked too.
func mendApps(data string) {
	revMu.Lock()
	defer revMu.Unlock()
	entries, _ := os.ReadDir(filepath.Join(data, "apps"))
	for _, e := range entries {
		id := e.Name()
		if !e.IsDir() || !appID.MatchString(id) {
			continue
		}
		m := recordOf(data, id)
		if !m.Locked { // a seal is from locking or unlocking that was cut off
			if err := unseal(data, id); err != nil {
				slog.Warn("a seal without a lock closes an app", "app", id, "err", err)
			}
		}
		app, err := readApp(appDir(data, id))
		if err == nil && app.ID == id && (m.Locked || m.Reach == "" || mayHave(app, m)) {
			continue
		}
		if err := mend(data, id); err != nil {
			slog.Warn("an app has no app.json it may have", "app", id, "err", err)
		}
	}
}

// copyApp copies an app, its history and all, to a new id with name, and says what it is.
func (s *shell) copyApp(id, name string, device *Device) (AppInfo, error) {
	data := s.data
	revMu.Lock()
	defer revMu.Unlock()
	if metaOf(data, id).Locked {
		return AppInfo{}, errLocked
	}
	src, err := readApp(appDir(data, id))
	if err != nil {
		return src, err
	}
	if src.ID != id || !approvedReach(src, metaOf(data, id)) {
		return src, errNewReach
	}
	if _, err := commitLocked(data, id, "As it was"); err != nil {
		return src, err
	}
	lines, err := logOf(data, id)
	if err != nil {
		return src, err
	}
	if name == "" {
		name = src.Name + " (copy)"
	}
	newID, err := freeID(data, id+"-copy")
	if err != nil {
		return src, err
	}
	work, err := aside(data)
	if err != nil {
		return src, err
	}
	defer func() { _ = os.RemoveAll(work) }()
	// The versions are shared history. The identity is never copied.
	if err := writeLog(logFile(work, newID), lines); err != nil {
		return src, err
	}
	dir := appDir(work, newID)
	if err := copyTree(appDir(data, id), dir); err != nil {
		return src, err
	}
	if staged, err := readApp(dir); err != nil || staged.manifestSum != src.manifestSum {
		return src, errChanged
	}
	if err := rewriteManifest(dir, newID, name); err != nil {
		return src, err
	}
	app, err := readApp(dir)
	if err != nil {
		return src, err
	}
	if err := s.validateAppGraph(app); err != nil {
		return src, err
	}
	if _, err := commitTo(data, work, newID, "A copy of "+src.Name); err != nil {
		return src, err
	}
	err = s.publishCopy(id, app, []string{dir, "", "", revDir(work, newID)}, device)
	return app, err
}

func recordLocalApp(data, id, copyOf string) error {
	if next := metaOf(data, id).Installation; next != "" {
		if err := writeAtomic(installationFile(data, id), []byte(next)); err != nil {
			return err
		}
	}
	return setMeta(data, id, func(m *appMeta) { m.Kind, m.CopyOf, m.Reach = "folder", copyOf, offlineReach })
}

// newApp is a new app named name: its app.json and an empty page, the first revision.
func newApp(data, name string) (AppInfo, error) {
	revMu.Lock()
	defer revMu.Unlock()
	id, err := freeID(data, slug(name))
	if err != nil {
		return AppInfo{}, err
	}
	work, err := aside(data)
	if err != nil {
		return AppInfo{}, err
	}
	defer func() { _ = os.RemoveAll(work) }()
	app, err := prepareApp(work, id, name)
	if err != nil {
		return app, err
	}
	err = replaceAll(data, id, []string{appDir(work, id)}, func() error {
		if _, err := commitLocked(data, id, "Made "+app.Name); err != nil {
			return err
		}
		return recordLocalApp(data, id, "")
	})
	return app, err
}

const (
	starterVersion  = "0.1.0"
	maxAppNameRunes = 60

	starterHead = "<!doctype html>\n<html>\n<head>\n<meta charset=\"utf-8\">\n<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n<title>"
	starterTail = "</title>\n</head>\n<body>\n</body>\n</html>\n"
)

func starterFiles(id, name string) (manifest, page []byte) {
	b, _ := json.MarshalIndent(map[string]any{"id": id, "name": name, "version": starterVersion}, "", "  ")
	return append(b, '\n'), []byte(starterHead + html.EscapeString(name) + starterTail)
}

// isStarter is whether app is as it was made, its page blank. A copy of such an app is one too: its page keeps the title
// of the one it was copied from. Check the page only when the manifest already matches the generated one.
func isStarter(data string, app AppInfo, m appMeta) bool {
	if m.Kind != "folder" || m.Source != nil || app.Version != starterVersion ||
		utf8.RuneCountInString(app.Name) > maxAppNameRunes || strings.TrimSpace(app.Name) != app.Name {
		return false
	}
	manifest, _ := starterFiles(app.ID, app.Name)
	if sha256.Sum256(manifest) != app.manifestSum {
		return false
	}
	longest := len(starterHead) + len(html.EscapeString(strings.Repeat("'", maxAppNameRunes))) + len(starterTail)
	page, err := readConfined(appDir(data, app.ID), "index.html", int64(longest))
	rest, head := bytes.CutPrefix(page, []byte(starterHead))
	title, tail := bytes.CutSuffix(rest, []byte(starterTail))
	return err == nil && head && tail && !bytes.ContainsAny(title, "<>\n")
}

func prepareApp(data, id, name string) (AppInfo, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > maxAppNameRunes {
		return AppInfo{}, errors.New("an app's name is 1 to 60 characters")
	}
	dir := appDir(data, id)
	if err := os.MkdirAll(dir, 0o755); err != nil { //nolint:gosec // an app's folders hold its page, served as web files
		return AppInfo{}, err
	}
	manifest, page := starterFiles(id, name)
	if err := os.WriteFile(filepath.Join(dir, "app.json"), manifest, 0o644); err != nil { //nolint:gosec // an app's files are its page, served as web files
		return AppInfo{}, err
	}
	if err := os.WriteFile(filepath.Join(dir, "index.html"), page, 0o644); err != nil { //nolint:gosec // an app's files are its page, served as web files
		return AppInfo{}, err
	}
	return readApp(dir)
}

// slug is an id made of a name: lowercase letters, digits and dashes.
func slug(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		case r == 'æ':
			b.WriteString("ae")
			dash = false
		case r == 'ø' || r == 'ö':
			b.WriteRune('o')
			dash = false
		case r == 'å' || r == 'ä' || r == 'á' || r == 'à':
			b.WriteRune('a')
			dash = false
		case r == 'é' || r == 'è':
			b.WriteRune('e')
			dash = false
		case r == 'ü':
			b.WriteRune('u')
			dash = false
		default:
			if !dash && b.Len() > 0 {
				b.WriteRune('-')
				dash = true
			}
		}
	}
	s := strings.Trim(b.String(), "-")
	if len(s) > 48 {
		s = strings.Trim(s[:48], "-")
	}
	if s == "" || s == "shell" {
		s = "app"
	}
	return s
}

// Generated apps must never inherit an orphan's data, settings or history.
// A tombstone contains only the next origin, set after a completed reset.
func freeID(data, base string) (string, error) {
	all, err := readMetaChecked(data)
	if err != nil {
		return "", err
	}
	if len(base) > 56 {
		base = strings.Trim(base[:56], "-")
	}
next:
	for i := 1; ; i++ {
		id := base
		if i > 1 {
			id = fmt.Sprintf("%s-%d", base, i)
		}
		m := all[id]
		if id == "shell" || !m.vacant() {
			continue
		}
		for _, file := range append(transactionPaths(data, id), sealFile(data, id), journal(data, id)) {
			if _, err := os.Lstat(file); err == nil {
				continue next
			} else if !errors.Is(err, fs.ErrNotExist) {
				return "", err
			}
		}
		return id, nil
	}
}

// rewriteManifest sets an app.json's id and name, and keeps the rest as it was.
func rewriteManifest(dir, id, name string) error {
	file := filepath.Join(dir, "app.json")
	b, err := os.ReadFile(file) //nolint:gosec // the app.json of an app in the shell's own data folder
	if err != nil {
		return err
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		return fmt.Errorf("app.json: %w", err)
	}
	var oldID string
	if m == nil || json.Unmarshal(m["id"], &oldID) != nil {
		return errors.New("invalid app.json id")
	}
	// readApp accepts case variants here. Replace existing spellings
	// without decoding unrelated fields such as numbers in tool schemas.
	hasGraph, toolsKey := false, "localTools"
	for key := range m {
		switch {
		case strings.EqualFold(key, "name"):
			delete(m, key)
		case strings.EqualFold(key, "graph"):
			hasGraph = true
		case strings.EqualFold(key, "localTools"):
			toolsKey = key
		}
	}
	if oldID != id && hasGraph {
		delete(m, toolsKey)
		m["localTools"] = json.RawMessage("true")
	}
	m["id"], _ = json.Marshal(id)
	m["name"], _ = json.Marshal(name)
	out, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(file, append(out, '\n'), 0o644) //nolint:gosec // an app's files are its page, served as web files
}

// copyTree copies a folder's files and folders to dst, which it makes, but
// for those that are no app's (notServed, links): a package is read the same
// way, a version leaves them out, and no address serves them.
func copyTree(src, dst string) error {
	root, err := confinedRoot(src)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	if err := os.MkdirAll(dst, 0700); err != nil {
		return err
	}
	out, err := confinedRoot(dst)
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()
	return walkFiles(root, notServed, func(rel string, d fs.DirEntry) error {
		if d.IsDir() {
			return out.MkdirAll(filepath.FromSlash(rel), 0700)
		}
		in, err := treeFile(root, rel)
		if err != nil {
			return err
		}
		defer func() { _ = in.Close() }()
		f, err := out.OpenFile(filepath.FromSlash(rel), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		_, err = io.Copy(f, in)
		return errors.Join(err, f.Close())
	})
}

func writeFile(to string, r io.Reader) error {
	out, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644) //nolint:gosec // an app's files are its page, served as web files
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, r); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// ------------------------------------------------------------- locks ---

// appMeta is what the shell keeps of an app beside its folder: the person's
// lock, the app it is a copy of, and the folder it is also kept in (storage.go).
type appMeta struct {
	Installation  string `json:"installation,omitempty"` // changes only across unrelated installs
	Reach         string `json:"reach,omitempty"`        // approved network configuration, private to the profile
	Kind          string `json:"kind,omitempty"`         // folder, file, catalogue or shipped
	LockedVersion string `json:"lockedVersion,omitempty"`
	Locked        bool   `json:"locked,omitempty"`
	Maker         bool   `json:"maker,omitempty"` // locked by its maker (seal.go)
	CopyOf        string `json:"copyOf,omitempty"`
	Storage       string `json:"storage,omitempty"`
	// Source: where it was installed from (catalogue.go), to offer what comes after it there.
	Source *source `json:"source,omitempty"`
}

var metaMu sync.Mutex

// Deletion reserves a fresh identity for the next installation of the same id.
func (m appMeta) vacant() bool { return m == (appMeta{Installation: m.Installation}) }

func metaFile(data string) string { return filepath.Join(data, "apps.json") }

func readMetaChecked(data string) (map[string]appMeta, error) {
	out := map[string]appMeta{}
	b, err := readProfileFile(metaFile(data))
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &out); err != nil || out == nil {
		return nil, errors.New("could not verify app settings")
	}
	return out, nil
}
func readMeta(data string) map[string]appMeta {
	m, _ := readMetaChecked(data)
	return m
}

func installationFile(data, id string) string {
	return filepath.Join(revDir(data, id), "webapps-installation")
}

func metaOf(data, id string) appMeta {
	metaMu.Lock()
	defer metaMu.Unlock()
	return checkedMeta(data, id, readMeta(data))
}

// Lists hold revMu for one snapshot. Read the profile once and still
// verify the installation marker and lock of every app separately.
func (s *shell) metaSnapshot() map[string]appMeta {
	metaMu.Lock()
	defer metaMu.Unlock()
	return readMeta(s.data)
}

func checkedMeta(data, id string, all map[string]appMeta) appMeta {
	m := recordIn(data, id, all)
	if !m.Locked {
		// Losing both records cannot turn a maker-locked manifest into a
		// locally editable app. It needs a verified source again.
		if app, err := readApp(appDir(data, id)); err == nil && app.byMaker() {
			return appMeta{Locked: true, Maker: true, Installation: m.Installation}
		}
	}
	return m
}

// recordOf is what the shell keeps of the app, whatever the app.json in its
// folder says: a turn that makes the app can write that one.
func recordOf(data, id string) appMeta {
	metaMu.Lock()
	defer metaMu.Unlock()
	return recordIn(data, id, readMeta(data))
}

func recordIn(data, id string, all map[string]appMeta) appMeta {
	m, ok := all[id]
	if all == nil || m.Maker && !m.Locked {
		return appMeta{Locked: true, Maker: true, Installation: "unavailable"}
	}
	if !appID.MatchString(id) {
		// No app's id, so no app's files to look at (on a disk that ignores
		// case, "App" would be another's), and nothing of an app's changed by it.
		return appMeta{Locked: true, Maker: true, Installation: m.Installation}
	}
	marker, e := readStored(installationFile(data, id), int64(len(m.Installation)))
	needsMarker := m.Installation != "" && m.Kind != ""
	if missing := errors.Is(e, fs.ErrNotExist); (missing && needsMarker) || (!missing && (e != nil || m.Installation == "" || string(marker) != m.Installation)) {
		return appMeta{Locked: true, Maker: true, Installation: "unavailable"}
	}
	if !ok {
		if _, e := os.Stat(sealFile(data, id)); !errors.Is(e, fs.ErrNotExist) {
			return appMeta{Locked: true, Maker: true, Installation: m.Installation}
		}
	}
	return m
}

// setMeta changes what the shell keeps of an app.
func setMeta(data, id string, change func(*appMeta)) error {
	metaMu.Lock()
	defer metaMu.Unlock()
	all, err := readMetaChecked(data)
	if err != nil {
		return err
	}
	m := all[id]
	change(&m)
	if m == (appMeta{}) {
		delete(all, id)
	} else {
		all[id] = m
	}
	b, err := json.MarshalIndent(all, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(metaFile(data), b)
}
