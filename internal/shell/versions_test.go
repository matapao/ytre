package shell

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-billy/v5/osfs"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/cache"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/storage/filesystem"
)

// blobs are the names in the profile's blobs.
func blobs(t *testing.T, data string) []string {
	t.Helper()
	entries, err := os.ReadDir(blobDir(data))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func sum(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// A version is a manifest of each file's path, SHA-256 and size, named by its
// own SHA-256; each file is kept once, whichever app has it; the log grows by
// a line and reads a line cut short as no version, which the next version's
// line takes the place of.
func TestVersionsByContent(t *testing.T) {
	e := newShell(t)
	lines, err := readLog(e.data, "demo")
	if err != nil || len(lines) != 1 || lines[0].Message != "Installed Demo 1.0.0" || lines[0].Files != 3 {
		t.Fatalf("the first version: %v %+v", err, lines)
	}
	manifest, err := readBlob(e.data, lines[0].Version, -1)
	if err != nil || sum(string(manifest)) != lines[0].Version {
		t.Fatalf("the version's id is its manifest's SHA-256: %v", err)
	}
	var entries []entry
	if err := json.Unmarshal(manifest, &entries); err != nil || len(entries) != 3 {
		t.Fatalf("manifest %s", manifest)
	}
	if page := entries[2]; page.Path != "index.html" || page.SHA256 != sum("<p>demo</p>") || page.Size != int64(len("<p>demo</p>")) {
		t.Fatalf("the page's entry: %+v", page)
	}
	if rev, err := commitApp(e.data, "demo", "nothing"); err != nil || rev != "" {
		t.Fatalf("nothing changed, and a version: %q %v", rev, err)
	}
	before := len(blobs(t, e.data))
	backupWrite(t, filepath.Join(appDir(e.data, "demo"), "same.html"), "<p>demo</p>")
	backupWrite(t, filepath.Join(appDir(e.data, "demo"), ".hidden"), "not the app's")
	rev, err := commitApp(e.data, "demo", "A second page")
	if err != nil || !sumName.MatchString(rev) {
		t.Fatal(rev, err)
	}
	if got := len(blobs(t, e.data)); got != before+1 {
		t.Fatalf("a file kept again, or the manifest not kept: %d blobs, then %d", before, got)
	}
	files, err := changes(e.data, "demo", rev, true)
	if err != nil || len(files) != 1 || files[0].Path != "same.html" || files[0].Status != "added" || files[0].After != "<p>demo</p>" {
		t.Fatalf("what the second version changed: %v %+v", err, files)
	}
	f, err := os.OpenFile(logFile(e.data, "demo"), os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(`{"version":"` + strings.Repeat("a", 64))
	_ = f.Close()
	if head(e.data, "demo") != rev {
		t.Fatal("a line cut short counts")
	}
	backupWrite(t, filepath.Join(appDir(e.data, "demo"), "after.html"), "<p>after</p>")
	third, err := commitApp(e.data, "demo", "After a line cut short")
	if all, rerr := readLog(e.data, "demo"); err != nil || rerr != nil || len(all) != 3 || all[2].Version != third {
		t.Fatalf("the version after a line cut short: %v %v %+v", err, rerr, all)
	}
	if _, err := changes(e.data, "demo", lines[0].Version[:63]+"x", true); !errors.Is(err, errNoVersion) {
		t.Fatalf("a name that isn't a version: %v", err)
	}
	if _, err := changes(e.data, "other", rev, true); err == nil {
		t.Fatal("another app's version")
	}
}

// What a version changed carries each file's text for the page to compare,
// except what isn't text or is too large; a file moved, the same, is one.
func TestChangedFiles(t *testing.T) {
	e := newShell(t)
	dir := appDir(e.data, "demo")
	if err := os.Rename(filepath.Join(dir, "icon.svg"), filepath.Join(dir, "icon2.svg")); err != nil {
		t.Fatal(err)
	}
	backupWrite(t, filepath.Join(dir, "data.bin"), "a\x00b")
	backupWrite(t, filepath.Join(dir, "big.txt"), strings.Repeat("x", maxShown+1))
	backupWrite(t, filepath.Join(dir, "index.html"), "<p>demo</p>\n<p>more</p>\n")
	rev, err := commitApp(e.data, "demo", "Many")
	if err != nil {
		t.Fatal(err)
	}
	files, err := changes(e.data, "demo", rev, true)
	if err != nil {
		t.Fatal(err)
	}
	byPath := map[string]fileChange{}
	for _, f := range files {
		byPath[f.Path] = f
	}
	if len(files) != 4 || !slices.IsSortedFunc(files, func(a, b fileChange) int { return strings.Compare(a.Path, b.Path) }) {
		t.Fatalf("files: %+v", files)
	}
	if f := byPath["icon2.svg"]; f.From != "icon.svg" || f.Status != "changed" || f.Before != "" || f.After != "" {
		t.Fatalf("moved: %+v", f)
	}
	if f := byPath["data.bin"]; !f.Binary || f.After != "" || f.Status != "added" {
		t.Fatalf("binary: %+v", f)
	}
	if f := byPath["big.txt"]; !f.Large || f.After != "" || f.Size != maxShown+1 {
		t.Fatalf("large: %+v", f)
	}
	if f := byPath["index.html"]; f.Before != "<p>demo</p>" || f.After != "<p>demo</p>\n<p>more</p>\n" {
		t.Fatalf("changed: %+v", f)
	}
	if lines, _ := readLog(e.data, "demo"); lines[len(lines)-1].Files != 4 {
		t.Fatalf("files counted: %+v", lines[len(lines)-1])
	}
	f, err := fileAt(e.data, "demo", rev, "icon.svg")
	if err != nil || f.Path != "icon2.svg" {
		t.Fatalf("a moved file by its old path: %v %+v", err, f)
	}
	if _, err := fileAt(e.data, "demo", rev, "app.json"); err == nil {
		t.Fatal("a file the version didn't change")
	}
}

// The newest version is read from the log's end: past a line cut short, and
// from the whole log when its last line is longer than what is read.
func TestNewestFromTheLogsEnd(t *testing.T) {
	file := filepath.Join(t.TempDir(), "log")
	if v, err := lastVersion(file); v != "" || err != nil {
		t.Fatalf("no log: %q %v", v, err)
	}
	backupWrite(t, file, "")
	if v, err := lastVersion(file); v != "" || err != nil {
		t.Fatalf("an empty log: %q %v", v, err)
	}
	sum := func(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
	lines := []logLine{{Version: sum("a"), Message: "first"}, {Version: sum("b"), Message: "second"}}
	if err := writeLog(file, lines); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(file, os.O_APPEND|os.O_WRONLY, 0o600) //nolint:gosec // G304: the test's own file
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(`{"version":"`)
	_ = f.Close()
	if v, err := lastVersion(file); v != sum("b") || err != nil {
		t.Fatalf("past a line cut short: %q %v", v, err)
	}
	lines = append(lines, logLine{Version: sum("c"), Message: strings.Repeat("x", tailRead)})
	if err := writeLog(file, lines); err != nil {
		t.Fatal(err)
	}
	if v, err := lastVersion(file); v != sum("c") || err != nil {
		t.Fatalf("a long last line: %q %v", v, err)
	}
	backupWrite(t, file, "{}\n")
	if _, err := lastVersion(file); err == nil {
		t.Fatal("a damaged log")
	}
}

// A file a blob already keeps is not written again.
func TestKeptBlobIsNotWrittenAgain(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("a folder's permissions bind no one here")
	}
	data := t.TempDir()
	sum, _, err := putBlob(data, strings.NewReader("kept"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(blobDir(data), 0o500); err != nil { //nolint:gosec // G302: a folder of the test's own, which no one may write to now
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(blobDir(data), 0o700) }) //nolint:gosec // G302: the test's own folder, as putBlob makes it
	if again, n, err := putBlob(data, strings.NewReader("kept")); again != sum || n != 4 || err != nil {
		t.Fatalf("kept again: %q %d %v", again, n, err)
	}
}

// commitIn makes a git commit of files in the repository with its git folder
// in gitDir and its work tree in dir, as an earlier release did.
func commitIn(t *testing.T, repo *git.Repository, dir string, files map[string]string, message string, at time.Time) {
	t.Helper()
	for name, body := range files {
		if body == "" {
			_ = os.Remove(filepath.Join(dir, name))
			continue
		}
		backupWrite(t, filepath.Join(dir, name), body)
	}
	wt, err := repo.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	if err := wt.AddWithOptions(&git.AddOptions{All: true}); err != nil {
		t.Fatal(err)
	}
	sig := &object.Signature{Name: "ytre", Email: "ytre@localhost", When: at}
	if _, err := wt.Commit(message, &git.CommitOptions{Author: sig, AllowEmptyCommits: true}); err != nil {
		t.Fatal(err)
	}
}

// tree is each file under dir and its content, but the log.
func tree(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || p == filepath.Join(dir, "log") {
			return err
		}
		b, err := os.ReadFile(p) //nolint:gosec // G304: a file of the test's own folder
		out[p] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// An app's git history from an earlier release becomes its versions the first
// time it is read: each commit, oldest first, with its message and time, and
// none that changed only dot files. The repository and the installation
// marker beside it stay as they were.
func TestOldHistoryBecomesVersions(t *testing.T) {
	e := newShell(t)
	id := "old"
	dir, gitDir := appDir(e.data, id), revDir(e.data, id)
	repo, err := git.Init(filesystem.NewStorage(osfs.New(gitDir), cache.NewObjectLRUDefault()), osfs.New(dir))
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	commitIn(t, repo, dir, map[string]string{"app.json": `{"id":"old","name":"Old"}`, "index.html": "<p>one</p>", "icon.svg": "<svg/>"}, "Installed Old 1.0.0", at)
	commitIn(t, repo, dir, map[string]string{".notes": "dot", "sub/.cache": "dot"}, "Only dots", at.Add(time.Hour))
	commitIn(t, repo, dir, map[string]string{"index.html": "<p>two</p>", "icon.svg": ""}, "  A turn\n\nmore  ", at.Add(2*time.Hour))
	backupWrite(t, installationFile(e.data, id), "marker")
	before := tree(t, gitDir)

	list, err := revisions(e.data, id, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Message != "A turn\n\nmore" || list[1].Message != "Installed Old 1.0.0" ||
		!list[0].At.Equal(at.Add(2*time.Hour)) || !list[1].At.Equal(at) || list[0].Files != 2 || list[1].Files != 3 {
		t.Fatalf("versions: %+v", list)
	}
	files, err := changes(e.data, id, list[0].Hash, true)
	if err != nil || len(files) != 2 || files[0].Path != "icon.svg" || files[0].Status != "removed" || files[1].Before != "<p>one</p>" || files[1].After != "<p>two</p>" {
		t.Fatalf("what the turn changed: %v %+v", err, files)
	}
	if after := tree(t, gitDir); !mapsEqual(before, after) {
		t.Fatal("the old repository changed")
	}
	if b, err := os.ReadFile(installationFile(e.data, id)); err != nil || string(b) != "marker" {
		t.Fatalf("the installation marker: %q %v", b, err)
	}
	// Once: a later commit to git (none happens any more) is not read again.
	commitIn(t, repo, dir, map[string]string{"index.html": "<p>three</p>"}, "Later", at.Add(3*time.Hour))
	if again, _ := readLog(e.data, id); len(again) != 2 {
		t.Fatalf("converted twice: %+v", again)
	}
	if err := putFiles(e.data, list[1].Hash, t.TempDir()); err != nil {
		t.Fatalf("the first version's files: %v", err)
	}
}

func mapsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			return false
		}
	}
	return true
}

// A history that can't be read starts again, and its repository stays.
func TestUnreadableOldHistory(t *testing.T) {
	e := newShell(t)
	backupWrite(t, filepath.Join(revDir(e.data, "broken"), "HEAD"), "ref: refs/heads/master\n")
	backupWrite(t, filepath.Join(revDir(e.data, "broken"), "refs", "heads", "master"), strings.Repeat("1", 40)+"\n")
	backupWrite(t, filepath.Join(appDir(e.data, "broken"), "index.html"), "<p>now</p>")
	revMu.Lock()
	rev, err := commitLocked(e.data, "broken", "As it was")
	revMu.Unlock()
	if err != nil || !sumName.MatchString(rev) {
		t.Fatal(rev, err)
	}
	if lines, _ := readLog(e.data, "broken"); len(lines) != 1 || lines[0].Version != rev {
		t.Fatalf("versions: %+v", lines)
	}
	if !exists(filepath.Join(revDir(e.data, "broken"), "HEAD")) {
		t.Fatal("the repository went")
	}
}

// Deleting an app takes the files only its versions had with it, and leaves
// those another app's versions have.
func TestBlobsGoWithTheirApp(t *testing.T) {
	e := newShell(t)
	backupWrite(t, filepath.Join(appDir(e.data, "demo"), "only.txt"), "only demo had this")
	if _, err := commitApp(e.data, "demo", "Only"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.s.copyApp("demo", "", nil); err != nil {
		t.Fatal(err)
	}
	backupWrite(t, filepath.Join(appDir(e.data, "demo"), "mine.txt"), "demo's own")
	if _, err := commitApp(e.data, "demo", "Mine"); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(blobs(t, e.data), sum("demo's own")) {
		t.Fatal("not kept")
	}
	m := metaOf(e.data, "demo")
	if err := e.s.deleteApp("demo", m.Installation, e.s.appAccess("demo").build); err != nil {
		t.Fatal(err)
	}
	got := blobs(t, e.data)
	if slices.Contains(got, sum("demo's own")) {
		t.Fatal("a file only the deleted app had stayed")
	}
	if !slices.Contains(got, sum("only demo had this")) || !slices.Contains(got, sum("<p>demo</p>")) {
		t.Fatal("a file the copy has went with the app")
	}
	copied, err := readLog(e.data, "demo-copy")
	if err != nil || len(copied) != 3 {
		t.Fatalf("the copy's versions: %v %+v", err, copied)
	}
	for _, l := range copied {
		if err := putFiles(e.data, l.Version, t.TempDir()); err != nil {
			t.Fatalf("the copy's version %s: %v", l.Message, err)
		}
	}
}

// A history that can't be read stops nothing else, the start included, and
// every blob stays.
func TestUnreadableHistoryKeepsBlobs(t *testing.T) {
	e := newShell(t)
	backupWrite(t, filepath.Join(blobDir(e.data), sum("no one's")), "no one's")
	before := blobs(t, e.data)
	backupWrite(t, filepath.Join(e.data, "revisions", "other", "log"), "not a version\n")
	tidyBlobs(e.data)
	if got := blobs(t, e.data); !slices.Equal(got, before) {
		t.Fatalf("blobs went with a history unread: %d, then %d", len(before), len(got))
	}
	if err := os.Remove(filepath.Join(e.data, "revisions", "other", "log")); err != nil {
		t.Fatal(err)
	}
	if tidyBlobs(e.data); slices.Contains(blobs(t, e.data), sum("no one's")) {
		t.Fatal("a blob no version names stayed")
	}
}

// A transaction undone takes back what it added to a log, and a history
// folder it made.
func TestUndoneTransactionTakesBackVersions(t *testing.T) {
	e := newShell(t)
	failed := errors.New("failed")
	folder := filepath.Join(e.data, "incoming")
	backupWrite(t, filepath.Join(folder, "app.json"), `{"id":"fresh","name":"Fresh"}`)
	backupWrite(t, filepath.Join(folder, "index.html"), "<p>fresh</p>")
	revMu.Lock()
	err := replaceAll(e.data, "fresh", []string{folder}, func() error {
		if _, err := commitLocked(e.data, "fresh", "Made Fresh"); err != nil {
			return err
		}
		return failed
	})
	revMu.Unlock()
	if !errors.Is(err, failed) || exists(revDir(e.data, "fresh")) || exists(appDir(e.data, "fresh")) {
		t.Fatalf("the new history stayed: %v", err)
	}
}

// A journal an earlier release left, with git's references, still puts them
// back, in the folder the history keeps.
func TestJournalFromBefore(t *testing.T) {
	e := newShell(t)
	repo := revDir(e.data, "demo")
	backupWrite(t, filepath.Join(repo, "HEAD"), "ref: refs/heads/moved\n")
	backupWrite(t, filepath.Join(journal(e.data, "demo")+".git-state", "HEAD"), "ref: refs/heads/master\n")
	backupWrite(t, journal(e.data, "demo"), `{"Had":[true],"Meta":{},"Seal":null,"History":true}`)
	if err := recoverUpdates(e.data); err != nil {
		t.Fatal(err)
	}
	backupCheck(t, filepath.Join(repo, "HEAD"), "ref: refs/heads/master\n")
	if exists(journal(e.data, "demo")) || exists(journal(e.data, "demo")+".git-state") {
		t.Fatal("the journal stayed")
	}
	if lines, err := readLog(e.data, "demo"); err != nil || len(lines) != 1 {
		t.Fatalf("the versions: %v %+v", err, lines)
	}
}
