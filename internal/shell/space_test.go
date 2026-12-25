package shell

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// disk has so much left on every disk that may still be used by what nobody
// asked for.
func (e *shellEnv) disk(bytes, files uint64) {
	e.s.free = func(string) (uint64, uint64, bool) { return lastOfDisk + bytes, lastFiles + files, true }
}

func TestDiskSaysWhatIsFree(t *testing.T) {
	if free, files, known := freeSpace(t.TempDir()); !known || free == 0 || files == 0 {
		t.Fatalf("free: %d bytes, %d files, %v", free, files, known)
	}
}

// An app's page, an AI chat and a backup nobody asked for leave the last of
// the disk alone, its bytes and its files, and what they had begun goes. A turn
// that the page starts would make a folder. The person still saves, keeps a
// backup and deletes the app.
func TestLastOfTheDisk(t *testing.T) {
	for what, left := range map[string][2]uint64{"bytes": {lastOfDisk - 1, math.MaxUint64}, "files": {math.MaxUint64, lastFiles}} {
		t.Run(what, func(t *testing.T) { lastOfTheDisk(t, left) })
	}
}

func lastOfTheDisk(t *testing.T, left [2]uint64) {
	e, p := backupFixture(t)
	const state, folder = "/shell/apps/demo/state", "/shell/folders/demo/notes?op="
	e.save("demo", `{"n":1}`)
	res, _ := e.do("GET", state, "", nil)
	saved := map[string]string{"If-Match": res.Header.Get("ETag")}
	const conn = `{"app":"demo","id":"c","kind":"http","base_url":"https://api.example.test"}`
	if res, b := e.do("POST", "/shell/connections", conn, e.as("demo", nil)); res.StatusCode != 200 {
		t.Fatalf("a connection: %d %s", res.StatusCode, b)
	}
	type request struct{ method, path, body string }
	writes := []request{
		{"POST", "/shell/connections", conn},
		{"POST", "/shell/connections/demo/c/inputs", `{"inputs":{"a":"b"}}`},
		{"POST", folder + "write&path=a.txt", "a note"},
		{"POST", folder + "mkdir&path=deep/er", ""},
		{"PUT", state, `{"n":2}`},
	}
	turns := []request{
		{"POST", "/shell/turns", `{"app":"demo","prompt":"Go on","folder":"new"}`},
		{"POST", "/shell/work", `{"description":"Go on","folder":"new"}`},
	}
	e.present("claude-code")

	// What is refused for another reason makes no folder either.
	for ask, status := range map[string]int{"move&path=a.txt": 400, "write&path=.git/a": 403, "write&path=" + strings.Repeat("a/", maxAppDepth) + "a": 400} {
		if res, b := e.do("POST", folder+ask, "x", e.as("demo", nil)); res.StatusCode != status {
			t.Errorf("%s: %d %s", ask, res.StatusCode, b)
		}
	}
	e.s.free = func(string) (uint64, uint64, bool) { return left[0], left[1], true }
	for _, w := range slices.Concat(writes, turns) {
		if res, b := e.do(w.method, w.path, w.body, e.as("demo", saved)); res.StatusCode != 500 || !strings.Contains(b, errNoRoom.Error()) {
			t.Errorf("an app's page: %s %s: %d %s", w.method, w.path, res.StatusCode, b)
		}
	}
	if res, b := e.do("POST", "/shell/connections/demo/c/remove", "", e.as("demo", nil)); res.StatusCode != 200 {
		t.Errorf("an app's page removes its connection: %d %s", res.StatusCode, b)
	}
	if e.exists("folders", "demo") {
		t.Error("a write that was refused made a folder")
	}
	if _, doc := e.do("GET", state, "", nil); doc != `{"n":1}` {
		t.Errorf("the document: %s", doc)
	}
	if _, _, err := e.s.deploy(appEditor{chat: letIn("chat")}, "demo", false, []deployFile{{Path: "index.html", Text: "new"}}, nil, "change"); !errors.Is(err, errNoRoom) {
		t.Errorf("an AI chat's change: %v", err)
	}
	e.s.storage.changed("demo")
	if err := e.s.storage.flush(); !errors.Is(err, errNoRoom) {
		t.Errorf("a backup by itself: %v", err)
	}
	if list, err := keptList(p); err != nil || len(list) != 0 {
		t.Errorf("kept: %v %v", list, err)
	}

	for _, w := range writes {
		if res, b := e.do(w.method, w.path, w.body, saved); res.StatusCode/100 != 2 {
			t.Errorf("the person: %s %s: %d %s", w.method, w.path, res.StatusCode, b)
		}
	}
	body, _ := json.Marshal(map[string]string{"folder": metaOf(e.data, "demo").Storage})
	if res, b := e.do("PUT", "/shell/apps/demo/storage", string(body), nil); res.StatusCode != 200 {
		t.Errorf("a backup the person asked for: %d %s", res.StatusCode, b)
	}
	del, headers := e.deleteRequest("demo")
	if res, b := e.do("DELETE", "/shell/apps/demo", del, headers); res.StatusCode != 204 {
		t.Errorf("deleting the app: %d %s", res.StatusCode, b)
	}
}

// A change by an AI chat copies the whole app and keeps its new files there and
// among its versions'. The first change to an app of an earlier release, which
// has no version yet, keeps all of the app as one as well. Going back takes a
// whole version. There has to be room for the bytes and the files of those.
func TestRoomForTheWholeApp(t *testing.T) {
	e := newShell(t)
	backupWrite(t, filepath.Join(appDir(e.data, "demo"), "js", "app.js"), "app")
	const files = 5 // demo's three, this one and its folder
	var size uint64
	for _, name := range []string{"app.json", "index.html", "icon.svg", "js/app.js"} {
		info, err := os.Stat(filepath.Join(appDir(e.data, "demo"), name))
		if err != nil {
			t.Fatal(err)
		}
		size += uint64(info.Size()) //nolint:gosec // G115: a file's size is no less than 0
	}
	b, version := manifestOf([]entry{{Path: "app.json", SHA256: sum("a"), Size: 30}, {Path: "a/deep/page.html", SHA256: sum("b"), Size: 12}})
	if _, _, err := putBlob(e.data, bytes.NewReader(b)); err != nil {
		t.Fatal(err)
	}
	change := func() string {
		_, _, err := e.s.deploy(appEditor{chat: letIn("chat")}, "demo", false, []deployFile{{Path: "index.html", Text: "new"}, {Path: "css/site.css", Text: "body{}"}}, nil, "change")
		return errText(err)
	}
	for _, c := range []struct {
		what         string
		bytes, files uint64
		do           func() string
	}{
		{"a change", size + 2*9, files + 2 + 3, change},
		{"going back", 42, 1 + 3, func() string {
			return textOf(e.s.restoreTool(letIn("chat"), "chat", map[string]any{"app": "demo", "revision": version}))
		}},
		{"a first change", 2*size + 2*9, 2*files + 2 + 3, func() string {
			if err := os.RemoveAll(revDir(e.data, "demo")); err != nil {
				t.Fatal(err)
			}
			return change()
		}},
	} {
		e.disk(c.bytes, c.files)
		if got := c.do(); got == "" || got == errNoRoom.Error() { // no such chat was let in
			t.Errorf("%s with room for it: %q", c.what, got)
		}
		for _, less := range [][2]uint64{{1, 0}, {0, 1}} {
			e.disk(c.bytes-less[0], c.files-less[1])
			if got := c.do(); got != errNoRoom.Error() {
				t.Errorf("%s with %d bytes and %d files too few: %q", c.what, less[0], less[1], got)
			}
		}
	}
}

// A file stops when the room does, and none of it stays.
func TestFileStopsWithTheRoom(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	reads := 0
	body := whileRoom{strings.NewReader(strings.Repeat("x", 1<<20)), func(uint64) error {
		if reads++; reads > 2 {
			return errNoRoom
		}
		return nil
	}}
	if err := uploadIf(root, "big", body, nil); !errors.Is(err, errNoRoom) {
		t.Fatal(err)
	}
	if left := entryNames(t, dir); len(left) != 0 {
		t.Fatalf("left: %v", left)
	}
}
