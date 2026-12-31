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
)

// commitApp keeps the app's folder as it is now as a version.
func commitApp(data, id, message string) (string, error) {
	revMu.Lock()
	defer revMu.Unlock()
	return commitLocked(data, id, message)
}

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
	lines, err := readLogFile(logFile(e.data, "demo"))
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
	if err != nil || !isSum(rev) {
		t.Fatal(rev, err)
	}
	if got := len(blobs(t, e.data)); got != before+1 {
		t.Fatalf("a file kept again, or the manifest not kept: %d blobs, then %d", before, got)
	}
	files, err := changes(e.data, "demo", rev, "", true)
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
	if all, rerr := readLogFile(logFile(e.data, "demo")); err != nil || rerr != nil || len(all) != 3 || all[2].Version != third {
		t.Fatalf("the version after a line cut short: %v %v %+v", err, rerr, all)
	}
	if _, err := changes(e.data, "demo", lines[0].Version[:63]+"x", "", true); !errors.Is(err, errNoVersion) {
		t.Fatalf("a name that isn't a version: %v", err)
	}
	if _, err := changes(e.data, "other", rev, "", true); err == nil {
		t.Fatal("another app's version")
	}
}

// Going back saves the same files again, so the same version is in the log
// twice. Each says what it changed from the one before it.
func TestChangesOfAVersionGoneBackTo(t *testing.T) {
	e := newShell(t)
	page := filepath.Join(appDir(e.data, "demo"), "index.html")
	for _, body := range []string{"<p>other</p>", "<p>demo</p>"} {
		backupWrite(t, page, body)
		if _, err := commitApp(e.data, "demo", body); err != nil {
			t.Fatal(err)
		}
	}
	lines, err := readLogFile(logFile(e.data, "demo"))
	if err != nil || len(lines) != 3 || lines[0].Version != lines[2].Version {
		t.Fatalf("back to the first version: %v %+v", err, lines)
	}
	for at, want := range map[string]int{"": 1, lines[2].At.Format(time.RFC3339Nano): 1, lines[0].At.Format(time.RFC3339Nano): 3} {
		if files, err := changes(e.data, "demo", lines[0].Version, at, false); err != nil || len(files) != want {
			t.Errorf("saved at %q, it changed %d files, not %d: %v", at, len(files), want, err)
		}
	}
	if _, err := changes(e.data, "demo", lines[0].Version, "yesterday", false); !errors.Is(err, errNoVersion) {
		t.Errorf("a time it wasn't saved: %v", err)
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
	files, err := changes(e.data, "demo", rev, "", true)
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
	if lines, _ := readLogFile(logFile(e.data, "demo")); lines[len(lines)-1].Files != 4 {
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
	copied, err := readLogFile(logFile(e.data, "demo-copy"))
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

// An update cut off after it took effect is finished at the next start: what
// the old folder held that is no app's is set aside, and the old files go.
func TestCommittedUpdateFinishes(t *testing.T) {
	e := newShell(t)
	old := appDir(e.data, "demo") + ".previous"
	backupWrite(t, filepath.Join(old, ".git", "config"), "[core]")
	backupWrite(t, filepath.Join(old, "index.html"), "old")
	backupWrite(t, journal(e.data, "demo"), committedAside)
	if err := recoverUpdates(e.data); err != nil {
		t.Fatal(err)
	}
	backupCheck(t, filepath.Join(revDir(e.data, "demo"), "aside", ".git", "config"), "[core]")
	if exists(old) || exists(journal(e.data, "demo")) {
		t.Fatal("the old folder or the journal stayed")
	}
	backupCheck(t, filepath.Join(appDir(e.data, "demo"), "index.html"), "<p>demo</p>")
}

// Old files that can't be removed stop neither the start nor the app: the
// journal stays, and the app's next update waits for them.
func TestLeftoversDontStopTheStart(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a folder's mode doesn't keep what is in it on Windows")
	}
	e := newShell(t)
	backupWrite(t, filepath.Join(appDir(e.data, "demo")+".previous", "index.html"), "old")
	held := filepath.Dir(appDir(e.data, "demo"))
	if err := os.Chmod(held, 0o500); err != nil { //nolint:gosec // G302: a folder nothing can be removed from, as the test needs
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(held, 0o700) }) //nolint:gosec // G302: lets the test's folder go
	backupWrite(t, journal(e.data, "demo"), committed)
	if err := recoverUpdates(e.data); err != nil {
		t.Fatal(err)
	}
	if !exists(journal(e.data, "demo")) {
		t.Fatal("the journal went with old files left")
	}
	if err := recoverUpdate(e.data, "demo"); !errors.Is(err, errLeftToRemove) {
		t.Fatalf("the next update: %v", err)
	}
	backupCheck(t, filepath.Join(appDir(e.data, "demo"), "index.html"), "<p>demo</p>")
}

// Of each name set aside, the first and the last stay, also when the one
// before the last was left read-only, and a name like a kept one's is its own.
func TestSetAsideKeepsFirstAndLast(t *testing.T) {
	e := newShell(t)
	dir, aside := appDir(e.data, "demo"), filepath.Join(revDir(e.data, "demo"), "aside")
	for i, body := range []string{"first", "second", "third"} {
		backupWrite(t, filepath.Join(dir, ".cache", "mod", "file"), body)
		backupWrite(t, filepath.Join(dir, ".cache.last", "file"), body)
		if i == 1 && runtime.GOOS != "windows" {
			for _, ro := range []string{filepath.Join(dir, ".cache", "mod"), filepath.Join(dir, ".cache")} {
				if err := os.Chmod(ro, 0o500); err != nil { //nolint:gosec // G302: what a tool leaves read-only
					t.Fatal(err)
				}
			}
		}
		revMu.Lock()
		err := setAside(e.data, "demo", dir)
		revMu.Unlock()
		if err != nil {
			t.Fatal(err)
		}
	}
	backupCheck(t, filepath.Join(aside, ".cache", "mod", "file"), "first")
	backupCheck(t, filepath.Join(aside, "last", ".cache", "mod", "file"), "third")
	backupCheck(t, filepath.Join(aside, ".cache.last", "file"), "first")
	backupCheck(t, filepath.Join(aside, "last", ".cache.last", "file"), "third")
	if names := entryNames(t, aside); !slices.Equal(names, []string{".cache", ".cache.last", "last"}) {
		t.Fatalf("aside holds %v", names)
	}
	// What is read-only in it goes with the app, also under a folder that
	// can't be read or whose name isn't UTF-8.
	if runtime.GOOS != "windows" {
		odd := filepath.Join(aside, ".cache", "mod", "ble")
		if runtime.GOOS == "linux" {
			odd = filepath.Join(aside, ".cache", "mod", string([]byte{0xe6})+"ble") // not UTF-8, a name macOS refuses
		}
		backupWrite(t, filepath.Join(odd, "deep", "file"), "x")
		for _, ro := range []struct {
			dir  string
			mode os.FileMode
		}{{filepath.Join(odd, "deep"), 0o500}, {odd, 0o500}, {filepath.Join(aside, ".cache", "mod"), 0o500}, {filepath.Join(aside, ".cache"), 0o300}} {
			if err := os.Chmod(ro.dir, ro.mode); err != nil {
				t.Fatal(err)
			}
		}
	}
	body, headers := e.deleteRequest("demo")
	if res, b := e.do("DELETE", "/shell/apps/demo", body, headers); res.StatusCode != 204 || exists(revDir(e.data, "demo")) {
		t.Fatalf("deleting it: %d %s", res.StatusCode, b)
	}
}

// An app's folder that a tool left read-only gives what a new one doesn't have,
// and goes.
func TestReadOnlyFolderIsReplaced(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("a folder's permissions bind no one here")
	}
	e := newShell(t)
	dir := appDir(e.data, "demo")
	backupWrite(t, filepath.Join(dir, ".env"), "secret")
	if err := os.Chmod(dir, 0o500); err != nil { //nolint:gosec // G302: what a tool leaves read-only
		t.Fatal(err)
	}
	for _, page := range []string{"one", "two"} {
		change, _ := json.Marshal(map[string]any{"fingerprint": e.s.installedFingerprint("demo"),
			"edits": map[string]any{"files": []deployFile{{Path: "index.html", Text: page}}}})
		if res, b := e.do("POST", "/shell/apps/demo/source", string(change), map[string]string{deleteVersion: metaOf(e.data, "demo").Installation}); res.StatusCode != 200 {
			t.Fatalf("saving %s: %d %s", page, res.StatusCode, b)
		}
		if exists(dir+".previous") || exists(journal(e.data, "demo")) {
			t.Fatalf("saving %s left the old folder", page)
		}
	}
	backupCheck(t, filepath.Join(revDir(e.data, "demo"), "aside", ".env"), "secret")
}

func entryNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// A journal an earlier release left is finished, and the history folder
// stays as it is.
func TestJournalFromBefore(t *testing.T) {
	e := newShell(t)
	repo := revDir(e.data, "demo")
	backupWrite(t, filepath.Join(repo, "HEAD"), "ref: refs/heads/moved\n")
	backupWrite(t, journal(e.data, "demo"), `{"Had":[true],"Meta":{},"Seal":null,"History":true}`)
	if err := recoverUpdates(e.data); err != nil {
		t.Fatal(err)
	}
	backupCheck(t, filepath.Join(repo, "HEAD"), "ref: refs/heads/moved\n")
	if exists(journal(e.data, "demo")) {
		t.Fatal("the journal stayed")
	}
	if lines, err := readLogFile(logFile(e.data, "demo")); err != nil || len(lines) != 1 {
		t.Fatalf("the versions: %v %+v", err, lines)
	}
	// A first install cut off: the history folder it made goes.
	backupWrite(t, filepath.Join(revDir(e.data, "fresh"), "HEAD"), "ref: refs/heads/main\n")
	backupWrite(t, journal(e.data, "fresh"), `{"Had":[false],"Meta":{},"Seal":null,"History":false}`)
	if err := recoverUpdates(e.data); err != nil {
		t.Fatal(err)
	}
	if exists(revDir(e.data, "fresh")) || exists(journal(e.data, "fresh")) {
		t.Fatal("a cut-off first install left its history folder or journal")
	}
}
