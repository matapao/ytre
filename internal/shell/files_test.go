package shell

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// A disk may open one folder by several spellings of its name. A page in a
// sandboxed folder is served as content the app doesn't trust by each.
func TestSandboxedHoweverSpelled(t *testing.T) {
	e := newShell(t)
	const composed, decomposed = "caf\u00e9", "cafe\u0301"
	installAnother(t, e, `{"id":"host","name":"Host","sandboxed":["game","Spill","`+composed+`"]}`)
	for _, folder := range []string{"game", "spill", composed, "own"} {
		backupWrite(t, filepath.Join(appDir(e.data, "host"), folder, "index.html"), "<p>x</p>")
	}
	for at, always := range map[string]bool{
		"game/": true, composed + "/index.html": true,
		"GAME/index.html": false, "Game/": false, "spill/index.html": false, "SPILL/": false, decomposed + "/index.html": false,
	} {
		res, _ := e.do("GET", "/apps/host/"+at, "", e.as("host", nil))
		if res.StatusCode != 200 && (always || res.StatusCode != 404) {
			t.Errorf("%s: %d", at, res.StatusCode)
		}
		if policy := res.Header.Get("Content-Security-Policy"); res.StatusCode == 200 && !strings.HasPrefix(policy, "sandbox ") {
			t.Errorf("%s is served as the app's own page: %s", at, policy)
		}
	}
	if res, _ := e.do("GET", "/apps/host/own/", "", e.as("host", nil)); res.StatusCode != 200 || strings.Contains(res.Header.Get("Content-Security-Policy"), "sandbox") {
		t.Errorf("the app's own page: %d %v", res.StatusCode, res.Header)
	}
}

// Folders a page makes stop at a depth the shell can still list, back up and
// delete at once.
func TestFolderDepth(t *testing.T) {
	e := newShell(t)
	for names, want := range map[int]int{maxAppDepth: 204, maxAppDepth + 1: 400, 1000: 400} {
		at := strings.TrimSuffix(strings.Repeat("a/", names), "/")
		for _, op := range []string{"mkdir&path=" + at, "write&path=" + at + ".txt"} {
			if res, b := e.do("POST", "/shell/folders/demo/notes?op="+op, "x", e.as("demo", nil)); res.StatusCode != want {
				t.Errorf("%d names, %.5s: %d %s", names, op, res.StatusCode, b)
			}
		}
	}
}

// A page removes its folder whatever a tool made read-only in it. What it can't
// do is told without the place of the data folder, which names the person.
func TestPageIsNotToldWhere(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("a folder's permissions bind no one here")
	}
	e := newShell(t)
	mode := func(name string, mode os.FileMode) {
		t.Helper()
		if err := os.Chmod(filepath.Join(e.data, name), mode); err != nil {
			t.Fatal(err)
		}
	}
	const folder, state = "/shell/folders/demo/", "/shell/apps/demo/state"
	notes := filepath.Join(e.data, "folders", "demo", "notes")
	backupWrite(t, filepath.Join(notes, "module", "go.mod"), "module m")
	mode("folders/demo/notes/module", 0o500)
	if res, b := e.do("DELETE", folder+"notes", "", e.as("demo", nil)); res.StatusCode != 204 || exists(notes) {
		t.Errorf("a folder with a read-only one in it: %d %s", res.StatusCode, b)
	}
	backupWrite(t, filepath.Join(notes, "a.txt"), "a")
	mode("folders/demo", 0o500)
	mode("state", 0)
	t.Cleanup(func() { mode("folders/demo", 0o700); mode("state", 0o700) })
	for _, ask := range []struct {
		method, path string
		status       int
	}{{"DELETE", folder + "notes", 500}, {"POST", folder + "more?op=mkdir&path=a", 400}, {"GET", state, 500}, {"PUT", state, 500}} {
		res, b := e.do(ask.method, ask.path, `{}`, e.as("demo", nil))
		if res.StatusCode != ask.status || strings.TrimSpace(b) != `{"error":"permission denied"}` {
			t.Errorf("%s %s: %d %s", ask.method, ask.path, res.StatusCode, b)
		}
	}
}

// A package manager a turn ran leaves links in the app's folder. No address
// serves one, so it is no file of the app's: what lists, keeps, copies,
// shares, locks and backs up the app leaves it out, and never follows it.
func TestLinkIsNoFileOfTheApps(t *testing.T) {
	e, p := backupFixture(t)
	dir, notes, outside := appDir(e.data, "demo"), filepath.Join(e.data, "folders", "demo", "notes"), t.TempDir()
	const beyond = "not the app's"
	backupWrite(t, filepath.Join(outside, "beyond.txt"), beyond)
	backupWrite(t, filepath.Join(notes, "a.txt"), "a note")
	backupWrite(t, filepath.Join(dir, "new.html"), "<p>new</p>")
	extra := []string{"gone", "link.html", "out", "beyond.txt"}
	link := func(dir string) {
		for i, to := range []string{"nowhere", "index.html", outside, filepath.Join(outside, "beyond.txt")} {
			if err := os.Symlink(to, filepath.Join(dir, extra[i])); err != nil {
				t.Skip(err)
			}
		}
	}
	link(dir)
	link(notes)
	if runtime.GOOS != "windows" { // nor is a name no address has
		extra = append(extra, "a:b.txt")
		backupWrite(t, filepath.Join(dir, "a:b.txt"), "x")
	}
	leftOut := func(where, dir string) {
		t.Helper()
		if left := entryNames(t, dir); slices.ContainsFunc(left, func(name string) bool { return slices.Contains(extra, name) }) {
			t.Errorf("%s: %v", where, left)
		}
	}
	ok := func(method, path, body string, h map[string]string) string {
		t.Helper()
		res, b := e.do(method, path, body, h)
		if res.StatusCode != 200 {
			t.Errorf("%s %s: %d %s", method, path, res.StatusCode, b)
		}
		return b
	}

	revs := e.revisions("demo")
	if len(revs) != 2 || revs[0].Files != 1 {
		t.Fatalf("its versions: %+v", revs)
	}
	var source struct{ Paths []string }
	b := ok("GET", "/shell/apps/demo/source", "", map[string]string{"X-WebApps-Installation": metaOf(e.data, "demo").Installation})
	if json.Unmarshal([]byte(b), &source) != nil || !slices.Equal(source.Paths, []string{"app.json", "icon.svg", "index.html", "new.html"}) {
		t.Errorf("its files: %s", b)
	}
	if list := textOf(e.s.readAppTool(map[string]any{"app": "demo"})); slices.ContainsFunc(extra, func(name string) bool { return strings.Contains(list, name) }) {
		t.Errorf("its files, as an AI chat sees them: %s", list)
	}
	if err := e.s.storage.keep("demo", ""); err != nil {
		t.Errorf("its backup: %v", err)
	} else if list, err := keptList(p); err != nil || len(list) != 1 {
		t.Errorf("its backup: %v %v", list, err)
	} else if k, err := readKept(p, list[0].Name()); err != nil || len(k.Files) != 4 || len(k.Folders) != 1 {
		t.Errorf("its backup: %v %+v", err, k)
	}
	ok("POST", "/shell/apps/demo/copy", `{}`, nil)
	leftOut("the copy", appDir(e.data, "demo-copy"))
	ok("PUT", "/shell/apps/demo/lock", `{"locked":true}`, nil)
	if status, page := e.page("demo", "new.html"); status != 200 || page != "<p>new</p>" {
		t.Errorf("locked: %d %s", status, page)
	}
	ok("PUT", "/shell/apps/demo/lock", `{"locked":false}`, nil)
	unpacked := t.TempDir()
	if _, err := unpackApp([]byte(ok("GET", "/shell/apps/demo/package", "", nil)), unpacked); err != nil {
		t.Errorf("its package: %v", err)
	}
	leftOut("its package", unpacked)
	folder := appFolder(t, map[string]string{"app.json": `{"id":"linked"}`, "index.html": "<p>linked</p>"})
	link(folder)
	if _, err := installFolder(e.data, folder, nil); err != nil {
		t.Fatalf("installed from a folder: %v", err)
	}
	leftOut("installed from a folder", appDir(e.data, "linked"))
	if ok("POST", "/shell/apps/demo/restore", `{"hash":"`+revs[1].Hash+`"}`, nil); e.exists("apps", "demo", "new.html") {
		t.Error("it didn't go back")
	}
	leftOut("after going back", dir)
	if slices.Contains(blobs(t, e.data), sum(beyond)) || p.has(blob(sum(beyond))) {
		t.Error("a link was followed out of the app's folder")
	}
}
