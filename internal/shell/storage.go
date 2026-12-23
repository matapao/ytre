package shell

// An app's storage. An app is always on this computer; the person may also
// keep it in a place of their own choosing: for now a folder, which may be a
// disk, or a folder their own cloud keeps in step (Google Drive, iCloud Drive,
// OneDrive, Dropbox, Jottacloud). After it changes, the app is kept there as it
// is: its files, its document and its folders' files.
//
// What goes there is plain files. Each file is stored once, named by its
// content's SHA-256 (files/ab/abcd…); each time the app is kept is a small JSON
// list of those names (kept/<time>-<computer>.json). Nothing there is ever
// changed, only added and, when old enough, removed, so a folder kept in step
// between computers never holds half of anything, and a slow disk is enough.

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/matapao/ytre/internal/identity"
	"github.com/matapao/ytre/internal/jsonutil"
)

const (
	maxBackupBytes int64 = 4 << 30
	maxBackupIndex       = 16 << 20
	keepAfter            = 20 * time.Second   // a change is kept this long after the last one,
	keepAgain            = 10 * time.Minute   // or this long after the first, and one that couldn't be is tried again after this
	keepNewest           = 100                // this many times kept, per computer, stay
	removeAfter          = 7 * 24 * time.Hour // a file nothing lists any more goes when this old
)

var (
	keptName = regexp.MustCompile(`^[0-9]{8}T[0-9]{6}Z-(?:[0-9]{9}-[0-9a-f]{32}-)?[a-z0-9-]{1,40}\.json$`)

	errNotHere  = errors.New("not all of it is in the folder yet: if it's in a cloud, let it finish syncing and try again")
	errFileName = errors.New("this computer can't bring back a file by this name")
)

// localFolder is a folder on this computer, which nothing outside it is reached through.
type localFolder struct {
	root *os.Root
	room func(n uint64) error // whether n more bytes may be written there; nil when the person asked
}

func openFolder(dir string) (*localFolder, error) {
	if !filepath.IsAbs(dir) {
		return nil, errors.New("a folder is a whole path, from the top")
	}
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		return nil, fmt.Errorf("there's no folder at %s", dir)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	return &localFolder{root: root}, nil
}

func (f *localFolder) has(name string) bool {
	_, err := f.root.Stat(name)
	return err == nil
}

// blob is where the file whose content has the SHA-256 sum is stored.
func blob(sum string) string { return "files/" + sum[:2] + "/" + sum }

// reuse says whether the file whose content is sum is there, whole. One
// can have been damaged after it was stored: only a whole one is reused, and
// one that isn't is written again. Its age is what keeps it while a snapshot
// that lists it may still be syncing from another computer: reused, it is as
// new as the snapshot (renewed at most twice a grace period).
func (f *localFolder) reuse(sum string) (bool, error) {
	file, err := treeFile(f.root, blob(sum))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	h := sha256.New()
	_, err = io.Copy(h, io.LimitReader(file, maxBackupBytes+1))
	info, statErr := file.Stat()
	if err = errors.Join(err, statErr, file.Close()); err != nil || hex.EncodeToString(h.Sum(nil)) != sum {
		return false, err
	}
	if time.Since(info.ModTime()) > removeAfter/2 {
		now := time.Now()
		return true, f.root.Chtimes(blob(sum), now, now)
	}
	return true, nil
}

// put stores what r reads, by its SHA-256, unless a whole copy is there.
func (f *localFolder) put(r io.Reader) (string, error) {
	if err := f.root.MkdirAll("files", 0o700); err != nil {
		return "", err
	}
	tmp := "files/.adding-" + randID()
	out, err := f.root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	if f.room != nil {
		r = whileRoom{r, f.room}
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(out, h), r)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	sum := hex.EncodeToString(h.Sum(nil))
	if err == nil {
		var whole bool
		if whole, err = f.reuse(sum); whole && err == nil {
			return sum, f.root.Remove(tmp)
		}
	}
	if err == nil {
		err = f.root.MkdirAll(path.Dir(blob(sum)), 0o700)
	}
	if err == nil {
		err = f.root.Rename(tmp, blob(sum))
	}
	if err != nil {
		_ = f.root.Remove(tmp)
		return "", err
	}
	return sum, nil
}

// store is put for what is known by its SHA-256 already: r is read only when
// no whole copy is there, which most files have from the last time.
func (f *localFolder) store(sum string, r io.Reader) (string, error) {
	if whole, err := f.reuse(sum); err != nil || whole {
		return sum, err
	}
	return f.put(r)
}

func (f *localFolder) read(name string) ([]byte, error) {
	file, err := treeFile(f.root, path.Clean(name))
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	return readLimit(file, maxBackupIndex)
}

func (f *localFolder) list(dir string) ([]fs.DirEntry, error) {
	list, err := fs.ReadDir(f.root.FS(), dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return list, err
}

func (f *localFolder) remove(name string) error { return f.root.Remove(name) }
func (f *localFolder) close() error             { return f.root.Close() }

func (f *localFolder) write(name string, b []byte) error {
	if f.room != nil {
		if err := f.room(uint64(len(b))); err != nil {
			return err
		}
	}
	if err := f.root.MkdirAll(path.Dir(name), 0o700); err != nil {
		return err
	}
	tmp := name + ".adding-" + randID()
	if err := f.root.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := f.root.Rename(tmp, name); err != nil {
		_ = f.root.Remove(tmp)
		return err
	}
	return nil
}

// clearAdding removes what a put or a write that stopped was adding to dir,
// once it is too old to be another computer's, still going.
func (f *localFolder) clearAdding(dir string) {
	list, _ := f.list(dir)
	for _, e := range list {
		if !strings.Contains(e.Name(), ".adding-") {
			continue
		}
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > removeAfter {
			_ = f.remove(dir + "/" + e.Name())
		}
	}
}

// keptApp is one time an app was kept: what each of its files was.
type keptApp struct {
	Lineage  string            `json:"lineage,omitempty"`
	App      string            `json:"app"`
	Name     string            `json:"name"`
	Version  string            `json:"version,omitempty"`
	Revision string            `json:"revision,omitempty"`
	At       time.Time         `json:"at"`
	Owner    string            `json:"owner,omitempty"`
	Computer string            `json:"computer"`
	Files    map[string]string `json:"files"`              // the app's own files, path → SHA-256
	Document string            `json:"document,omitempty"` // its document
	Folders  map[string]string `json:"folders,omitempty"`  // its folders' files, folder/path → SHA-256
}

func (k keptApp) same(o keptApp) bool {
	return k.App == o.App && k.belongs(o.Owner, o.Lineage) && k.Computer == o.Computer && k.Document == o.Document && maps.Equal(k.Files, o.Files) && maps.Equal(k.Folders, o.Folders)
}

func (k keptApp) belongs(owner, lineage string) bool {
	return k.Owner == owner && k.Lineage == lineage
}

// keptView is a time an app was kept, as the person sees it.
type keptView struct {
	Foreign  bool      `json:"foreign,omitempty"`
	AppName  string    `json:"appName,omitempty"`
	Name     string    `json:"name"`
	At       time.Time `json:"at"`
	Computer string    `json:"computer"`
	Files    int       `json:"files"`
	Here     bool      `json:"here"` // kept by this computer
}

// keepStatus is how keeping an app went last.
type keepStatus struct {
	At    time.Time `json:"at"`
	Error string    `json:"error,omitempty"`
}

type storage struct {
	s        *shell
	computer string
	owner    string
	now      func() time.Time
	delay    time.Duration

	// mu is held as a backup is made or brought back, and as an app is
	// installed or deleted: one at a time. That can take minutes, so it is
	// taken before the turn lock and revMu, never by one that holds either.
	mu sync.Mutex

	tmu    sync.Mutex
	timers map[string]keepTimer
	last   map[string]keepStatus
}

// keepTimer is a backup to come, of what changed since.
type keepTimer struct {
	*time.Timer
	since time.Time
}

func newStorage(s *shell) *storage {
	// A profile can share a host name with another machine. Keep old backups
	// safe when the data folder moves or its credentials are rotated.
	identity := s.data + "\x00" + s.token
	if s.profile != "" {
		identity = s.profile
	}
	key := sha256.Sum256([]byte("snapshot owner\x00" + identity))
	return &storage{s: s, computer: computerName(), owner: hex.EncodeToString(key[:16]), now: time.Now, delay: keepAfter,
		timers: map[string]keepTimer{}, last: map[string]keepStatus{}}
}

// isSum says whether s is a SHA-256 in lower-case hex, as a blob is named.
func isSum(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range []byte(s) {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// computerName is this computer's name, as a file's name may carry it.
func computerName() string {
	host, _ := os.Hostname()
	return labelOf(host)
}

// labelOf is a host name as a DNS label: lower-case letters, digits and
// dashes, at most 40, without its domain.
func labelOf(host string) string {
	host, _, _ = strings.Cut(strings.ToLower(host), ".")
	b := []byte{}
	for _, c := range []byte(host) {
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' {
			b = append(b, c)
		} else if len(b) > 0 && b[len(b)-1] != '-' {
			b = append(b, '-')
		}
	}
	name := strings.Trim(string(b[:min(len(b), 40)]), "-")
	if name == "" {
		return "computer"
	}
	return name
}

// changed says an app changed: it is kept a while after its last change, and
// one that keeps changing a while after the first.
func (st *storage) changed(id string) {
	if id == "" || metaOf(st.s.data, id).Storage == "" {
		return
	}
	st.tmu.Lock()
	defer st.tmu.Unlock()
	now := st.now()
	t, waits := st.timers[id]
	if waits && !t.Stop() {
		return // it is due, waits for another backup, and reads the app after this change
	}
	if !waits {
		t.since = now
	}
	st.keepAfterLocked(id, t.since, min(st.delay, t.since.Add(keepAgain).Sub(now)))
}

// keepAfterLocked keeps the app after wait, unless it changes before that. If
// it can't be kept, the person is told, once, and it is tried again. That an app
// was saved meanwhile isn't told. tmu is held.
func (st *storage) keepAfterLocked(id string, since time.Time, wait time.Duration) {
	t := keepTimer{since: since}
	t.Timer = time.AfterFunc(wait, func() {
		st.mu.Lock()
		defer st.mu.Unlock()
		st.tmu.Lock()
		if st.timers[id].Timer != t.Timer {
			st.tmu.Unlock()
			return
		}
		delete(st.timers, id)
		told := st.last[id].Error != ""
		st.tmu.Unlock()
		err := st.keepLocked(id, "")
		if err == nil {
			return
		}
		if !told && !errors.Is(err, errChanged) {
			app, _ := st.s.installed(id)
			name := cmp.Or(app.Name, id)
			st.s.note(activity{Kind: "app", App: id, Text: fmt.Sprintf("Couldn't keep %s in its folder: %v", name, err), What: "notKept", With: []string{name, err.Error()}})
		}
		st.tmu.Lock()
		defer st.tmu.Unlock()
		if _, waits := st.timers[id]; !waits { // it didn't change meanwhile
			st.keepAfterLocked(id, st.now(), keepAgain)
		}
	})
	st.timers[id] = t
}

func (st *storage) status(id string) keepStatus {
	st.tmu.Lock()
	defer st.tmu.Unlock()
	return st.last[id]
}

// keep keeps the app in its storage (or in folder, when given) as it is now,
// unless the newest kept there is the same.
func (st *storage) keep(id, folder string) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.keepLocked(id, folder)
}

func (st *storage) keepLocked(id, folder string) error {
	chosen := metaOf(st.s.data, id).Storage
	alone := folder == "" // after a change, with nobody asking
	if alone {
		folder = chosen
	}
	if folder == "" {
		return nil
	}
	lineage, revision := st.lineage(id), head(st.s.data, id)
	err := st.keepIn(id, folder, alone)
	if err != nil && (st.lineage(id) != lineage || head(st.s.data, id) != revision) {
		return errChanged // whatever it couldn't read, it was the app from before
	}
	if err != nil && folder != chosen || errors.Is(err, errChanged) {
		return err // the one it is kept in is as it was
	}
	st.tmu.Lock()
	st.last[id] = keepStatus{At: time.Now().UTC(), Error: errText(err)}
	st.tmu.Unlock()
	return err
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// Older catalogues kept the profile only in Owner. Preserve their hash on
// the original installation. A replacement always has its own generation.
func (st *storage) lineage(id string) string {
	m := metaOf(st.s.data, id)
	identity := []string{st.owner, id, m.Kind, m.Installation}
	if m.Source != nil {
		if st.s.profile == "" && m.Installation == "" {
			identity = []string{"catalogue", id}
		}
		identity = append(identity, m.Source.From, m.Source.ID)
	}
	b, _ := json.Marshal(identity)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func (st *storage) keepIn(id, folder string, alone bool) error {
	lineage := st.lineage(id)
	app, ok := st.s.verifiedApp(id)
	if !ok {
		return errors.New("no such app")
	}
	p, err := st.destination(folder, id)
	if err != nil {
		return err
	}
	defer func() { _ = p.close() }()
	if alone {
		p.room = func(n uint64) error { return st.s.room(folder, n, onePath) }
	}
	k := keptApp{Lineage: lineage, App: id, Name: app.Name, Version: app.Version, Revision: head(st.s.data, id),
		At: st.now().UTC(), Owner: st.owner, Computer: st.computer, Files: map[string]string{}}
	budget := snapshotLimit{bytes: maxBackupBytes, entries: maxAppEntries}
	if err := budget.add(p, appDir(st.s.data, id), notServed, k.Files); err != nil {
		return err
	}
	folders := map[string]string{}
	if err := budget.add(p, filepath.Join(st.s.data, "folders", id), dotted, folders); err != nil {
		return err
	}
	if err := validateKeptFolders(folders); err != nil {
		return err
	}
	k.Folders = folders
	doc := filepath.Join(st.s.data, "state", id+".json")
	if b, err := readStored(doc, min(budget.bytes, int64(maxState))); err == nil {
		if !json.Valid(b) {
			return errors.New("the document cannot be restored")
		}
		sum := sha256.Sum256(b)
		k.Document, err = p.store(hex.EncodeToString(sum[:]), bytes.NewReader(b))
		if err != nil {
			return err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	list, err := keptList(p)
	if err != nil {
		return err
	}
	// Other computers may have saved since this profile's last backup.
	// Duplicates must not push distinct recovery points out of retention.
	for _, entry := range list {
		newest, err := readKept(p, entry.Name())
		if err != nil || !newest.belongs(k.Owner, lineage) || newest.Computer != k.Computer {
			continue
		}
		if newest.same(k) {
			return nil
		}
		break
	}
	b, err := json.MarshalIndent(k, "", "  ")
	if err != nil {
		return err
	}
	if len(b) > maxBackupIndex {
		return errors.New("the backup index is too large to restore")
	}
	if st.lineage(id) != lineage || head(st.s.data, id) != k.Revision {
		return errChanged
	}
	if err := p.write("kept/"+k.At.Format("20060102T150405Z")+fmt.Sprintf("-%09d-%s-%s.json", k.At.Nanosecond(), randID(), st.computer), b); err != nil {
		return err
	}
	return st.tidy(p, list, lineage)
}

// snapshotLimit is what a time kept may still hold, so it can be brought back.
type snapshotLimit struct {
	bytes   int64
	entries int
}

// add stores every file below dir, by its path below dir, but links and what
// a name that leftOut says holds. It is errChanged when one of them, or a folder
// they are in, goes meanwhile.
func (st *snapshotLimit) add(p *localFolder, dir string, leftOut func(name string) bool, into map[string]string) error {
	root, err := confinedRoot(dir)
	if errors.Is(err, fs.ErrNotExist) && filepath.Base(filepath.Dir(dir)) == "folders" {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	var kept error // or why a file isn't
	err = walkFiles(root, leftOut, func(rel string, d fs.DirEntry) error {
		if d.IsDir() {
			return nil
		}
		if err := st.addFile(p, root, rel, into); err != nil {
			kept = fmt.Errorf("%s: %w", rel, err)
		}
		return kept
	})
	if kept == nil && errors.Is(err, fs.ErrNotExist) {
		return errChanged
	}
	return err
}

// addFile reads the file once to know it, and again only to store it when
// the place doesn't hold it already.
func (st *snapshotLimit) addFile(p *localFolder, root *os.Root, rel string, into map[string]string) error {
	if !validSnapshotPath(rel) {
		return errFileName
	}
	f, err := treeFile(root, rel)
	if errors.Is(err, fs.ErrNotExist) {
		return errChanged
	}
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if st.entries <= 0 || info.Size() > st.bytes {
		return errors.New("the file cannot be restored within the backup limits")
	}
	st.bytes -= info.Size()
	st.entries--
	h := sha256.New()
	if _, err := io.Copy(h, io.LimitReader(f, info.Size()+1)); err != nil {
		return err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	sum := hex.EncodeToString(h.Sum(nil))
	stored, err := p.store(sum, io.LimitReader(f, info.Size()+1))
	if err != nil {
		return err
	}
	after, err := f.Stat()
	if err != nil || stored != sum || !os.SameFile(info, after) || info.Size() != after.Size() || !info.ModTime().Equal(after.ModTime()) {
		return errors.New("file changed while saving")
	}
	into[rel] = sum
	return nil
}

// tidy removes what this computer kept beyond the newest, and then the files
// nothing lists any more that are old enough not to be another computer's,
// still on its way.
func (st *storage) tidy(p *localFolder, list []fs.DirEntry, lineage string) error {
	p.clearAdding("files")
	p.clearAdding("kept")
	mine := 1 // the one just kept
	removed := false
	for _, e := range list {
		snapshot, err := readKept(p, e.Name())
		if err != nil || snapshot.Computer != st.computer || !snapshot.belongs(st.owner, lineage) {
			continue
		}
		if mine++; mine > keepNewest {
			if err := p.remove("kept/" + e.Name()); err != nil {
				return err
			}
			removed = true
		}
	}
	if !removed {
		return nil
	}
	used := map[string]bool{}
	list, err := keptList(p)
	if err != nil {
		return err
	}
	for _, e := range list {
		k, err := readKept(p, e.Name())
		if err != nil {
			used = nil // An unreadable snapshot could reference any blob.
			break
		}
		for _, sum := range k.Files {
			used[sum] = true
		}
		for _, sum := range k.Folders {
			used[sum] = true
		}
		used[k.Document] = true
	}
	if used == nil {
		return nil
	}
	dirs, err := p.list("files")
	if err != nil {
		return err
	}
	for _, d := range dirs {
		if !d.IsDir() { // what a put is adding
			continue
		}
		files, err := p.list("files/" + d.Name())
		if err != nil {
			return err
		}
		for _, f := range files {
			if !isSum(f.Name()) || used[f.Name()] {
				continue
			}
			if info, err := f.Info(); err == nil && time.Since(info.ModTime()) > removeAfter {
				if err := p.remove("files/" + d.Name() + "/" + f.Name()); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// keptList is every time the app was kept in the place, the newest first.
func keptList(p *localFolder) ([]fs.DirEntry, error) {
	all, err := p.list("kept")
	if err != nil {
		return nil, err
	}
	list := slices.DeleteFunc(all, func(e fs.DirEntry) bool { return !keptName.MatchString(e.Name()) })
	slices.SortFunc(list, func(a, b fs.DirEntry) int { return strings.Compare(b.Name(), a.Name()) })
	return list, nil
}

func readKept(p *localFolder, name string) (keptApp, error) {
	var k keptApp
	b, err := p.read("kept/" + name)
	if err == nil {
		err = jsonutil.DecodeObject(b, &k)
	}
	return k, err
}

// kept is every time the app was kept in its storage, the newest first.
func (st *storage) kept(id string) ([]keptView, error) {
	folder := metaOf(st.s.data, id).Storage
	if folder == "" {
		return []keptView{}, nil
	}
	p, err := st.destination(folder, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = p.close() }()
	list, err := keptList(p)
	if err != nil {
		return nil, err
	}
	lineage := st.lineage(id)
	out := []keptView{}
	for _, e := range list {
		if k, err := readKept(p, e.Name()); err == nil {
			out = append(out, keptView{Foreign: !k.belongs(st.owner, lineage), AppName: k.Name, Name: e.Name(), At: k.At, Computer: k.Computer, Files: len(k.Files) + len(k.Folders),
				Here: k.Computer == st.computer && k.Owner == st.owner})
		}
	}
	return out, nil
}

// ------------------------------------------------------------ places ---

// storagePlace is a folder found on this computer that the person may know by
// its kind: a cloud's folder, or their documents.
type storagePlace struct {
	Kind string `json:"kind"` // icloud | google | onedrive | dropbox | box | jottacloud | nextcloud | documents | cloud
	Name string `json:"name"` // the cloud's own name for it, when there is one
	Path string `json:"path"`
}

// places are the folders found here that clouds keep in step, and the person's documents.
func places() []storagePlace {
	home, err := os.UserHomeDir()
	if err != nil {
		return []storagePlace{}
	}
	out := []storagePlace{}
	isDir := func(p string) bool {
		st, err := os.Stat(p)
		return err == nil && st.IsDir()
	}
	add := func(kind, name, p string) {
		if isDir(p) && !slices.ContainsFunc(out, func(x storagePlace) bool { return x.Path == p }) {
			out = append(out, storagePlace{Kind: kind, Name: name, Path: p})
		}
	}
	add("icloud", "", filepath.Join(home, "Library", "Mobile Documents", "com~apple~CloudDocs"))
	add("icloud", "", filepath.Join(home, "iCloudDrive"))
	// macOS keeps every other cloud's folder in ~/Library/CloudStorage, one per account.
	clouds, _ := os.ReadDir(filepath.Join(home, "Library", "CloudStorage"))
	for _, c := range clouds {
		dir := filepath.Join(home, "Library", "CloudStorage", c.Name())
		provider, account, _ := strings.Cut(c.Name(), "-")
		kind := cloudKind(provider)
		if kind != "google" {
			if kind == "cloud" {
				account = provider // a cloud known here only by its own name
			}
			add(kind, account, dir)
			continue
		}
		// Google Drive's account folder holds My Drive and the shared drives, by names in the person's language.
		inside, _ := os.ReadDir(dir)
		for _, d := range inside {
			if d.IsDir() && !strings.HasPrefix(d.Name(), ".") {
				add("google", d.Name(), filepath.Join(dir, d.Name()))
			}
		}
	}
	// Elsewhere, a cloud's folder is in the home folder: "OneDrive - Company", "Dropbox", "Jottacloud".
	others, _ := os.ReadDir(home)
	for _, d := range others {
		name := d.Name()
		provider, account, _ := strings.Cut(name, " - ")
		if kind := cloudKind(provider); d.IsDir() && kind != "cloud" && kind != "google" {
			add(kind, account, filepath.Join(home, name))
		}
	}
	// Google Drive on Windows is a drive of its own.
	if filepath.Separator == '\\' {
		for c := 'D'; c <= 'Z'; c++ {
			add("google", "My Drive", string(c)+`:\My Drive`)
		}
	}
	add("documents", "", filepath.Join(home, "Documents"))
	return out
}

func cloudKind(provider string) string {
	switch strings.ToLower(provider) {
	case "googledrive":
		return "google"
	case "onedrive":
		return "onedrive"
	case "dropbox":
		return "dropbox"
	case "box":
		return "box"
	case "jottacloud", "jotta":
		return "jottacloud"
	case "nextcloud":
		return "nextcloud"
	}
	return "cloud"
}

// ------------------------------------------------------------ routes ---

func (s *shell) storageRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /shell/apps/{id}/storage", s.guard(personOnly(func(w http.ResponseWriter, r *http.Request) {
		app, ok := s.installed(r.PathValue("id"))
		if !ok {
			writeJSON(w, 404, map[string]any{"error": "no such app"})
			return
		}
		out := map[string]any{"folder": metaOf(s.data, app.ID).Storage, "places": places(), "computer": s.storage.computer}
		if last := s.storage.status(app.ID); !last.At.IsZero() {
			out["last"] = last
		}
		kept, err := s.storage.kept(app.ID)
		if err != nil {
			out["error"] = err.Error()
		}
		out["kept"] = kept
		writeJSON(w, 200, out)
	})))
	mux.HandleFunc("PUT /shell/apps/{id}/storage", s.guard(personOnly(func(w http.ResponseWriter, r *http.Request) {
		app, ok := s.installed(r.PathValue("id"))
		if !ok {
			writeJSON(w, 404, map[string]any{"error": "no such app"})
			return
		}
		var body struct {
			Folder *string `json:"folder"`
		}
		if !readObject(w, r, 1<<16, &body) {
			return
		}
		if body.Folder == nil {
			writeJSON(w, 400, map[string]any{"error": `the body is {"folder": "<a folder>" | ""}`})
			return
		}
		folder := strings.TrimSpace(*body.Folder)
		lineage := s.storage.lineage(app.ID)
		if folder != "" {
			folder = filepath.Clean(folder)
			// It is kept there once before it is the app's storage: a folder it can't be kept in isn't one.
			if err := s.storage.keep(app.ID, folder); err != nil {
				writeJSON(w, 400, map[string]any{"error": err.Error()})
				return
			}
		}
		s.edit(w, r, app.ID, func() (int, any) {
			if s.storage.lineage(app.ID) != lineage {
				return 409, "the app was replaced, reload it"
			}
			if err := setMeta(s.data, app.ID, func(m *appMeta) { m.Storage = folder }); err != nil {
				return 500, err
			}
			return 200, map[string]any{"folder": folder}
		})
	})))
	mux.HandleFunc("POST /shell/apps/{id}/storage/review", s.guard(personOnly(s.restoreBackup(true))))
	mux.HandleFunc("POST /shell/apps/{id}/storage/back", s.guard(personOnly(s.restoreBackup(false))))
}

func (st *storage) flush() error {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.tmu.Lock()
	var ids []string
	for id, t := range st.timers {
		t.Stop()
		ids = append(ids, id)
		delete(st.timers, id)
	}
	st.tmu.Unlock()
	var err error
	for _, id := range ids {
		err = errors.Join(err, st.keepLocked(id, ""))
	}
	return err
}

func validateKeptFolders(folders map[string]string) error {
	for rel := range folders {
		name, _, _ := strings.Cut(rel, "/")
		if !validSnapshotPath(rel) || !folderName.MatchString(name) {
			return fmt.Errorf("%s: %w", rel, errFileName)
		}
	}
	return nil
}

func validSnapshotPath(rel string) bool {
	return treePath(rel) && rel != "." && !slices.ContainsFunc(strings.Split(rel, "/"), func(part string) bool { return strings.EqualFold(part, ".git") })
}

// Compare real directories including aliases through symbolic links.
func inside(parent, child string) (bool, error) {
	p, err := os.Stat(parent)
	if err != nil {
		return false, err
	}
	child, err = filepath.Abs(child)
	if err != nil {
		return false, err
	}
	child, err = filepath.EvalSymlinks(child)
	if err != nil {
		return false, err
	}
	for {
		info, err := os.Stat(child)
		if err != nil {
			return false, err
		}
		if os.SameFile(p, info) {
			return true, nil
		}
		next := filepath.Dir(child)
		if next == child {
			return false, nil
		}
		child = next
	}
}

func (st *storage) destination(dir, id string) (*localFolder, error) {
	if !appID.MatchString(id) {
		return nil, fs.ErrInvalid
	}
	parent, err := openFolder(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = parent.close() }()
	if nested, err := inside(st.s.data, dir); err != nil || nested {
		return nil, errors.New(identity.Say("choose a backup folder outside the {product} data folder"))
	}
	// The profile itself can also be inside a cloud folder.
	dst := filepath.Join(dir, identity.This.Name)
	if _, err := os.Lstat(dst); err == nil {
		if nested, err := inside(dst, st.s.data); err != nil || nested {
			return nil, errors.New("backup and data folders overlap")
		}
		if nested, err := inside(st.s.data, dst); err != nil || nested {
			return nil, errors.New("backup and data folders overlap")
		}
	}
	ours, err := parent.subfolder(identity.This.Name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = ours.close() }()
	return ours.subfolder(id)
}

// A link to another app's backup must not let pruning reach that app.
func (parent *localFolder) subfolder(name string) (*localFolder, error) {
	if err := parent.root.Mkdir(name, 0700); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, err
	}
	info, err := parent.root.Lstat(name)
	if err != nil || !info.IsDir() {
		return nil, errors.New("choose a real directory for backups")
	}
	root, err := parent.root.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	actual, err := root.Stat(".")
	if err != nil || !os.SameFile(info, actual) {
		_ = root.Close()
		return nil, errors.New("the backup folder changed")
	}
	return &localFolder{root: root}, nil
}
