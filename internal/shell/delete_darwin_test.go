package shell

import (
	"encoding/json"
	"io/fs"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// A file that the person locked in the Finder can't be removed, only moved with
// its folder. It keeps nothing of its app from being changed, gone back to,
// deleted or made anew, and goes at a start once it is unlocked. One whose name
// starts with a dot is set aside with what else has such a name.
func TestLockedFileIsInNobodysWay(t *testing.T) {
	for _, name := range []string{"held.txt", ".held"} {
		t.Run(name, func(t *testing.T) { lockedFile(t, name) })
	}
}

func lockedFile(t *testing.T, name string) {
	const locked = 0x2 // UF_IMMUTABLE, which syscall doesn't name
	e := newShell(t)
	held := filepath.Join(appDir(e.data, "demo"), name)
	lock := func() {
		t.Helper()
		if err := syscall.Chflags(held, locked); err != nil {
			t.Fatal(err)
		}
	}
	unlock := func() {
		_ = filepath.WalkDir(e.data, func(p string, _ fs.DirEntry, _ error) error {
			return syscall.Chflags(p, 0)
		})
	}
	t.Cleanup(unlock) // or the test's folder stays
	first := head(e.data, "demo")
	e.touch("demo", ".env", "first")
	e.touch("demo", ".later", "later")
	e.touch("demo", name, "held")
	lock()
	for _, page := range []string{"one", "two"} {
		change, _ := json.Marshal(map[string]any{"fingerprint": e.s.installedFingerprint("demo"),
			"edits": map[string]any{"files": []deployFile{{Path: "index.html", Text: page}}}})
		if res, b := e.do("POST", "/shell/apps/demo/source", string(change), map[string]string{deleteVersion: metaOf(e.data, "demo").Installation}); res.StatusCode != 200 {
			t.Fatalf("saving %s: %d %s", page, res.StatusCode, b)
		}
	}
	if res, b := e.do("POST", "/shell/apps/demo/restore", `{"hash":"`+first+`"}`, nil); res.StatusCode != 200 {
		t.Fatalf("going back: %d %s", res.StatusCode, b)
	}
	aside := filepath.Join(revDir(e.data, "demo"), "aside")
	backupCheck(t, filepath.Join(aside, ".env"), "first")
	if name == ".held" { // all from there on, in the folder it was in
		aside = filepath.Join(aside, "demo.previous")
		backupCheck(t, filepath.Join(aside, name), "held")
	}
	backupCheck(t, filepath.Join(aside, ".later"), "later")
	e.touch("demo", name, "held")
	lock()
	body, headers := e.deleteRequest("demo")
	if res, b := e.do("DELETE", "/shell/apps/demo", body, headers); res.StatusCode != 202 || !strings.Contains(b, `"cleanupPending":true`) {
		t.Fatalf("deleting: %d %s", res.StatusCode, b)
	}
	if app, err := newApp(e.data, "Demo"); err != nil || app.ID != "demo" {
		t.Fatalf("making it anew: %+v %v", app, err)
	}
	// A change that was cut off is taken back at the start, which nothing in the new folder stops.
	e.touch("demo", name, "held")
	lock()
	backupWrite(t, filepath.Join(appDir(e.data, "demo")+".previous", "app.json"), `{"id":"demo","name":"Before"}`)
	b, _ := json.Marshal(checkpoint{Had: []bool{true}, Meta: metaOf(e.data, "demo"), History: true})
	backupWrite(t, journal(e.data, "demo"), string(b))
	if err := recoverUpdates(e.data); err != nil {
		t.Fatalf("the start: %v", err)
	}
	if app, ok := e.s.installed("demo"); !ok || app.Name != "Before" {
		t.Fatalf("the change wasn't taken back: %+v", app)
	}
	clearAside(e.data)
	if !e.exists("offers") {
		t.Fatal("a locked file went")
	}
	unlock()
	if clearAside(e.data); e.exists("offers") {
		t.Fatal("it stayed once it was unlocked")
	}
}
