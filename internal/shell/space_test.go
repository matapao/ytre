package shell

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// An app's page, an AI chat and a backup nobody asked for leave the last of
// the disk alone, and what they had begun goes. The person still saves, keeps
// a backup and deletes the app.
func TestLastOfTheDisk(t *testing.T) {
	e, p := backupFixture(t)
	if free, _, known := freeSpace(e.data); !known || free == 0 {
		t.Fatalf("free space: %d %v", free, known)
	}
	const state, folder = "/shell/apps/demo/state", "/shell/folders/demo/notes?op="
	e.save("demo", `{"n":1}`)
	res, _ := e.do("GET", state, "", nil)
	saved := map[string]string{"If-Match": res.Header.Get("ETag")}
	const conn = `{"app":"demo","id":"c","kind":"http","base_url":"https://api.example.test"}`
	if res, b := e.do("POST", "/shell/connections", conn, e.as("demo", nil)); res.StatusCode != 200 {
		t.Fatalf("a connection: %d %s", res.StatusCode, b)
	}
	writes := []struct{ method, path, body string }{
		{"POST", "/shell/connections", conn},
		{"POST", "/shell/connections/demo/c/inputs", `{"inputs":{"a":"b"}}`},
		{"POST", folder + "write&path=a.txt", "a note"},
		{"POST", folder + "mkdir&path=deep/er", ""},
		{"PUT", state, `{"n":2}`},
	}

	e.s.reserve = 1 << 62 // as if the disk were nearly full
	for _, w := range writes {
		if res, b := e.do(w.method, w.path, w.body, e.as("demo", saved)); res.StatusCode != 500 || !strings.Contains(b, errNoRoom.Error()) {
			t.Errorf("an app's page: %s %s: %d %s", w.method, w.path, res.StatusCode, b)
		}
	}
	if res, b := e.do("POST", "/shell/connections/demo/c/remove", "", e.as("demo", nil)); res.StatusCode != 200 {
		t.Errorf("an app's page removes its connection: %d %s", res.StatusCode, b)
	}
	if left := entryNames(t, filepath.Join(e.data, "folders", "demo", "notes")); len(left) != 0 {
		t.Errorf("left in the folder: %v", left)
	}
	if _, doc := e.do("GET", state, "", nil); doc != `{"n":1}` {
		t.Errorf("the document: %s", doc)
	}
	if _, _, err := e.s.deploy(appEditor{chat: "chat"}, "demo", false, []deployFile{{Path: "index.html", Text: "new"}}, nil, "change"); !errors.Is(err, errNoRoom) {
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

// Small files can use up how many a disk has while most of its bytes are free.
// The last of those are left as well.
func TestLastFilesOfTheDisk(t *testing.T) {
	e := newShell(t)
	_, files, known := freeSpace(e.data)
	if !known || files == 0 {
		t.Fatalf("free files: %d %v", files, known)
	}
	if files == math.MaxUint64 {
		t.Skip("this disk has no set number of files")
	}
	e.s.reserveFiles = files * 2
	if err := e.s.room(e.data, 0); !errors.Is(err, errNoRoom) {
		t.Errorf("with few files left: %v", err)
	}
	e.s.reserveFiles = 0
	if err := e.s.room(e.data, 0); err != nil {
		t.Errorf("with files left: %v", err)
	}
}

// A change by an AI chat copies the whole app, and going back a whole version,
// so there has to be room for those.
func TestRoomForTheWholeApp(t *testing.T) {
	e := newShell(t)
	b, version := manifestOf([]entry{{Path: "index.html", SHA256: sum("x"), Size: 1 << 50}}) // more than a disk has
	if _, _, err := putBlob(e.data, bytes.NewReader(b)); err != nil {
		t.Fatal(err)
	}
	if err := appendLog(e.data, "demo", logLine{Version: version}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.s.deploy(appEditor{chat: "chat"}, "demo", false, []deployFile{{Path: "index.html", Text: "new"}}, nil, "change"); !errors.Is(err, errNoRoom) {
		t.Errorf("a change: %v", err)
	}
	if res := e.s.restoreTool("chat", "chat", map[string]any{"app": "demo", "revision": version}); textOf(res) != errNoRoom.Error() {
		t.Errorf("going back: %s", textOf(res))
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
