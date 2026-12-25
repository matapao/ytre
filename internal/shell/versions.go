package shell

// An app's versions, kept by content. A version is the app's files as a
// package has them, dot entries left out: a manifest of each file's path,
// SHA-256 and size, sorted by path, whose own SHA-256 is the version's id.
// Each file and each manifest is kept once, by its SHA-256, in the profile's
// blobs (blobs/sha256/<hex>), whichever apps share it. revisions/<id>/log
// lists an app's versions, the oldest first, one JSON line each; it is the
// only part that changes, and only by a line added at its end. An app's
// history from before (a git repository in the same folder) isn't read, and is
// left as it was.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// entry is one file of a version.
type entry struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// logLine is one version in an app's log.
type logLine struct {
	Version string    `json:"version"`
	Message string    `json:"message"`
	At      time.Time `json:"at"`
	Files   int       `json:"files"` // how many files it added, removed or changed
}

const (
	// maxShown is the most of one file's text a version's changes carry, on
	// each side, and maxShownAll the most of all of them together.
	maxShown    = 256 << 10
	maxShownAll = 4 << 20
	// maxLog is the most an app's log may hold, and maxManifest a manifest.
	maxLog      = 64 << 20
	maxManifest = 16 << 20
)

var errNoVersion = errors.New("no such revision")

func blobDir(data string) string     { return filepath.Join(data, "blobs", "sha256") }
func logFile(data, id string) string { return filepath.Join(revDir(data, id), "log") }

// putBlob keeps what r reads in the profile's blobs, once, and says its
// SHA-256 and size. What r reads again, as a file does, is written only when
// no blob has it yet.
func putBlob(profile string, r io.Reader) (string, int64, error) {
	dir := blobDir(profile)
	if rs, ok := r.(io.ReadSeeker); ok {
		h := sha256.New()
		n, err := io.Copy(h, rs)
		if err != nil {
			return "", 0, err
		}
		sum := hex.EncodeToString(h.Sum(nil))
		if _, err := os.Lstat(filepath.Join(dir, sum)); err == nil {
			return sum, n, nil
		}
		if _, err := rs.Seek(0, io.SeekStart); err != nil {
			return "", 0, err
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", 0, err
	}
	tmp, err := os.CreateTemp(dir, ".blob-*")
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), r)
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", 0, err
	}
	sum := hex.EncodeToString(h.Sum(nil))
	to := filepath.Join(dir, sum)
	if _, err := os.Lstat(to); err == nil {
		return sum, n, nil
	}
	return sum, n, os.Rename(tmp.Name(), to)
}

// readBlob is the blob sum, at most limit bytes.
func readBlob(profile, sum string, limit int64) ([]byte, error) {
	if !isSum(sum) {
		return nil, errNoVersion
	}
	return readStored(filepath.Join(blobDir(profile), sum), limit)
}

// manifestOf is the manifest of entries, and its id.
func manifestOf(entries []entry) ([]byte, string) {
	slices.SortFunc(entries, func(a, b entry) int { return strings.Compare(a.Path, b.Path) })
	if entries == nil {
		entries = []entry{}
	}
	b, _ := json.Marshal(entries)
	sum := sha256.Sum256(b)
	return b, hex.EncodeToString(sum[:])
}

// readManifest is the version's files, checked against its id.
func readManifest(profile, version string) ([]entry, error) {
	b, err := readBlob(profile, version, maxManifest)
	if err != nil {
		return nil, errNoVersion
	}
	if sum := sha256.Sum256(b); hex.EncodeToString(sum[:]) != version {
		return nil, fmt.Errorf("version %s is damaged", version)
	}
	var entries []entry
	if err := json.Unmarshal(b, &entries); err != nil {
		return nil, fmt.Errorf("version %s: %w", version, err)
	}
	for i, e := range entries {
		if !fs.ValidPath(e.Path) || e.Path == "." || !isSum(e.SHA256) || e.Size < 0 || i > 0 && entries[i-1].Path >= e.Path {
			return nil, fmt.Errorf("version %s is damaged", version)
		}
	}
	return entries, nil
}

// versionSize is how many bytes the version's files have together, and how many
// files and folders they take at most. It is 0 when the version can't be read.
func versionSize(profile, version string) (n, files uint64) {
	entries, _ := readManifest(profile, version)
	for _, e := range entries {
		n += uint64(max(e.Size, 0))
		files += 1 + uint64(strings.Count(e.Path, "/")) //nolint:gosec // G115: a count is no less than 0
	}
	return n, files
}

// putAhead keeps the files of the app in dir as blobs before a version of them
// is made, and lets go of revMu between them: each is flushed to the disk, and
// every app's page would wait for them all. The version keeps what is missing.
func putAhead(profile, dir string) {
	root, err := confinedRoot(dir)
	if err != nil {
		return
	}
	defer func() { _ = root.Close() }()
	paths, _ := filesOf(root)
	for _, rel := range paths {
		if f, err := appFile(root, rel); err == nil {
			revMu.Lock()
			_, _, _ = putBlob(profile, f)
			revMu.Unlock()
			_ = f.Close()
		}
	}
}

// snapshot keeps the files of the app in dir as blobs in profile, and says
// the version they make. The version's manifest is kept with them.
func snapshot(profile, dir string) ([]entry, string, error) {
	root, err := confinedRoot(dir)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = root.Close() }()
	paths, err := filesOf(root)
	if err != nil {
		return nil, "", err
	}
	entries := make([]entry, 0, len(paths))
	for _, rel := range paths {
		f, err := appFile(root, rel)
		if err != nil {
			return nil, "", err
		}
		sum, size, err := putBlob(profile, f)
		_ = f.Close()
		if err != nil {
			return nil, "", err
		}
		entries = append(entries, entry{Path: rel, SHA256: sum, Size: size})
	}
	m, version := manifestOf(entries)
	if _, _, err := putBlob(profile, bytes.NewReader(m)); err != nil {
		return nil, "", err
	}
	return entries, version, nil
}

// readLog is the app's versions, the oldest first.
func readLog(data, id string) ([]logLine, error) { return readLogFile(logFile(data, id)) }

// readLogFile is the versions a log lists. A last line cut short, by a write
// that never ended, is no version.
func readLogFile(file string) ([]logLine, error) {
	b, err := readStored(file, maxLog)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var lines []logLine
	for raw := range bytes.Lines(b) {
		if !bytes.HasSuffix(raw, []byte("\n")) {
			break
		}
		l, err := logLineOf(file, raw)
		if err != nil {
			return nil, err
		}
		lines = append(lines, l)
	}
	return lines, nil
}

// writeLog writes lines as a log, whole.
func writeLog(file string, lines []logLine) error {
	var b bytes.Buffer
	for _, l := range lines {
		line, err := json.Marshal(l)
		if err != nil {
			return err
		}
		b.Write(line)
		b.WriteByte('\n')
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	return writeAtomic(file, b.Bytes())
}

// appendLog adds l at the end of the app's log, after its last whole line.
func appendLog(data, id string, l logLine) error {
	line, err := json.Marshal(l)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(revDir(data, id), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(logFile(data, id), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	end, err := wholeLines(f)
	if err == nil {
		_, err = f.WriteAt(append(line, '\n'), end)
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// wholeLines is where the last whole line of the log in f ends. A line an
// interrupted write left without its end, no version as readLogFile reads
// it, is cut off, so the next line starts on a line of its own.
func wholeLines(f *os.File) (int64, error) {
	st, err := f.Stat()
	if err != nil {
		return 0, err
	}
	size := st.Size()
	if size == 0 {
		return 0, nil
	}
	if size > maxLog {
		return 0, fmt.Errorf("%s is too long", f.Name())
	}
	var last [1]byte
	if _, err := f.ReadAt(last[:], size-1); err != nil {
		return 0, err
	}
	if last[0] == '\n' {
		return size, nil
	}
	b := make([]byte, size)
	if _, err := f.ReadAt(b, 0); err != nil {
		return 0, err
	}
	end := int64(bytes.LastIndexByte(b, '\n') + 1)
	return end, f.Truncate(end)
}

// historyOf is the file of the app's versions. revMu is held.
func historyOf(data, id string) (string, error) {
	if !appID.MatchString(id) {
		return "", errors.New("no such app")
	}
	return logFile(data, id), nil
}

// logOf is the app's versions. revMu is held.
func logOf(data, id string) ([]logLine, error) {
	file, err := historyOf(data, id)
	if err != nil {
		return nil, err
	}
	return readLogFile(file)
}

// newestOf is the app's newest version, "" before its first. revMu is held.
func newestOf(data, id string) (string, error) {
	file, err := historyOf(data, id)
	if err != nil {
		return "", err
	}
	return lastVersion(file)
}

// tailRead is how much of a log's end lastVersion reads for its last line.
const tailRead = 64 << 10

// lastVersion is the newest version a log lists, read from its end; the
// whole log only when its last line is longer than tailRead.
func lastVersion(file string) (string, error) {
	root, err := confinedRoot(filepath.Dir(file))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }()
	f, err := treeFile(root, filepath.Base(file))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return "", err
	}
	size := st.Size()
	n := min(size, tailRead)
	b := make([]byte, n)
	if _, err := f.ReadAt(b, size-n); err != nil {
		return "", err
	}
	b = b[:bytes.LastIndexByte(b, '\n')+1] // a line cut short is no version
	start := bytes.LastIndexByte(b[:max(len(b)-1, 0)], '\n') + 1
	if start == 0 && n < size {
		lines, err := readLogFile(file)
		if err != nil || len(lines) == 0 {
			return "", err
		}
		return lines[len(lines)-1].Version, nil
	}
	if len(b) == 0 {
		return "", nil
	}
	l, err := logLineOf(file, b[start:])
	return l.Version, err
}

// logLineOf is the version one whole line of the log in file lists.
func logLineOf(file string, raw []byte) (logLine, error) {
	var l logLine
	if err := json.Unmarshal(raw, &l); err != nil || !isSum(l.Version) {
		return logLine{}, fmt.Errorf("%s is damaged", file)
	}
	return l, nil
}

// change is one file a version changed: added (a nil), removed (b nil),
// changed, or moved, the same file in another place.
type change struct{ a, b *entry }

// changesBetween are the files that differ between two versions' files, sorted by
// path. A file removed in one place and added in another, the same, is one,
// moved.
func changesBetween(from, to []entry) []change {
	var out []change
	var removed []*entry
	added := map[string][]int{} // by SHA-256, where in out each added file is
	walkChanges(from, to, func(a, b *entry) {
		switch {
		case a == nil:
			added[b.SHA256] = append(added[b.SHA256], len(out))
			out = append(out, change{nil, b})
		case b == nil:
			removed = append(removed, a)
		default:
			out = append(out, change{a, b})
		}
	})
	for _, r := range removed {
		if at := added[r.SHA256]; len(at) > 0 {
			out[at[0]].a, added[r.SHA256] = r, at[1:]
			continue
		}
		out = append(out, change{r, nil})
	}
	slices.SortFunc(out, func(x, y change) int { return strings.Compare(pathOf(x.a, x.b), pathOf(y.a, y.b)) })
	return out
}

// walkChanges calls each with each path whose file was added (a nil), removed
// (b nil) or changed between from and to, both sorted by path.
func walkChanges(from, to []entry, each func(a, b *entry)) {
	i, j := 0, 0
	for i < len(from) || j < len(to) {
		switch {
		case j == len(to) || i < len(from) && from[i].Path < to[j].Path:
			each(&from[i], nil)
			i++
		case i == len(from) || to[j].Path < from[i].Path:
			each(nil, &to[j])
			j++
		default:
			if from[i].SHA256 != to[j].SHA256 {
				each(&from[i], &to[j])
			}
			i++
			j++
		}
	}
}

// commitTo keeps the app's folder in data as it is now as a version, its
// files in profile's blobs; "" when nothing changed. revMu is held.
func commitTo(profile, data, id, message string) (string, error) {
	newest, err := newestOf(data, id)
	if err != nil {
		return "", err
	}
	entries, version, err := snapshot(profile, appDir(data, id))
	if err != nil {
		return "", err
	}
	var before []entry
	if newest != "" {
		if newest == version {
			return "", nil
		}
		if before, err = readManifest(profile, newest); err != nil {
			return "", err
		}
	}
	l := logLine{Version: version, Message: message, At: time.Now().UTC(), Files: len(changesBetween(before, entries))}
	return version, appendLog(data, id, l)
}

// versionAt is where version is in lines, and the files before it. The same
// files have the same version each time the app goes back to them, so at is the
// time it was saved, or "" for the latest.
func versionAt(profile string, lines []logLine, version, at string) (int, []entry, error) {
	i := len(lines) - 1
	for i >= 0 && (lines[i].Version != version || at != "" && lines[i].At.Format(time.RFC3339Nano) != at) {
		i--
	}
	if !isSum(version) || i < 0 {
		return 0, nil, errNoVersion
	}
	if i == 0 {
		return i, nil, nil
	}
	before, err := readManifest(profile, lines[i-1].Version)
	return i, before, err
}

// shownText is what read finds in a file, or why there is nothing to show: binary,
// or too large for what budget still allows.
func shownText(e *entry, read func(*entry) ([]byte, error), budget *int64) (text string, binary, large bool, err error) {
	if e == nil {
		return "", false, false, nil
	}
	if e.Size > maxShown || e.Size > *budget {
		return "", false, true, nil
	}
	b, err := read(e)
	if err != nil {
		return "", false, false, err
	}
	if bytes.IndexByte(b[:min(len(b), 8000)], 0) >= 0 || !utf8.Valid(b) {
		return "", true, false, nil
	}
	*budget -= int64(len(b))
	return string(b), false, false, nil
}

// fileChange is one file a version changed, with its text before and after
// for the page to compare.
type fileChange struct {
	Path   string `json:"path"`
	From   string `json:"from,omitempty"` // moved from, the same file
	Status string `json:"status"`         // added | removed | changed
	Size   int64  `json:"size"`           // after, or before for one removed
	Binary bool   `json:"binary,omitempty"`
	Large  bool   `json:"large,omitempty"` // too large to show
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

// changesOf are the files version, saved at at, changed from the one before it, each with
// its text when with is true and it fits. revMu is held.
func changesOf(data, id, version, at string, with bool) ([]fileChange, error) {
	lines, err := logOf(data, id)
	if err != nil {
		return nil, err
	}
	_, before, err := versionAt(data, lines, version, at)
	if err != nil {
		return nil, err
	}
	after, err := readManifest(data, version)
	if err != nil {
		return nil, err
	}
	var read func(*entry) ([]byte, error)
	if with {
		read = func(e *entry) ([]byte, error) { return readBlob(data, e.SHA256, e.Size) }
	}
	return shownChanges(changesBetween(before, after), read, read)
}

// compareFolders are the files that make the app in the folder from, "" for
// none, the one in to, each with its text where it fits.
func compareFolders(from, to string) ([]fileChange, error) {
	var before []entry
	var err error
	if from != "" {
		if before, err = entriesOf(from); err != nil {
			return nil, err
		}
	}
	after, err := entriesOf(to)
	if err != nil {
		return nil, err
	}
	in := func(dir string) func(*entry) ([]byte, error) {
		return func(e *entry) ([]byte, error) { return readConfined(dir, e.Path, e.Size) }
	}
	return shownChanges(changesBetween(before, after), in(from), in(to))
}

// entriesOf are the files of the app in dir as a version of them lists them,
// which keeps none of them.
func entriesOf(dir string) ([]entry, error) {
	root, err := confinedRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	var entries []entry
	err = walkFiles(root, notServed, func(rel string, d fs.DirEntry) error {
		if d.IsDir() {
			return nil
		}
		f, err := appFile(root, rel)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		h := sha256.New()
		n, err := io.Copy(h, f)
		entries = append(entries, entry{Path: rel, SHA256: hex.EncodeToString(h.Sum(nil)), Size: n})
		return err
	})
	slices.SortFunc(entries, func(a, b entry) int { return strings.Compare(a.Path, b.Path) })
	return entries, err
}

// shownChanges are the files changed, each with its text before and after, as
// those two read it, where it fits; without them, with none.
func shownChanges(changed []change, before, after func(*entry) ([]byte, error)) ([]fileChange, error) {
	budget := int64(maxShownAll)
	out := make([]fileChange, 0, len(changed))
	for _, p := range changed {
		fc := fileChange{Path: pathOf(p.a, p.b), Status: "changed"}
		switch {
		case p.a == nil:
			fc.Status, fc.Size = "added", p.b.Size
		case p.b == nil:
			fc.Status, fc.Size = "removed", p.a.Size
		default:
			fc.Size = p.b.Size
			if p.a.Path != p.b.Path {
				fc.From = p.a.Path
			}
		}
		if before != nil && (fc.From == "" || p.a.SHA256 != p.b.SHA256) {
			var bin1, bin2, big1, big2 bool
			var err error
			if fc.Before, bin1, big1, err = shownText(p.a, before, &budget); err != nil {
				return nil, err
			}
			if fc.After, bin2, big2, err = shownText(p.b, after, &budget); err != nil {
				return nil, err
			}
			fc.Binary = bin1 || bin2
			fc.Large = !fc.Binary && (big1 || big2)
			if fc.Binary || fc.Large {
				fc.Before, fc.After = "", ""
			}
		}
		out = append(out, fc)
	}
	return out, nil
}

// pathOf is the path of a file after a change, or before it when it went.
func pathOf(a, b *entry) string {
	if b != nil {
		return b.Path
	}
	return a.Path
}

// putFiles writes the files of version into dir.
func putFiles(profile, version, dir string) error {
	entries, err := readManifest(profile, version)
	if err != nil {
		return err
	}
	for _, e := range entries {
		to := filepath.Join(dir, filepath.FromSlash(e.Path))
		if dotted(e.Path) || !strings.HasPrefix(to, dir+string(filepath.Separator)) {
			return fmt.Errorf("a file outside the app: %s", e.Path)
		}
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil { //nolint:gosec // an app's folders hold its page, served as web files
			return err
		}
		f, err := os.Open(filepath.Join(blobDir(profile), e.SHA256))
		if err != nil {
			return fmt.Errorf("version %s is missing %s", version, e.Path)
		}
		err = writeFile(to, f)
		_ = f.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// collectBlobs removes each blob that no app's version names any more, as
// after an app and its history are gone. What a transaction moved aside
// (swap.go) still counts. revMu is held, for reading at least: whatever writes
// a blob holds it alone.
func collectBlobs(data string) error {
	dirs, err := os.ReadDir(filepath.Join(data, "revisions"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	kept := map[string]bool{}
	for _, d := range dirs {
		if id, _ := strings.CutSuffix(d.Name(), ".previous"); !d.IsDir() || !appID.MatchString(id) {
			continue
		}
		lines, err := readLogFile(filepath.Join(data, "revisions", d.Name(), "log"))
		if err != nil {
			return err
		}
		for _, l := range lines {
			if kept[l.Version] {
				continue
			}
			entries, err := readManifest(data, l.Version)
			if err != nil {
				return err
			}
			kept[l.Version] = true
			for _, e := range entries {
				kept[e.SHA256] = true
			}
		}
	}
	blobs, err := os.ReadDir(blobDir(data))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, b := range blobs {
		if name := b.Name(); !kept[name] && (isSum(name) || strings.HasPrefix(name, ".blob-")) {
			if err := os.Remove(filepath.Join(blobDir(data), name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
	}
	return nil
}

// logLength is the length of the app's log, -1 when it has none.
func logLength(data, id string) (int64, error) {
	st, err := os.Lstat(logFile(data, id))
	if errors.Is(err, fs.ErrNotExist) {
		return -1, nil
	}
	if err != nil {
		return 0, err
	}
	return st.Size(), nil
}

// restoreLog puts the app's log back to n bytes, or none for -1.
func restoreLog(data, id string, n int64) error {
	if n < 0 {
		if err := os.Remove(logFile(data, id)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	return os.Truncate(logFile(data, id), n)
}
