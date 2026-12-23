package shell

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"testing/iotest"
	"time"
)

func backupFixture(t *testing.T) (*shellEnv, *localFolder) {
	t.Helper()
	e := newShell(t)
	e.s.storage.delay = time.Hour
	folder := t.TempDir()
	if err := setMeta(e.data, "demo", func(m *appMeta) { m.Storage = folder }); err != nil {
		t.Fatal(err)
	}
	p, err := e.s.storage.destination(folder, "demo")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		st := e.s.storage
		st.tmu.Lock()
		defer st.tmu.Unlock()
		for _, timer := range st.timers {
			timer.Stop()
		}
		_ = p.close()
	})
	return e, p
}

func backupWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
}

func backupCheck(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path) //nolint:gosec // paths inside the test's temporary data folder
	if err != nil || string(got) != want {
		t.Fatalf("expected %q at %s: got %q %v", want, path, got, err)
	}
}

func TestBackupSafetyCopyIdentity(t *testing.T) {
	e := newShell(t)
	first := head(e.data, "demo")
	res, b := e.do("POST", "/shell/apps/demo/copy", `{"name":"My copy"}`, nil)
	var copied AppInfo
	if res.StatusCode != 200 || json.Unmarshal([]byte(b), &copied) != nil || copied.ID == "" || copied.ID == "demo" {
		t.Fatalf("copy: %d %s", res.StatusCode, b)
	}
	revs := e.revisions(copied.ID)
	if first == "" || len(revs) < 2 || revs[len(revs)-1].Hash != first {
		t.Fatal("no inherited history")
	}
	if res, b = e.do("POST", "/shell/apps/"+copied.ID+"/restore", `{"hash":"`+first+`"}`, nil); res.StatusCode != 200 {
		t.Fatalf("restore: %d %s", res.StatusCode, b)
	}
	if app, ok := e.s.installed(copied.ID); !ok || app.ID != copied.ID || app.Name != copied.Name {
		t.Fatal("copy lost its identity")
	}
	if _, ok := e.s.installed("demo"); !ok || head(e.data, "demo") != first {
		t.Fatal("original changed")
	}
}

func TestBackupSafetySameSecond(t *testing.T) {
	e, p := backupFixture(t)
	st := e.s.storage
	fixed := time.Date(2026, 1, 1, 0, 0, 1, 0, time.UTC)
	st.now = func() time.Time { return fixed }
	doc := filepath.Join(e.data, "state", "demo.json")
	backupWrite(t, filepath.Join(e.data, "folders", "demo", "notes", ".git", "private"), "never kept")
	for _, body := range []string{`{"v":1}`, `{"v":2}`, `{"v":3}`} {
		backupWrite(t, doc, body)
		if err := os.Chtimes(doc, fixed, fixed); err != nil {
			t.Fatal(err)
		}
		if err := st.keep("demo", ""); err != nil {
			t.Fatal(err)
		}
	}
	list, err := st.kept("demo")
	if err != nil || len(list) != 3 {
		t.Fatalf("three same-size writes at the same timestamp: %v %v", list, err)
	}
	seen := map[string]bool{}
	for _, v := range list {
		k, err := readKept(p, v.Name)
		if err != nil || !k.At.Equal(fixed) || k.Document == "" || seen[k.Document] || len(k.Folders) != 0 {
			t.Fatalf("invalid snapshot: %+v %v", k, err)
		}
		seen[k.Document] = true
	}
}

// A name a dot starts is never an app's: a folder or file so named, as one
// made before such folder names were refused, is left out and stops nothing.
func TestBackupLeavesOutDotNames(t *testing.T) {
	e, p := backupFixture(t)
	backupWrite(t, filepath.Join(e.data, "folders", "demo", ".old", "a.txt"), "older")
	backupWrite(t, filepath.Join(e.data, "folders", "demo", "notes", ".DS_Store"), "finder")
	backupWrite(t, filepath.Join(e.data, "folders", "demo", "notes", "a.txt"), "a note")
	backupWrite(t, filepath.Join(appDir(e.data, "demo"), ".env"), "secret")
	if err := e.s.storage.keep("demo", ""); err != nil {
		t.Fatal(err)
	}
	list, err := keptList(p)
	if err != nil || len(list) != 1 {
		t.Fatal(list, err)
	}
	k, err := readKept(p, list[0].Name())
	if err != nil || len(k.Folders) != 1 || k.Folders["notes/a.txt"] == "" || k.Files[".env"] != "" || k.Files["index.html"] == "" {
		t.Fatalf("kept: %+v %v", k, err)
	}
}

// One list that can't be read, as a cloud may leave it, stops neither the next
// backup, the pruning of this computer's older ones nor bringing one back. The
// files stay, as that list may name any of them.
func TestBackupBesideAnUnreadableList(t *testing.T) {
	e, p := backupFixture(t)
	st := e.s.storage
	unused, err := p.put(strings.NewReader("in the list nobody can read"))
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * removeAfter)
	if err := p.root.Chtimes(blob(unused), old, old); err != nil {
		t.Fatal(err)
	}
	if err := p.write("kept/20240101T000000Z-another.json", nil); err != nil {
		t.Fatal(err)
	}
	for i := range keepNewest {
		k, _ := json.Marshal(keptApp{App: "demo", Lineage: st.lineage("demo"), Owner: st.owner, Computer: st.computer})
		name := time.Date(2025, 1, 1, 0, 0, i, 0, time.UTC).Format("20060102T150405Z") + "-" + st.computer + ".json"
		if err := p.write("kept/"+name, k); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.keep("demo", ""); err != nil {
		t.Fatal(err)
	}
	list, err := st.kept("demo")
	if err != nil || len(list) != keepNewest || !p.has(blob(unused)) {
		t.Fatalf("kept %d, the file there %t: %v", len(list), p.has(blob(unused)), err)
	}
	backupWrite(t, filepath.Join(appDir(e.data, "demo"), "index.html"), "later")
	if res, b := e.do("POST", "/shell/apps/demo/storage/back", `{"name":"`+list[0].Name+`"}`, nil); res.StatusCode != 200 {
		t.Fatalf("back: %d %s", res.StatusCode, b)
	}
	backupCheck(t, filepath.Join(appDir(e.data, "demo"), "index.html"), "<p>demo</p>")
}

// A backup that stopped halfway leaves the file it was adding. It goes once it
// is too old to be another computer's, still going.
func TestBackupClearsWhatWasBeingAdded(t *testing.T) {
	e, p := backupFixture(t)
	const late, other = "files/.adding-late", "kept/20250101T000000Z-another.json.adding-late"
	for _, name := range []string{late, other, "files/.adding-now"} {
		if err := p.write(name, []byte("half")); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-2 * removeAfter)
	if err := errors.Join(p.root.Chtimes(late, old, old), p.root.Chtimes(other, old, old)); err != nil {
		t.Fatal(err)
	}
	if err := e.s.storage.keep("demo", ""); err != nil {
		t.Fatal(err)
	}
	if p.has(late) || p.has(other) || !p.has("files/.adding-now") {
		t.Fatalf("left: %t %t, still being added: %t", p.has(late), p.has(other), p.has("files/.adding-now"))
	}
}

// A page's file is backed up by whatever name the system let it have, and one
// that can't be is named.
func TestBackupOfAnyName(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no file has a colon in its name on Windows")
	}
	e, _ := backupFixture(t)
	st := e.s.storage
	const path = "/shell/folders/demo/notes?path=plan%2010:30.txt&op="
	if res, b := e.do("POST", path+"write", "early", e.as("demo", nil)); res.StatusCode != 204 {
		t.Fatalf("write: %d %s", res.StatusCode, b)
	}
	if err := st.keep("demo", ""); err != nil {
		t.Fatal(err)
	}
	list, err := st.kept("demo")
	if err != nil || len(list) != 1 {
		t.Fatal(list, err)
	}
	if res, _ := e.do("POST", path+"write", "late", e.as("demo", nil)); res.StatusCode != 204 {
		t.Fatalf("write again: %d", res.StatusCode)
	}
	if res, b := e.do("POST", "/shell/apps/demo/storage/back", `{"name":"`+list[0].Name+`"}`, nil); res.StatusCode != 200 {
		t.Fatalf("back: %d %s", res.StatusCode, b)
	}
	if res, b := e.do("GET", path+"read", "", e.as("demo", nil)); res.StatusCode != 200 || b != "early" {
		t.Fatalf("brought back: %d %q", res.StatusCode, b)
	}
	// No page writes such a name, but a turn's driver may.
	odd := filepath.Join(e.data, "folders", "demo", "notes") + `/a\b`
	backupWrite(t, odd, "odd")
	if err := st.keep("demo", ""); err == nil || !strings.Contains(err.Error(), `notes/a\b`) {
		t.Fatalf("the file isn't named: %v", err)
	}
	if err := os.Remove(odd); err != nil {
		t.Fatal(err)
	}
	unread := filepath.Join(e.data, "folders", "demo", "notes", "mine.txt")
	backupWrite(t, unread, "mine")
	if err := os.Chmod(unread, 0); err != nil {
		t.Fatal(err)
	}
	if err := st.keep("demo", ""); err == nil || !strings.Contains(err.Error(), "notes/mine.txt") {
		t.Fatalf("the file isn't named: %v", err)
	}
}

// A backup after a change that fails, as while its disk isn't there, is told
// once, and tried again until it can be made.
func TestFailedBackupIsToldAndTriedAgain(t *testing.T) {
	e := newShell(t)
	st := e.s.storage
	st.delay = 0
	disk := filepath.Join(t.TempDir(), "disk")
	if err := setMeta(e.data, "demo", func(m *appMeta) { m.Storage = disk }); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		before := st.status("demo").At
		st.changed("demo")
		for deadline := time.Now().Add(10 * time.Second); st.status("demo").At.Equal(before); runtime.Gosched() {
			if time.Now().After(deadline) {
				t.Fatal("the backup never ran")
			}
		}
		st.mu.Lock() // held until all of it is done
		if st.status("demo").Error == "" {
			t.Error("kept nowhere")
		}
		st.mu.Unlock()
	}
	res, b := e.do("GET", "/shell/activity", "", nil)
	if res.StatusCode != 200 || strings.Count(b, `"what":"notKept"`) != 1 || !strings.Contains(b, "disk") {
		t.Fatalf("activity: %d %s", res.StatusCode, b)
	}
	if err := os.Mkdir(disk, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := st.flush(); err != nil { // makes at once what waits
		t.Fatal(err)
	}
	if list, err := st.kept("demo"); err != nil || len(list) != 1 {
		t.Fatalf("nothing waited to be tried again: %v %v", list, err)
	}
	// Another folder that can't be used says nothing of the one that is.
	body, _ := json.Marshal(map[string]string{"folder": filepath.Join(disk, "gone")})
	if res, b := e.do("PUT", "/shell/apps/demo/storage", string(body), nil); res.StatusCode != 400 {
		t.Fatalf("a folder that isn't there: %d %s", res.StatusCode, b)
	}
	if now := st.status("demo"); now.Error != "" {
		t.Errorf("the folder in use says %q", now.Error)
	}
}

// What ytre didn't come to back up, as when the power went, is backed up after
// it starts again.
func TestBackupAfterAStart(t *testing.T) {
	e, _ := backupFixture(t)
	e.save("demo", `{"v":1}`)
	s, err := openShell(t.Context(), e.s.srv, e.data, e.s.addr)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.storage.flush(); err != nil { // makes at once what waits
		t.Fatal(err)
	}
	if list, err := s.storage.kept("demo"); err != nil || len(list) != 1 {
		t.Fatalf("nothing waited to be backed up: %v %v", list, err)
	}
}

// An app that changes again and again is backed up as well, 10 minutes after
// the first change.
func TestBackupOfAnAppThatKeepsChanging(t *testing.T) {
	e, _ := backupFixture(t)
	st, now := e.s.storage, time.Now()
	st.now = func() time.Time { return now }
	for range 3 {
		st.changed("demo")
		if !st.status("demo").At.IsZero() {
			t.Fatal("backed up too early")
		}
		now = now.Add(4 * time.Minute)
	}
	st.changed("demo")
	waitUntil(t, "it is never backed up", func() bool { return !st.status("demo").At.IsZero() })
}

// While another backup is made, the changes to an app wait as one.
func TestChangesWaitAsOne(t *testing.T) {
	e, _ := backupFixture(t)
	st, now := e.s.storage, time.Now()
	st.now = func() time.Time { return now }
	st.changed("demo")
	now = now.Add(keepAgain) // it is due from now on
	st.mu.Lock()
	due := func() *time.Timer {
		st.changed("demo")
		runtime.Gosched() // to where a timer that is due runs
		st.tmu.Lock()
		defer st.tmu.Unlock()
		return st.timers["demo"].Timer
	}
	last, one := due(), false
	for range 1000 {
		next := due()
		if one = next == last; one {
			break
		}
		last = next
	}
	st.mu.Unlock()
	if err := st.flush(); err != nil {
		t.Fatal(err)
	}
	if !one {
		t.Error("each change leaves one more that waits")
	}
	if list, err := st.kept("demo"); err != nil || len(list) != 1 {
		t.Errorf("backups: %v %v", list, err)
	}
}

// An app that is saved while its backup is made isn't in it whole, and what the
// backup looks for may be gone. That is no failure to tell: the save has set the
// next one.
func TestSaveWhileItIsBackedUp(t *testing.T) {
	for what, document := range map[string]string{"read whole": `{}`, "can't be read": "{"} {
		t.Run(what, func(t *testing.T) {
			e, _ := backupFixture(t)
			st, saved, asked := e.s.storage, make(chan struct{}), 0
			st.delay = 0
			st.now = func() time.Time {
				if asked++; asked == 2 { // the first is the change, the second the backup of it, which reads the app next
					st.delay = time.Hour
					backupWrite(t, filepath.Join(appDir(e.data, "demo"), "index.html"), "saved")
					if _, err := commitApp(e.data, "demo", "A save"); err != nil {
						t.Error(err)
					}
					st.changed("demo")
					backupWrite(t, filepath.Join(e.data, "state", "demo.json"), document)
					close(saved)
				}
				return time.Now()
			}
			st.changed("demo")
			<-saved
			st.mu.Lock() // held until all of it is done
			last := st.status("demo")
			st.mu.Unlock()
			res, b := e.do("GET", "/shell/activity", "", nil)
			if last != (keepStatus{}) || res.StatusCode != 200 || strings.Contains(b, `"what":"notKept"`) {
				t.Errorf("told %+v: %d %s", last, res.StatusCode, b)
			}
			backupWrite(t, filepath.Join(e.data, "state", "demo.json"), "{}")
			if err := st.flush(); err != nil { // makes at once what waits
				t.Fatal(err)
			}
			if list, err := st.kept("demo"); err != nil || len(list) != 1 {
				t.Errorf("backups: %v %v", list, err)
			}
		})
	}
}

// A file or a folder of the app's that goes while the app is backed up is no
// failure to tell either, and what goes from the backup's own folder is one.
func TestGoneWhileItIsBackedUp(t *testing.T) {
	for _, gone := range []string{"notes/2.txt", "notes/deep", ""} {
		t.Run(gone, func(t *testing.T) {
			if gone == "" && runtime.GOOS == "windows" {
				t.Skip("a folder stays there while a file in it is open")
			}
			e, p := backupFixture(t)
			st, folder := e.s.storage, filepath.Join(e.data, "folders", "demo")
			if err := st.keep("demo", ""); err != nil { // from here on, only what is new is stored
				t.Fatal(err)
			}
			for _, name := range []string{"notes/1.txt", "notes/2.txt", "notes/deep/3.txt"} {
				backupWrite(t, filepath.Join(folder, filepath.FromSlash(name)), name)
			}
			begun := make(chan struct{})
			var once sync.Once
			e.s.free = func(string) (uint64, uint64, bool) { // asked as the first of them is stored
				once.Do(func() {
					defer close(begun)
					at := filepath.Join(folder, filepath.FromSlash(gone))
					if gone == "" {
						at = filepath.Join(p.root.Name(), "files")
					}
					if err := os.RemoveAll(at); err != nil {
						t.Error(err)
					}
				})
				return math.MaxUint64, math.MaxUint64, true
			}
			st.delay = 0
			st.changed("demo")
			<-begun
			st.mu.Lock() // held until all of it is done
			last := st.status("demo")
			st.mu.Unlock()
			_, b := e.do("GET", "/shell/activity", "", nil)
			if told := strings.Contains(b, `"what":"notKept"`); told != (last.Error != "") || told != (gone == "") {
				t.Errorf("told %+v: %s", last, b)
			}
			if err := st.flush(); err != nil { // makes at once what waits
				t.Fatal(err)
			}
			if list, err := st.kept("demo"); err != nil || len(list) != 2 {
				t.Errorf("backups: %v %v", list, err)
			}
		})
	}
}

func TestBackupSafetyFolderDeletion(t *testing.T) {
	e, p := backupFixture(t)
	st := e.s.storage
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	st.now = func() time.Time { return now }
	for i, op := range []struct {
		method, path, body string
		count              int
	}{{"POST", "/shell/folders/demo/notes?op=write&path=note.txt", "hello", 1}, {"DELETE", "/shell/folders/demo/notes", "", 0}} {
		if res, b := e.do(op.method, op.path, op.body, nil); res.StatusCode != 204 {
			t.Fatalf("%s: %d %s", op.method, res.StatusCode, b)
		}
		if err := st.flush(); err != nil {
			t.Fatal(err)
		}
		list, err := st.kept("demo")
		if err != nil || len(list) != i+1 {
			t.Fatalf("%s did not schedule storage: %v %v", op.method, list, err)
		}
		k, err := readKept(p, list[0].Name)
		if err != nil || len(k.Folders) != op.count {
			t.Fatalf("folders after %s: %v %v", op.method, k.Folders, err)
		}
		now = now.Add(time.Second)
	}
}

func TestBackupSafetyCorruptRestore(t *testing.T) {
	e, p := backupFixture(t)
	st := e.s.storage
	doc := filepath.Join(e.data, "state", "demo.json")
	note := filepath.Join(e.data, "folders", "demo", "notes", "note.txt")
	page := filepath.Join(appDir(e.data, "demo"), "index.html")
	backupWrite(t, doc, `{"v":1}`)
	backupWrite(t, note, "old")
	if err := st.keep("demo", ""); err != nil {
		t.Fatal(err)
	}
	list, err := st.kept("demo")
	if err != nil || len(list) != 1 {
		t.Fatal(list, err)
	}
	k, err := readKept(p, list[0].Name)
	if err != nil {
		t.Fatal(err)
	}
	backupWrite(t, doc, `{"v":2}`)
	backupWrite(t, note, "new")
	backupWrite(t, page, "live")
	check := func() {
		t.Helper()
		if res, _ := e.do("POST", "/shell/apps/demo/storage/back", `{"name":"`+list[0].Name+`"}`, nil); res.StatusCode != 400 {
			t.Fatal("accepted invalid snapshot", res.StatusCode)
		}
		backupCheck(t, doc, `{"v":2}`)
		backupCheck(t, note, "new")
		backupCheck(t, page, "live")
	}
	for _, sum := range []string{k.Document, k.Folders["notes/note.txt"], k.Files["index.html"]} {
		if len(sum) != 64 {
			t.Fatal("missing blob")
		}
		path := blob(sum)
		original, err := p.read(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := p.write(path, []byte(`{"tampered":true}`)); err != nil {
			t.Fatal(err)
		}
		check()
		if err := p.write(path, original); err != nil {
			t.Fatal(err)
		}
	}
	rewrite := func(k keptApp) {
		raw, err := json.Marshal(k)
		if err != nil {
			t.Fatal(err)
		}
		if err := p.write("kept/"+list[0].Name, raw); err != nil {
			t.Fatal(err)
		}
		check()
	}
	foreign := k
	foreign.App = "other"
	rewrite(foreign)
	invalid := k
	invalid.Document, err = p.put(strings.NewReader("{"))
	if err != nil {
		t.Fatal(err)
	}
	rewrite(invalid)
	k.Files["app.json"], err = p.put(strings.NewReader(`{"id":"another","name":"Another"}`))
	if err != nil {
		t.Fatal(err)
	}
	rewrite(k)
}

func TestBackupSafetySwapRollback(t *testing.T) {
	for _, failAt := range []int{0, 1, 2, 3} {
		t.Run(fmt.Sprint(failAt), func(t *testing.T) {
			data := t.TempDir()
			dst := targets(data, "demo")
			src := []string{filepath.Join(data, "next-app"), filepath.Join(data, "next-folders"), filepath.Join(data, "next-document")}
			items := func(p string, i int) string {
				if i == 2 {
					return p
				}
				return filepath.Join(p, "item")
			}
			for i, p := range dst {
				backupWrite(t, items(p, i), "old")
				if i != failAt {
					backupWrite(t, items(src[i], i), "new")
				}
			}
			called := false
			err := replaceAll(data, "demo", src, func() error { called = true; return errors.New("failed commit") })
			if err == nil || called != (failAt == 3) {
				t.Fatalf("unexpected result: %v %v", err, called)
			}
			for i, p := range dst {
				backupCheck(t, items(p, i), "old")
			}
			if _, err := os.Stat(journal(data, "demo")); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("unfinished rollback", err)
			}
		})
	}
	data := t.TempDir()
	app := appDir(data, "demo")
	backupWrite(t, filepath.Join(app+".previous", "item"), "old")
	backupWrite(t, filepath.Join(app, "item"), "new")
	backupWrite(t, journal(data, "demo"), "[true]")
	if err := recoverUpdates(data); err != nil {
		t.Fatal(err)
	}
	backupCheck(t, filepath.Join(app, "item"), "old")
}

func TestBackupSafetyInterruptedUpload(t *testing.T) {
	dir := t.TempDir()
	backupWrite(t, filepath.Join(dir, "file"), "old")
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	for _, r := range []io.Reader{io.MultiReader(strings.NewReader("partial"), iotest.ErrReader(io.ErrUnexpectedEOF)), http.MaxBytesReader(nil, io.NopCloser(strings.NewReader("too big")), 3)} {
		if err := atomicUpload(root, "file", r); err == nil {
			t.Fatal("accepted incomplete upload")
		}
		backupCheck(t, filepath.Join(dir, "file"), "old")
		files, err := os.ReadDir(dir)
		if err != nil || len(files) != 1 {
			t.Fatal("temporary upload remains", files, err)
		}
	}
}

func TestBackupSafetyPruning(t *testing.T) {
	e, p := backupFixture(t)
	st := e.s.storage
	st.computer = "pc"
	st.now = func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }
	for i := range keepNewest + 2 {
		owner, computer := st.owner, st.computer
		switch i {
		case 0:
			computer = "other-pc"
		case 1:
			owner = "another-profile"
		}
		k, _ := json.Marshal(keptApp{App: "demo", Lineage: st.lineage("demo"), Owner: owner, Computer: computer, Files: map[string]string{}})
		name := time.Date(2025, 1, 1, 0, 0, i, 0, time.UTC).Format("20060102T150405Z") + "-" + computer + ".json"
		if err := p.write("kept/"+name, k); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.keep("demo", ""); err != nil {
		t.Fatal(err)
	}
	list, err := st.kept("demo")
	if err != nil || len(list) != keepNewest+2 || list[len(list)-1].Here || list[len(list)-2].Here {
		t.Fatal("foreign backup pruned as this computer's", len(list), err)
	}
}
