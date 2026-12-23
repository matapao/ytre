package shell

import (
	"path/filepath"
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
