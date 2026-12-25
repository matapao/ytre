package shell

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/matapao/ytre/internal/drivers"
	"github.com/matapao/ytre/internal/graph"
	"github.com/matapao/ytre/internal/identity"
)

func TestInvalidReplacementPreservesApp(t *testing.T) {
	e := newShell(t)
	e.save("demo", `{"before":true}`)
	pkg := string(zipOf(t, map[string]string{"demo/app.json": `{"id":"demo","graph":{"nodes":{"status":{"behind":{"client":"missing"}}}}}`, "demo/index.html": "new"}))
	st, got := e.offer(t, pkg, map[string]string{"Content-Type": "application/octet-stream"})
	if st != 200 || got.Offer == nil {
		t.Fatalf("expected a preview, got %d", st)
	}
	res, body := e.do("POST", "/shell/offers/"+got.Offer.ID, `{"keep":false,"confirmReplace":true}`, asJSON)
	if res.StatusCode < 400 {
		t.Fatal("expected invalid graph to be rejected")
	}
	if !e.exists("apps", "demo", "app.json") || !e.exists("state", "demo.json") {
		t.Errorf("HTTP %d %s; old app present %v, document present %v, revisions present %v", res.StatusCode, body, e.exists("apps", "demo"), e.exists("state", "demo.json"), exists(revDir(e.data, "demo")))
	}
}

// An app's operations are those its app.json declares as soon as it is
// installed, replaced, saved, taken back to a version or copied, and a page
// that is open hears of them.
func TestInstalledOperations(t *testing.T) {
	e := newShell(t)
	manifest := func(operation string) string {
		return `{"id":"notes","operations":[{"name":"` + operation + `","description":"Reads.","inputSchema":{"type":"object"},
			"outputSchema":{"type":"object"},"annotations":{"readOnlyHint":true}}]}`
	}
	install := func(operation string) {
		t.Helper()
		pkg := zipOf(t, map[string]string{"app.json": manifest(operation), "index.html": "<p>" + operation + "</p>"})
		st, got := e.offer(t, string(pkg), map[string]string{"Content-Type": "application/octet-stream"})
		if got.Offer == nil {
			t.Fatalf("no offer: %d %+v", st, got)
		}
		if res, b := e.do("POST", "/shell/offers/"+got.Offer.ID, `{"keep":false,"confirmReplace":true}`, asJSON); res.StatusCode != 200 {
			t.Fatalf("installing: %d %s", res.StatusCode, b)
		}
	}
	declares := func(app, operation, declared string) {
		t.Helper()
		if strings.Count(declared, `"name"`) != 1 || !strings.Contains(declared, `"name":"`+app+`.`+operation+`"`) {
			t.Fatalf("%s declares %s, want %s", app, declared, operation)
		}
	}
	install("add")
	page, declared := opOpen(t, e, "notes")
	declares("notes", "add", declared)
	_ = page.ws.CloseNow()
	install("list") // a file says nothing of where it is from: another app
	page, declared = opOpen(t, e, "notes")
	declares("notes", "list", declared)
	listed := e.revisions("notes")[0].Hash

	edit, _ := json.Marshal(map[string]any{"fingerprint": e.s.installedFingerprint("notes"),
		"edits": map[string]any{"files": []deployFile{{Path: "app.json", Text: manifest("find")}}}})
	if res, b := e.do("POST", "/shell/apps/notes/source", string(edit), map[string]string{"X-WebApps-Installation": metaOf(e.data, "notes").Installation}); res.StatusCode != 200 {
		t.Fatalf("saving: %d %s", res.StatusCode, b)
	}
	declares("notes", "find", string(page.expect("declared").body))
	if res, b := e.do("POST", "/shell/apps/notes/restore", `{"hash":"`+listed+`"}`, nil); res.StatusCode != 200 {
		t.Fatalf("going back: %d %s", res.StatusCode, b)
	}
	declares("notes", "list", string(page.expect("declared").body))
	if res, b := e.do("POST", "/shell/apps/notes/copy", `{}`, nil); res.StatusCode != 200 {
		t.Fatalf("copying: %d %s", res.StatusCode, b)
	}
	_, declared = opOpen(t, e, "notes-copy")
	declares("notes-copy", "list", declared)
}

// What becomes an app is put together in the one folder that each start
// empties, so a shell that stopped in the middle of it leaves nothing behind.
func TestPutTogetherInOneFolder(t *testing.T) {
	e, p := backupFixture(t)
	if err := e.s.storage.keep("demo", metaOf(e.data, "demo").Storage); err != nil {
		t.Fatal(err)
	}
	kept, err := keptList(p)
	if err != nil || len(kept) != 1 {
		t.Fatalf("backups: %v %v", kept, err)
	}
	folder, file := t.TempDir(), filepath.Join(t.TempDir(), "sent.webapp")
	backupWrite(t, filepath.Join(folder, "app.json"), `{"id":"added"}`)
	backupWrite(t, filepath.Join(folder, "index.html"), "added")
	backupWrite(t, file, string(zipOf(t, map[string]string{"app.json": `{"id":"sent"}`, "index.html": "sent"})))
	owner := &sourceVersion{installation: metaOf(e.data, "demo").Installation, fingerprint: e.s.installedFingerprint("demo")}

	offers := filepath.Join(e.data, "offers")
	if err := os.RemoveAll(offers); err != nil {
		t.Fatal(err)
	}
	backupWrite(t, offers, "in the way")
	there := func(what string, err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), "offers") {
			t.Errorf("%s is put together elsewhere: %v", what, err)
		}
	}
	_, err = e.s.installApp(folder)
	there("a folder", err)
	_, err = (Options{Data: e.data}).InstallFrom(t.Context(), file, "")
	there("a file", err)
	_, _, err = e.s.deploy(appEditor{owner: owner}, "demo", false, nil, nil, "Creator")
	there("a change", err)
	_, err = e.s.copyApp("demo", "", nil)
	there("a copy", err)
	_, err = newApp(e.data, "New")
	there("a new app", err)
	_, err = e.s.convertWebView(viewContent{Title: "View", Items: []viewItem{{Name: "One"}}})
	there("a View", err)
	_, b := e.do("POST", "/shell/apps/demo/storage/back", `{"name":"`+kept[0].Name()+`"}`, nil)
	there("a backup", errors.New(b))
	_, err = restoreRevision(e.data, "demo", head(e.data, "demo"), e.s, e.s.validateAppGraph, nil)
	there("a version", err)
}

// A start removes that folder, and what earlier versions put together beside
// it, as far as it can.
func TestStartClearsWhatWasPutTogether(t *testing.T) {
	e := newShell(t)
	left := []string{"offers/1/app/index.html", ".restore-1/state/doc", ".copy-1/log", ".deploying-1/a", ".new-1/a", ".webview-1/a",
		"apps/.installing-1/a", "apps/.restoring-1/a"}
	const theirs = "offer-1/letter.txt" // the person can choose the data folder
	for _, name := range append(left, theirs) {
		backupWrite(t, filepath.Join(e.data, name), "private")
	}
	clearAside(e.data)
	if !e.exists(theirs) {
		t.Error("the person's own folder went")
	}
	for _, name := range left {
		top, _, _ := strings.Cut(strings.TrimPrefix(name, "apps/"), "/")
		if e.exists(top) || e.exists("apps", top) {
			t.Errorf("%s stayed", name)
		}
	}
	if st, _ := e.page("demo", ""); st != 200 {
		t.Fatalf("the app: %d", st)
	}
}

// So does what was half written, by exactly the names the shell's writers make,
// but for what the shell that runs now writes.
func TestStartClearsWhatWasHalfWritten(t *testing.T) {
	e := newShell(t)
	inTheWay := filepath.Join(e.data, "state", "folder")
	backupWrite(t, filepath.Join(inTheWay, "file"), "")
	for what, write := range map[string]func(file string, b []byte) error{"writeAtomic": writeAtomic, "uploadIf": writeStored} {
		var left *os.LinkError
		if err := write(inTheWay, nil); !errors.As(err, &left) || !begun.MatchString(filepath.Base(left.Old)) || !strings.HasPrefix(filepath.Base(left.Old), writing) {
			t.Errorf("%s writes under another name: %v", what, err)
		}
	}
	const upload, file = "/.writing-0123456789abcdef0123456789abcdef", "/.writing-01234567-apps.json-89"
	left := []string{upload, file, "/.rules-12", "state" + upload, "sessions" + upload, "remote" + file, "remote/root" + upload, "seals" + file,
		"transactions" + file, "revisions/demo" + file, "apps/demo" + file, "apps/demo/sub" + upload, "folders/demo/notes/deep/er" + upload,
		// as released versions name them
		".registry.json-12", ".registry.json.revoked-3", ".token-4", "remote/.host.creds-7", "remote/.browser-key.pem-8", "seals/.demo.json-9",
		"transactions/.demo.json-10", "revisions/demo/.log-11"}
	others := []string{".writing-notes", ".rules-old", ".notes-2024", "mine" + upload, "state/.DS_Store", "apps/demo/.writing-2", "folders/demo/notes/.rules-1",
		"folders/demo/notes/.registry.json-12", "folders/demo/notes/.git" + upload, "folders/demo/notes/" + writing + "now",
		".Trash-1000/file"} // a volume's own, which the data folder can be
	for _, name := range append(left, others...) {
		backupWrite(t, filepath.Join(e.data, name), "half")
	}
	if err := os.Mkdir(filepath.Join(e.data, ".token-1000"), 0o700); err != nil {
		t.Fatal(err)
	}
	others = append(others, ".token-1000")
	clearAside(e.data)
	clearUploads(t.Context(), e.data)
	for _, name := range left {
		if e.exists(name) {
			t.Errorf("%s stayed", name)
		}
	}
	for _, name := range others {
		if !e.exists(name) {
			t.Errorf("%s went", name)
		}
	}
}

// Each file of a version is flushed to the disk, which takes seconds for some
// thousands, and so is each of the app's own. An install does it before it holds
// up what others do, and then moves the files it flushed into place.
func TestInstallKeepsFilesFirst(t *testing.T) {
	e := newShell(t)
	o, err := e.s.stage(found{pkg: zipOf(t, map[string]string{"app.json": `{"id":"notes"}`, "index.html": "notes"})})
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(filepath.Join(o.dir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	flushed, err := f.Stat() // Windows looks for os.Stat's file as it is compared, and it has moved then
	if err := errors.Join(err, f.Close()); err != nil {
		t.Fatal(err)
	}
	e.s.turns.mu.Lock() // the install waits here, as others would wait for it
	unlock := sync.OnceFunc(e.s.turns.mu.Unlock)
	defer unlock()
	done := make(chan int, 1)
	go func() {
		res, _ := e.do("POST", "/shell/offers/"+o.ID, `{"keep":false}`, asJSON)
		done <- res.StatusCode
	}()
	waitFile(t, filepath.Join(blobDir(e.data), sum("notes")))
	unlock()
	if st := <-done; st != 200 {
		t.Fatalf("installing: %d", st)
	}
	if runs, err := os.Stat(filepath.Join(appDir(e.data, "notes"), "index.html")); err != nil || !os.SameFile(flushed, runs) {
		t.Errorf("the app runs from another file than the one flushed: %v", err)
	}
}

// What takes effect is on the disk first, as the journal that says so is. A file
// that can't be put there stops an update while the app is as it was.
func TestUpdateIsOnTheDiskFirst(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("a file's permissions bind no one here")
	}
	e := newShell(t)
	folder := appFolder(t, map[string]string{"app.json": `{"id":"demo"}`, "index.html": "new"})
	shut := filepath.Join(folder, "js", "deep", "shut.js")
	backupWrite(t, shut, "x")
	if err := os.Chmod(shut, 0); err != nil {
		t.Fatal(err)
	}
	revMu.Lock()
	err := replaceAll(e.data, "demo", []string{folder}, func() error { return errors.New("it took effect") })
	revMu.Unlock()
	if !errors.Is(err, fs.ErrPermission) || exists(journal(e.data, "demo")) {
		t.Errorf("the update: %v", err)
	}
	backupCheck(t, filepath.Join(appDir(e.data, "demo"), "index.html"), "<p>demo</p>")
}

// A backup can take minutes, on a disk far away. What waits for one, however
// many are due, holds up nobody else. Neither does bringing one back, which
// holds up only what works in its app.
func TestBackupHoldsNobodyUp(t *testing.T) {
	e, _ := backupFixture(t)
	st := e.s.storage
	if err := st.keep("demo", ""); err != nil {
		t.Fatal(err)
	}
	kept, err := st.kept("demo")
	if err != nil || len(kept) != 1 {
		t.Fatalf("backups: %v %v", kept, err)
	}
	o, err := e.s.stage(found{pkg: zipOf(t, map[string]string{"app.json": `{"id":"notes"}`, "index.html": "notes"})})
	if err != nil {
		t.Fatal(err)
	}
	e.present("claude-code")
	others := func(t *testing.T) {
		t.Helper()
		for _, path := range []string{"/shell/apps", "/shell/turns"} { // the home, and what works now
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			req, _ := http.NewRequestWithContext(ctx, "GET", e.base+path, nil)
			req.Header.Set("Authorization", "Bearer "+e.token)
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				cancel()
				t.Fatalf("%s waits too: %v", path, err)
			}
			_ = res.Body.Close()
			cancel()
		}
	}

	t.Run("bringing one back", func(t *testing.T) {
		copying, copied := make(chan struct{}), make(chan struct{})
		var asked atomic.Int32
		st.now = func() time.Time {
			if asked.Add(1) == 1 { // as it backs up what the other replaces
				close(copying)
				<-copied
			}
			return time.Now()
		}
		goOn := sync.OnceFunc(func() { close(copied) })
		defer goOn()
		done := make(chan int, 1)
		go func() {
			res, _ := e.do("POST", "/shell/apps/demo/storage/back", `{"name":"`+kept[0].Name+`"}`, nil)
			done <- res.StatusCode
		}()
		<-copying
		others(t)
		if end := next(t, e.startTurn(`{"app":"shell","prompt":"Hello"}`), "done"); end.data["error"] == nil {
			t.Errorf("a turn of the shell's own: %v", end.data) // its driver is an empty file
		}
		for _, turn := range []string{demoMaker, `{"app":"demo","prompt":"Go on"}`} {
			if res, b := e.do("POST", "/shell/turns", turn, nil); res.StatusCode != 409 {
				t.Errorf("a turn in the app meanwhile: %d %s", res.StatusCode, b)
			}
		}
		for _, change := range [][3]string{{"PUT", "/shell/apps/demo/lock", `{"locked":true}`}, {"POST", "/shell/folders/demo/notes?op=write&path=a.txt", "a note"}, {"DELETE", "/shell/folders/demo/notes", ""}} {
			if res, b := e.do(change[0], change[1], change[2], nil); res.StatusCode != http.StatusLocked {
				t.Errorf("a change to the app meanwhile: %s %s: %d %s", change[0], change[1], res.StatusCode, b)
			}
		}
		opened := make(chan int, 1)
		go func() {
			res, _ := e.do("GET", "/apps/demo/", "", e.as("demo", nil))
			opened <- res.StatusCode
		}()
		others(t)
		select {
		case code := <-opened:
			t.Errorf("the app's page doesn't wait: %d", code)
		default:
			defer func() {
				if code := <-opened; code != 200 {
					t.Errorf("the app's page after that: %d", code)
				}
			}()
		}
		goOn()
		if code := <-done; code != 200 {
			t.Fatalf("it answers %d", code)
		}
	})

	// change waits for a backup, and once that is done another is due, until it is through.
	waits := func(what string, want int, change func() int) {
		t.Run(what, func(t *testing.T) {
			st.mu.Lock() // as a backup does
			due := true
			defer func() {
				if due {
					st.mu.Unlock()
				}
			}()
			done := make(chan int, 1)
			go func() { done <- change() }()
			for {
				for range 20 {
					others(t)
				}
				st.mu.Unlock()
				select {
				case got := <-done:
					due = false
					if got != want {
						t.Fatalf("it answers %d", got)
					}
					return
				default:
					st.mu.Lock()
				}
			}
		})
	}
	ask := func(method, path, body string, headers map[string]string) func() int {
		return func() int {
			res, _ := e.do(method, path, body, headers)
			return res.StatusCode
		}
	}
	waits("adding an app", 200, ask("POST", "/shell/offers/"+o.ID, `{"keep":false}`, asJSON))
	for what, install := range map[string]func(string) (AppInfo, error){
		"install_app":           e.s.installApp,
		"install_app in a turn": func(folder string) (AppInfo, error) { return (&turnEdits{}).install(e.s, folder) },
		"a View as an app": func(string) (AppInfo, error) {
			return e.s.convertWebView(viewContent{Title: "View", Items: []viewItem{{Name: "One"}}})
		},
	} {
		folder := appFolder(t, map[string]string{"app.json": `{"id":"` + slug(what) + `"}`, "index.html": "added"})
		waits(what, 200, func() int {
			if _, err := install(folder); err != nil {
				return 400
			}
			return 200
		})
	}
	folder, _ := json.Marshal(map[string]string{"folder": t.TempDir()})
	waits("choosing a folder", 200, ask("PUT", "/shell/apps/demo/storage", string(folder), nil))
	body, headers := e.deleteRequest("demo")
	waits("deleting an app", 204, ask("DELETE", "/shell/apps/demo", body, headers))
}

func TestBusyReplacementPreservesApp(t *testing.T) {
	e := newShell(t)
	e.save("demo", `{"before":true}`)
	if err := setMeta(e.data, "demo", func(m *appMeta) { m.Source = &source{From: "https://example.invalid/catalogue", ID: "demo"} }); err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	backupWrite(t, filepath.Join(folder, "app.json"), `{"id":"demo"}`)
	backupWrite(t, filepath.Join(folder, "index.html"), "new")
	e.s.turns.mu.Lock()
	e.s.turns.byID["busy"] = &turn{spec: turnSpec{App: "shell", Folder: "make:demo"}}
	e.s.turns.mu.Unlock()
	_, err := e.s.installApp(folder)
	if !errors.Is(err, errBusy) {
		t.Fatalf("setup error: expected busy, got %v", err)
	}
	if !e.exists("apps", "demo", "app.json") || !e.exists("state", "demo.json") {
		t.Errorf("busy refusal lost original, app present %v, state present %v", e.exists("apps", "demo"), e.exists("state", "demo.json"))
	}
}

func TestBackupRepairsDamagedFile(t *testing.T) {
	e, p := backupFixture(t)
	st := e.s.storage
	if err := st.keep("demo", ""); err != nil {
		t.Fatal(err)
	}
	entries, err := keptList(p)
	if err != nil || len(entries) != 1 {
		t.Fatalf("setup error %v", err)
	}
	k, err := readKept(p, entries[0].Name())
	if err != nil {
		t.Fatal(err)
	}
	hash := k.Files["index.html"]
	path := blob(hash)
	if err := p.root.WriteFile(path, []byte("damaged"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := st.keep("demo", ""); err != nil {
		t.Fatal(err)
	}
	if b, err := p.read(path); err != nil || string(b) == "damaged" {
		_, restoreErr := st.unpackBackup(t.TempDir(), "demo", restoreRequest{Name: entries[0].Name()}, false)
		t.Errorf("successful backup retained damaged content, restore returned %v", restoreErr)
	}
}

func TestRejectedInstallRestoresHistory(t *testing.T) {
	e := newShell(t)
	before := head(e.data, "demo")
	if err := os.MkdirAll(filepath.Dir(sealFile(e.data, "demo")), 0700); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(e.data, "incoming")
	backupWrite(t, filepath.Join(folder, "app.json"), `{"id":"demo"}`)
	backupWrite(t, filepath.Join(folder, "index.html"), "new")
	// What the old folder holds that is no app's is still there after a
	// rollback, though one of its name was set aside before.
	backupWrite(t, filepath.Join(appDir(e.data, "demo"), ".claude", "settings.json"), "mine")
	backupWrite(t, filepath.Join(revDir(e.data, "demo"), "aside", ".claude", "settings.json"), "first")
	late := errors.New("metadata write failed")
	revMu.Lock()
	err := replaceAll(e.data, "demo", []string{folder}, func() error {
		if _, err := commitLocked(e.data, "demo", "candidate"); err != nil {
			return err
		}
		if err := setMeta(e.data, "demo", func(m *appMeta) { m.Kind = "shipped"; m.Locked = true }); err != nil {
			return err
		}
		if err := writeAtomic(sealFile(e.data, "demo"), []byte("{}")); err != nil {
			return err
		}
		return late
	})
	revMu.Unlock()
	if !errors.Is(err, late) {
		t.Fatal(err)
	}
	backupCheck(t, filepath.Join(appDir(e.data, "demo"), "index.html"), "<p>demo</p>")
	backupCheck(t, filepath.Join(appDir(e.data, "demo"), ".claude", "settings.json"), "mine")
	if m := metaOf(e.data, "demo"); m.Locked || m.Kind != "folder" || exists(sealFile(e.data, "demo")) {
		t.Fatalf("settings or seal survived rollback: %+v", m)
	}
	if before != head(e.data, "demo") {
		t.Error("old files restored but current revision points at rejected candidate")
	}
}

func TestCatalogueSharesIconRequests(t *testing.T) {
	var count atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { count.Add(1); _, _ = w.Write([]byte("<svg/>")) }))
	defer srv.Close()
	c := catalogue{Apps: make([]listing, 12)}
	for i := range c.Apps {
		c.Apps[i].Icon = srv.URL + "/shared.svg"
	}
	withIcons(t.Context(), &c)
	if !strings.HasPrefix(c.Apps[0].Icon, "data:") {
		t.Fatal("image not loaded")
	}
	if count.Load() != 1 {
		t.Errorf("%d requests for one shared icon", count.Load())
	}
}

func TestBackupPrunesOnlyOwnSnapshots(t *testing.T) {
	e, p := backupFixture(t)
	st := e.s.storage
	ts := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	st.now = func() time.Time { ts = ts.Add(time.Second); return ts }
	if err := st.keep("demo", ""); err != nil {
		t.Fatal(err)
	}
	owner := st.owner
	st.owner = "second"
	st.computer = "second"
	if err := st.keep("demo", ""); err != nil {
		t.Fatal(err)
	}
	st.owner = owner
	st.computer = computerName()
	if err := st.keep("demo", ""); err != nil {
		t.Fatal(err)
	}
	if list, err := keptList(p); err != nil || len(list) != 2 {
		t.Fatal("duplicate snapshot displaced history", len(list), err)
	}
	for i := range keepNewest {
		e.save("demo", fmt.Sprint(i))
		if err := st.keep("demo", ""); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := keptList(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, ent := range entries {
		k, err := readKept(p, ent.Name())
		if err != nil {
			t.Fatal(err)
		}
		if k.Owner == "second" {
			return
		}
	}
	t.Error("all recovery points for second computer disappeared after first computer pruned its own")
}

func TestReplacementRetiresOldOriginAndState(t *testing.T) {
	e := newShell(t)
	old := e.as("demo", nil)
	spec := turnSpec{App: "demo", driver: drivers.Driver{Kind: "codex"}, Folder: "work", Session: "existing"}
	if e.s.turns.rememberSession(spec, spec.Session) == "" {
		t.Fatal("session setup")
	}
	pending := e.s.state("demo")
	_, v, err := pending.read()
	if err != nil {
		t.Fatal(err)
	}
	pkg := string(zipOf(t, map[string]string{"demo/app.json": `{"id":"demo","name":"Replacement"}`, "demo/index.html": "new"}))
	st, got := e.offer(t, pkg, map[string]string{"Content-Type": "application/octet-stream"})
	if st != 200 || got.Offer == nil {
		t.Fatal("offer failed")
	}
	res, _ := e.do("POST", "/shell/offers/"+got.Offer.ID, `{"keep":false,"confirmReplace":true}`, asJSON)
	if res.StatusCode != 200 {
		t.Fatalf("replacement %d", res.StatusCode)
	}
	if _, _, err := pending.write([]byte("true"), v); !errors.Is(err, errStale) {
		t.Fatal("old document still writable", err)
	}
	if res, _ := e.do("GET", "/apps/demo/", "", old); res.StatusCode != 421 {
		t.Fatal("old origin accepted", res.StatusCode)
	}
	if got, page := e.page("demo", ""); got != 200 || page != "new" {
		t.Fatal("new origin unavailable", got, page)
	}
	if kind, _ := e.s.turns.issuer(spec); kind != "" {
		t.Fatal("old driver session was inherited")
	}
	if e.as("demo", nil)["Authorization"] == old["Authorization"] {
		t.Fatal("token reused")
	}
	if res, _ := e.do("PUT", "/shell/apps/demo/lock", `{"locked":true}`, map[string]string{"X-WebApps-Installation": ""}); res.StatusCode != 409 {
		t.Fatal("stale editor accepted", res.StatusCode)
	}
	if err := os.Remove(metaFile(e.data)); err != nil {
		t.Fatal(err)
	}
	if res, _ := e.do("GET", "/apps/demo/", "", old); res.StatusCode != 421 {
		t.Fatal("old origin revived after loss of settings")
	}
}

func TestRestoreCannotResurrectMakerLock(t *testing.T) {
	e := newShell(t)
	src := &source{From: "https://catalogue.example.invalid/apps", ID: "notes"}
	add := func(manifest string) {
		dir := appFolder(t, map[string]string{"app.json": manifest, "index.html": "<p>notes</p>"})
		if _, err := e.s.installWithSource(dir, "catalogue", src); err != nil {
			t.Fatal(err)
		}
	}
	add(`{"id":"notes","version":"1.0.0","editable":false}`)
	before := head(e.data, "notes")
	if _, ok := e.s.verifiedApp("notes"); !ok {
		t.Fatal("initial app failed to verify")
	}
	add(`{"id":"notes","version":"2.0.0","editable":true}`)
	if _, ok := e.s.verifiedApp("notes"); !ok || metaOf(e.data, "notes").Locked {
		t.Fatal("updated app is not editable")
	}
	r, _ := e.do("POST", "/shell/apps/notes/restore", `{"hash":"`+before+`"}`, asJSON)
	_, ok := e.s.verifiedApp("notes")
	if !ok || r.StatusCode < 400 {
		t.Errorf("restore HTTP %v made the app unservable. The original supplier is accepted: %v", r.StatusCode, metaOf(e.data, "notes").replaceable(src) == nil)
	}
}

func restoreChecked(data, id, hash string, check func(AppInfo) error) (string, error) {
	return restoreRevision(data, id, hash, nil, check, nil)
}

func TestHistoryIncludesIgnoredAssets(t *testing.T) {
	e := newShell(t)
	folder := appFolder(t, map[string]string{"app.json": `{"id":"history","version":"1.0.0"}`, "index.html": "original", "asset.js": "original code", ".gitignore": "asset.js\n"})
	if _, err := e.s.installWithSource(folder, "fixture", nil); err != nil {
		t.Fatal(err)
	}
	before := head(e.data, "history")
	file := filepath.Join(appDir(e.data, "history"), "asset.js")
	if _, err := os.Stat(file); err != nil {
		t.Fatal(err)
	}
	backupWrite(t, filepath.Join(appDir(e.data, "history"), "index.html"), "changed")
	if _, err := restoreChecked(e.data, "history", before, e.s.validateAppGraph); err != nil {
		t.Fatal(err)
	}
	backupCheck(t, file, "original code")
}

func TestFileCannotInheritAnotherFile(t *testing.T) {
	e := newShell(t)
	for _, v := range []string{"1", "2"} {
		folder := t.TempDir()
		file := filepath.Join(folder, "notes.webapp")
		if err := os.WriteFile(file, zipOf(t, map[string]string{"app.json": `{"id":"notes","version":"` + v + `"}`, "index.html": "v" + v}), 0600); err != nil {
			t.Fatal(err)
		}
		_, err := (Options{Data: e.data}).InstallFrom(t.Context(), file, "")
		if v == "1" {
			if err != nil {
				t.Fatal(err)
			}
			e.save("notes", `{"title":"old"}`)
		} else {
			if errors.Is(err, errElsewhere) {
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if e.exists("state", "notes.json") {
				t.Error("the second file package retained the first package's document")
			}
		}
	}
}

func TestSettlementRequiresDecision(t *testing.T) {
	e := newShell(t)
	n := e.s.g.Node("demo_send")
	req, err := e.s.g.Plan(n, map[string]any{"text": "fixture"})
	if err != nil {
		t.Fatal(err)
	}
	req.Origin = &graph.Origin{App: "demo"}
	held, _ := e.s.srv.Held(e.s.srv.Start(n, req, "").ID)
	if held.Waiting == "" {
		t.Fatal("missing item")
	}
	res, _ := e.do("POST", "/shell/held/"+held.Waiting+"/settle", "{}", asJSON)
	it, _ := e.s.srv.ItemOf(held.Waiting, "")
	if res.StatusCode != 400 || it.Settled != nil {
		t.Error("a body without an arrival decision marked a pending outbox item as not arrived")
	}
	if err := e.s.resetApp("demo"); err != nil {
		t.Fatal(err)
	}
}

func TestCopyAndRestoreResolveLocalTools(t *testing.T) {
	e := newShell(t)
	name := "demo_send"
	source := e.s.g.Node(name)
	first := head(e.data, "demo")
	verify := func(id string) {
		t.Helper()
		ts := e.s.turns
		local := ts.resolveTool(name, id)
		if local == nil || e.s.g.AppOf(local) != id || ts.othersTool(local, id) || (id != "demo" && !ts.othersTool(source, id)) {
			t.Fatalf("%s has the wrong tool owner", id)
		}
		origin := &graph.Origin{App: id, Turn: "copy-test"}
		tr := &turn{ID: origin.Turn, spec: turnSpec{App: id, Tools: raws(`"demo_send"`)}}
		if err := e.s.turns.validateTurnTools(&tr.spec); err != nil {
			t.Fatal(err)
		}
		exposed, missing := ts.exposed(tr)
		if len(missing) != 0 {
			t.Fatal(missing)
		}
		server := ts.server(tr, origin, exposed, "")
		ct, st := mcp.NewInMemoryTransports()
		ss, err := server.Connect(t.Context(), st, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = ss.Close() }()
		cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(t.Context(), ct, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = cs.Close() }()
		list, err := cs.ListTools(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, tool := range list.Tools {
			if tool.Name == name {
				return
			}
		}
		t.Fatalf("%s did not present its page's tool name", id)
	}
	verify("demo")
	id := "demo"
	for range 2 {
		res, b := e.do("POST", "/shell/apps/"+id+"/copy", `{"name":"Snapshot"}`, asJSON)
		var app AppInfo
		if res.StatusCode != 200 || json.Unmarshal([]byte(b), &app) != nil {
			t.Fatal(res.StatusCode, b)
		}
		id = app.ID
		verify(id)
		if res, b = e.do("POST", "/shell/apps/"+id+"/restore", `{"hash":"`+first+`"}`, asJSON); res.StatusCode != 200 {
			t.Fatal(res.StatusCode, b)
		}
		verify(id)
	}
	verify("demo")
}

func TestRejectedCopyLeavesNothing(t *testing.T) {
	e := newShell(t)
	if err := e.s.g.Replace("fixture", nil, map[string]*graph.Node{copyNodeName("demo-copy", "demo_send"): {Description: "Reserved."}}); err != nil {
		t.Fatal(err)
	}
	if res, _ := e.do("POST", "/shell/apps/demo/copy", "{}", asJSON); res.StatusCode < 400 || e.exists("apps", "demo-copy") || e.exists("revisions", "demo-copy") {
		t.Fatal("invalid graph left a copy")
	}
	backupWrite(t, filepath.Join(e.data, "state", "demo-copy.json"), "true")
	if id, err := freeID(e.data, "demo-copy"); err != nil || id == "demo-copy" {
		t.Fatal(id, err)
	}
}

func TestShippedLegacyPermissions(t *testing.T) {
	e := newShell(t)
	if err := setMeta(e.data, "demo", func(m *appMeta) { *m = appMeta{} }); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	backupWrite(t, filepath.Join(dir, "demo", "app.json"), `{"id":"demo","version":"2.0.0"}`)
	backupWrite(t, filepath.Join(dir, "demo", "index.html"), "new")
	reg := filepath.Join(e.data, "registry.json")
	backupWrite(t, reg, `[{"app":"demo","id":"own","kind":"http"},{"app":"other","id":"shared","kind":"http","apps":["demo","notes"]}]`)
	// The replacement can't commit if an old grant can't be read.
	backupWrite(t, filepath.Join(remoteDir(e.data), "state.json"), "{")
	if _, err := scanShipped(e.data, dir, e.s.srv, nil); err == nil {
		t.Fatal("installed with unreadable device permissions")
	}
	backupCheck(t, filepath.Join(appDir(e.data, "demo"), "index.html"), "<p>demo</p>")
	rm := e.s.remote
	rm.mu.Lock()
	rm.devices["phone"] = &Device{ID: "phone", Apps: []string{"demo", "notes"}, Keys: map[string]string{"demo": "old"}, Approved: true, Added: time.Now()}
	err := rm.saveLocked()
	rm.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	rules := filepath.Join(e.data, "custom-rules.json")
	if err := e.s.srv.LoadRules(rules); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"demo_send", "other_call"} {
		if res, b := e.do("POST", "/rules", `{"box":"outbox","node":"`+name+`","decision":"allow"}`, asJSON); res.StatusCode != 200 {
			t.Fatal(b)
		}
	}
	if added, err := scanShipped(e.data, dir, e.s.srv, nil); err != nil || len(added) != 1 {
		t.Fatal(added, err)
	}
	r, _, err := readRegistry(reg)
	if err != nil || r.conns["demo.own"] != nil || r.conns["other.shared"] == nil || strings.Join(r.conns["other.shared"].Apps, ",") != "notes" {
		t.Errorf("incorrect connector retirement: %v", err)
	}
	fresh, err := openRemote(e.s)
	if err != nil || fresh.devices["phone"] == nil || fresh.devices["phone"].Keys["demo"] != "" || strings.Join(fresh.devices["phone"].Apps, ",") != "notes" {
		t.Errorf("incorrect device retirement: %v", err)
	}
	raw, err := readProfileFile(rules)
	if err != nil || strings.Contains(string(raw), "demo_send") || !strings.Contains(string(raw), "other_call") {
		t.Errorf("incorrect rule retirement: %v", err)
	}
	// Later updates to this bundled app keep its new permission.
	const current = `[{"app":"demo","id":"new","kind":"http"}]`
	backupWrite(t, reg, current)
	backupWrite(t, filepath.Join(dir, "demo", "app.json"), `{"id":"demo","version":"3.0.0"}`)
	if added, err := scanShipped(e.data, dir, e.s.srv, nil); err != nil || len(added) != 1 {
		t.Fatal(added, err)
	}
	backupCheck(t, reg, current)
}

func TestShippedUpdateRequiresOfflineProfile(t *testing.T) {
	e := newShell(t)
	dir := t.TempDir()
	write := func(id, v string) {
		backupWrite(t, filepath.Join(dir, id, "app.json"), `{"id":"`+id+`","version":"`+v+`"}`)
		backupWrite(t, filepath.Join(dir, id, "index.html"), v)
	}
	write("demo", "3.0.0")
	write("bundled", "1.0.0")
	if added, err := scanShipped(e.data, dir, e.s.srv, nil); err != nil || len(added) != 1 || added[0].ID != "bundled" {
		t.Fatal(added, err)
	}
	if st, body := e.page("demo", ""); st != 200 || body != "<p>demo</p>" || e.s.g.Node("demo_send") == nil {
		t.Fatal("shipped app replaced unrelated live graph")
	}
	write("bundled", "2.0.0")
	lock, err := lockProfile(e.data)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lock.Close() }()
	if err := Serve(t.Context(), Options{Data: e.data, Addr: "127.0.0.1:0"}); err == nil || !strings.Contains(err.Error(), "exclusively") {
		t.Fatal("updated live profile")
	}
	if _, err := installFolder(e.data, filepath.Join(dir, "demo"), nil); err == nil {
		t.Fatal("installed in a live profile")
	}
	if pending, err := scanShipped(e.data, dir, nil, nil); err != nil || len(pending) != 1 {
		t.Fatal(pending, err)
	}
	backupCheck(t, filepath.Join(appDir(e.data, "bundled"), "index.html"), "1.0.0")
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	if added, err := scanShipped(e.data, dir, e.s.srv, nil); err != nil || len(added) != 1 {
		t.Fatal(added, err)
	}
	backupCheck(t, filepath.Join(appDir(e.data, "bundled"), "index.html"), "2.0.0")
	write("bundled", "3.0.0")
	backupWrite(t, filepath.Join(dir, "bundled", "app.json"), `{"id":"bundled","version":"3.0.0","graph":{"nodes":{"reserved":{"description":"Bundled"}}}}`)
	config := []byte(`{"nodes":{"reserved":{"description":"Owner"}}}`)
	graphFile := filepath.Join(t.TempDir(), "graph.json")
	backupWrite(t, graphFile, string(config))
	opts := Options{Graph: graphFile, Data: e.data}
	folder := appFolder(t, map[string]string{"app.json": `{"id":"extra","graph":{"nodes":{"reserved":{"description":"Local"}}}}`, "index.html": "extra"})
	if _, err := opts.InstallFrom(t.Context(), folder, ""); err == nil || e.exists("apps", "extra") {
		t.Fatal("command ignored configured graph")
	}
	if _, err := scanShipped(e.data, dir, e.s.srv, config); err == nil {
		t.Fatal("bundled update ignored the configured graph")
	}
	backupCheck(t, filepath.Join(appDir(e.data, "bundled"), "index.html"), "2.0.0")
}

func TestOfflineInstallValidation(t *testing.T) {
	e := newShell(t)
	for _, m := range []string{
		`{"id":"other","ID":"wrong"}`, `{"id":"wrong","id":"other"}`, `{"id":"other","Version":"1"}`, `{"id":"other","editable":false}`,
		`{"id":"other","graph":{"nodes":{"demo_send":{"description":"Collision."}}}}`,
		`{"id":"other","graph":{"nodes":{"other":{"behind":{"client":"missing"}}}}}`,
	} {
		dir := appFolder(t, map[string]string{"app.json": m, "index.html": "new"})
		if _, err := installFolder(e.data, dir, nil); err == nil || e.exists("apps", "other") {
			t.Errorf("installed invalid app %s", m)
		}
	}
}

func TestCatalogueConsistency(t *testing.T) {
	const from = "https://catalogue.invalid/"
	if _, ok := readCatalogue([]byte(`{"apps":[{"id":"demo","package":"/one"},{"id":"demo","package":"/two"}]}`), from); ok {
		t.Fatal("duplicate listing")
	}
	if c, ok := readCatalogue([]byte(`{"apps":[{"id":"empty"},{"id":"demo","package":"/one"}]}`), from); !ok || len(c.Apps) != 1 || c.Apps[0].ID != "demo" {
		t.Fatal("incomplete listing")
	}
	dir := appFolder(t, map[string]string{"app.json": `{"id":"other","graph":{"clients":{"one":{"kind":"mcp","base_url":"https://old.example.invalid","url":"https://new.example.invalid"},"two":{"kind":"http","base_url":"https://second.example.invalid/hidden?q=private","url":42}}}}`})
	app, err := readApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	if hosts := strings.Join(servicesIn(app), ","); !strings.Contains(hosts, "new.example.invalid") || !strings.Contains(hosts, "second.example.invalid") || strings.Contains(hosts, "private") || strings.Contains(hosts, "old.example.invalid") {
		t.Fatal("incorrect MCP endpoint", hosts)
	}
}

func TestBackupWriteLimits(t *testing.T) {
	e, p := backupFixture(t)
	for _, l := range []snapshotLimit{{bytes: 1, entries: maxAppEntries}, {bytes: maxBackupBytes, entries: 1}} {
		if err := l.add(p, appDir(e.data, "demo"), notServed, map[string]string{}); err == nil {
			t.Fatal("unrestorable backup accepted")
		}
	}
	if _, err := e.s.storage.destination(appDir(e.data, "demo"), "demo"); err == nil {
		t.Fatal("accepted backup inside the app")
	}
	backupWrite(t, filepath.Join(e.data, "state", "demo.json"), "{")
	if err := e.s.storage.keep("demo", ""); err == nil {
		t.Fatal("invalid document was backed up")
	}
}

func TestDeployRejectsMalformedFilesBeforeCreation(t *testing.T) {
	e := newShell(t)
	for _, file := range []string{`{"path":"index.html"}`, `{"path":"index.html","text":null}`, `{"path":"index.html","text":1}`, `{"path":null,"text":""}`} {
		var args map[string]any
		if err := json.Unmarshal([]byte(`{"files":[`+file+`]}`), &args); err != nil {
			t.Fatal(err)
		}
		if _, _, err := decodeEdits(args); err == nil {
			t.Fatal(file)
		}
	}
	if _, _, err := e.s.deploy(appEditor{chat: letIn("test")}, "Draft", true, []deployFile{{Path: "app.json", Text: "{"}}, nil, "New"); err == nil || e.exists("apps", "draft") || e.exists("revisions", "draft") {
		t.Fatal("failed deployment created an app")
	}
}

// An app installed from a folder leaves out what a name that starts with a
// dot holds, as one from a package does, so a driver started in it for
// Creator reads none of it. Creator starts none where a driver or the Git it
// runs would read more than files.
func TestInstallLeavesOutDotted(t *testing.T) {
	e := newShell(t)
	manifest, err := readAppFile(appDir(e.data, "demo"), "app.json")
	if err != nil {
		t.Fatal(err)
	}
	src := appFolder(t, map[string]string{"app.json": strings.Replace(string(manifest), "1.0.0", "1.1.0", 1), "index.html": "<p>demo 2</p>"})
	for name, body := range map[string]string{".claude/settings.json": "{}", ".mcp.json": "{}", "assets/.git/config": "[core]", "assets/a.css": "p{}"} {
		backupWrite(t, filepath.Join(src, filepath.FromSlash(name)), body)
	}
	backupWrite(t, filepath.Join(appDir(e.data, "demo"), ".git", "config"), "[core]")
	if _, err := installFolder(e.data, src, nil); err != nil {
		t.Fatal(err)
	}
	if e.exists("apps", "demo", ".claude") || e.exists("apps", "demo", ".mcp.json") || e.exists("apps", "demo", "assets", ".git") || !e.exists("apps", "demo", "assets", "a.css") {
		t.Fatal("what an installed app keeps")
	}
	if e.exists("apps", "demo", ".git") || !e.exists("revisions", "demo", "aside", ".git", "config") {
		t.Fatal("what the app's folder held before wasn't set aside with its history")
	}
	if err := driverMayStart(appDir(e.data, "demo")); err != nil {
		t.Fatal(err)
	}
	backupWrite(t, filepath.Join(appDir(e.data, "demo"), "HEAD"), "ref: refs/heads/main\n")
	if err := driverMayStart(appDir(e.data, "demo")); err == nil {
		t.Fatal("a driver for Creator in what Git reads as a repository")
	}
}

// A turn lasts at most 3 hours: then it ends, whatever its driver is doing.
func TestTurnLife(t *testing.T) {
	e := newShell(t)
	fakeDriver(t, e) // it waits until it is stopped
	if e.s.turns.life != 3*time.Hour {
		t.Fatalf("a turn's life: %v", e.s.turns.life)
	}
	e.s.turns.life = time.Second
	tr, err := e.s.turns.Start(turnSpec{App: "demo", Prompt: "hi"})
	if err != nil {
		t.Fatal(err)
	}
	ended := make(chan bool, 1)
	go func() {
		tr.mu.Lock()
		for tr.Ended.IsZero() {
			tr.cond.Wait()
		}
		failed := tr.failed && tr.Ended.Sub(tr.Started) >= time.Second
		tr.mu.Unlock()
		ended <- failed
	}()
	select {
	case failed := <-ended:
		if !failed {
			t.Fatal("a turn past its life succeeded, or one ended before it")
		}
	case <-time.After(20 * time.Second):
		t.Fatal("a turn outlived its life")
	}
}

func TestTurnBudgetsAndAskFailure(t *testing.T) {
	e := newShell(t)
	ts := e.s.turns
	for i := range maxAppTurns + 3 {
		id := fmt.Sprint(i)
		tr := &turn{ID: id, spec: turnSpec{App: "demo"}}
		if i >= maxAppTurns {
			tr.Ended = time.Now()
			tr.requestBytes = maxHistoryBytes
		}
		ts.byID[id] = tr
		ts.order = append(ts.order, id)
	}
	if ts.admitLocked("demo") || !ts.admitLocked("other") || len(ts.order) != maxAppTurns+1 {
		t.Fatal("history or admission unbounded", ts.order)
	}
	// 24 at once in all, however few each app has.
	for i := range maxActiveTurns - maxAppTurns {
		if !ts.admitLocked("fresh") {
			t.Fatalf("refused with %d running", maxAppTurns+i)
		}
		id := fmt.Sprint("other-", i)
		ts.byID[id] = &turn{ID: id, spec: turnSpec{App: fmt.Sprint("app-", i%4)}}
		ts.order = append(ts.order, id)
	}
	if ts.admitLocked("fresh") {
		t.Fatal("more than 24 turns at once")
	}
	for i := range maxActiveTurns - maxAppTurns {
		id := fmt.Sprint("other-", i)
		delete(ts.byID, id)
		ts.order = slices.DeleteFunc(ts.order, func(o string) bool { return o == id })
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	tr := &turn{ID: "ask", spec: turnSpec{App: "demo"}, cancel: cancel, asks: make(chan struct{}, 1)}
	tr.cond = sync.NewCond(&tr.mu)
	res := ts.askNode(ctx, tr, &graph.Origin{App: "demo", Turn: tr.ID}, askedNode(t), nil)
	if !res.IsError || len(tr.events) != 2 || !strings.Contains(string(tr.events[1].Data), `"state":"done"`) {
		t.Fatal("missing ask completion")
	}
	tr.eventBytes = maxEventBytes
	tr.say("extra")
	tr.emit("done", map[string]any{"ok": true})
	if ctx.Err() == nil || len(tr.events) != 3 || !strings.Contains(string(tr.events[2].Data), `"ok":false`) {
		t.Fatal("overflow was not stopped and reported")
	}
}

// askedNode is a node a turn may ask, run by the turn's driver.
func askedNode(t *testing.T) graphNode {
	var n graphNode
	if err := json.Unmarshal([]byte(`{"id":"one","run":{}}`), &n); err != nil {
		t.Fatal(err)
	}
	return n
}

// An agent a turn asks works in the turn's own folder, reading what the turn
// made there, even when that folder is the turn's scratch one.
func TestAskedAgentWorksInTheTurnsFolder(t *testing.T) {
	e := newShell(t)
	out := fakeDriver(t, e)
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	tr := &turn{ID: "asks", spec: turnSpec{App: "demo", Folder: "none", driver: e.s.order()[0]}, cancel: cancel, asks: make(chan struct{}, 1), dir: dir}
	tr.cond = sync.NewCond(&tr.mu)
	n, done := askedNode(t), make(chan *mcp.CallToolResult, 1)
	go func() {
		done <- e.s.turns.askNode(ctx, tr, &graph.Origin{App: "demo", Turn: tr.ID}, n, map[string]any{"question": "What's there?"})
	}()
	waitFile(t, filepath.Join(out, "ready"))
	cwd := strings.TrimSpace(waitFile(t, filepath.Join(out, "cwd")))
	if args := waitFile(t, filepath.Join(out, "args")); strings.Contains(args, "--permission-prompt-tool") {
		t.Fatalf("an asked agent's permission questions go somewhere: %s", args)
	}
	if err := os.WriteFile(filepath.Join(out, "go"), []byte("Notes\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if res := <-done; res.IsError {
		t.Fatalf("ask failed: %+v", res.Content)
	}
	if want, _ := filepath.EvalSymlinks(dir); cwd != want && cwd != dir {
		t.Fatalf("asked agent worked in %q, not the turn's %q", cwd, dir)
	}
}

func TestTurnServerClosesOutstandingCalls(t *testing.T) {
	e := newShell(t)
	server := mcp.NewServer(&mcp.Implementation{Name: "lifetime", Version: "1"}, nil)
	started, finished := make(chan struct{}), make(chan struct{})
	server.AddTool(&mcp.Tool{Name: "work", InputSchema: map[string]any{"type": "object"}}, func(ctx context.Context, _ *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		close(started)
		<-ctx.Done()
		close(finished)
		return nil, ctx.Err()
	})
	key, stop := e.s.turns.serve(t.Context(), server)
	defer stop()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cs := connectMCP(t, e, key)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = cs.CallTool(ctx, &mcp.CallToolParams{Name: "work", Arguments: map[string]any{}})
	}()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("client never started")
	}
	stop()
	select {
	case <-finished:
	default:
		t.Fatal("turn stopped with an active call")
	}
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("client did not return")
	}
	if st, _ := e.loopback("/mcp", key)(oldList, map[string]string{"Content-Type": "application/json"}); st != 401 {
		t.Fatal("a retired token still reaches the server")
	}
}

func TestToolResolutionPreservesDistinctNames(t *testing.T) {
	e := newShell(t)
	if err := e.s.g.Replace("fixture", nil, map[string]*graph.Node{"send": {Description: "A different tool."}}); err != nil {
		t.Fatal(err)
	}
	if e.s.turns.resolveTool("send", "demo") != e.s.g.Node("send") {
		t.Fatal("normal tool shadowed")
	}
	if copyNodeName("demo-copy", "send") == copyNodeName("demo-copy", "demo_send") {
		t.Fatal("copy merged distinct names")
	}
}

func TestBackupDoesNotFollowLinksBackToProfile(t *testing.T) {
	e := newShell(t)
	parent := filepath.Dir(e.data)
	backups := filepath.Join(parent, identity.This.Name)
	if err := os.Mkdir(backups, 0700); err != nil {
		t.Fatal(err)
	}
	target, err := filepath.Rel(backups, appDir(e.data, "demo"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(backups, "demo")); err != nil {
		t.Skip("symlinks unavailable")
	}
	if err := e.s.storage.keep("demo", parent); err == nil || e.exists("apps", "demo", "files") {
		t.Fatal("backup wrote into its source")
	}
}

func TestBusyAppRetainsWorkingFolderOnRestore(t *testing.T) {
	e, _ := backupFixture(t)
	e.s.turns.mu.Lock()
	e.s.turns.byID["busy"] = &turn{spec: turnSpec{App: "demo", Folder: "work"}}
	e.s.turns.mu.Unlock()
	if r, _ := e.do("POST", "/shell/apps/demo/storage/back", `{"name":"version"}`, asJSON); r.StatusCode != 423 {
		t.Fatal("bringing back an app that a turn works in", r.StatusCode)
	}
}
func TestBackupRequiresRestorableIdentity(t *testing.T) {
	e, p := backupFixture(t)
	st := e.s.storage
	if err := st.keep("demo", ""); err != nil {
		t.Fatal(err)
	}
	list, err := keptList(p)
	if err != nil || len(list) != 1 {
		t.Fatal(err)
	}
	k, err := readKept(p, list[0].Name())
	if err != nil {
		t.Fatal(err)
	}
	k.App = "other"
	b, err := json.Marshal(k)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.write("kept/"+list[0].Name(), b); err != nil {
		t.Fatal(err)
	}
	if err := st.keep("demo", ""); err != nil {
		t.Fatal(err)
	}
	if list, err := keptList(p); err != nil || len(list) != 2 {
		t.Fatal("wrong identity counted as a duplicate")
	}
}

func TestLauncherOnlyReadsStoredToken(t *testing.T) {
	t.Setenv("WEBAPPS_SHELL_APPROVER_TOKEN", "")
	data := t.TempDir()
	if _, err := storedToken(data); !os.IsNotExist(err) {
		t.Fatal("launcher initialized credentials")
	}
	owner, err := readToken(data)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := storedToken(data); err != nil || got != owner {
		t.Fatal("launcher did not read owner credentials")
	}
	file := filepath.Join(data, "token")
	backupWrite(t, file, "incomplete")
	if _, err := readToken(data); err == nil {
		t.Fatal("silently replaced an unreadable credential")
	}
	backupCheck(t, file, "incomplete")
}

func TestReplacementNeedsEntryPage(t *testing.T) {
	e := newShell(t)
	e.save("demo", `{"before":true}`)
	history := head(e.data, "demo")
	origin := e.s.appHost("demo")
	pkg := string(zipOf(t, map[string]string{"app.json": `{"id":"demo"}`}))
	if status, got := e.offer(t, pkg, map[string]string{"Content-Type": "application/octet-stream"}); status != 400 {
		if got.Offer != nil {
			res, _ := e.do("POST", "/shell/offers/"+got.Offer.ID, `{"keep":false,"confirmReplace":true}`, asJSON)
			t.Errorf("missing entry page accepted at preview, install returned %d", res.StatusCode)
		} else {
			t.Errorf("preview returned %d", status)
		}
	}
	// Check the staged tree too, independently of the offer.
	dir := appFolder(t, map[string]string{"app.json": `{"id":"demo"}`})
	if _, err := e.s.installWithSource(dir, "a file", nil); err == nil {
		t.Error("replaced a working app without a root page")
	}
	_, doc := e.do("GET", "/shell/apps/demo/state", "", nil)
	if doc != `{"before":true}` || head(e.data, "demo") != history || e.s.appHost("demo") != origin {
		t.Error("failed replacement altered the prior installation")
	}
}

// Windows moves no folder with an open file in it, such as one a page reads.
func TestReplacementWaitsForAnOpenFile(t *testing.T) {
	e := newShell(t)
	file := filepath.Join(appDir(e.data, "demo"), "index.html")
	f, err := os.Open(file) //nolint:gosec // G304: a file of the test's own app
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(200*time.Millisecond, func() { _ = f.Close() })
	replaceFromFile(t, e, "demo")
	backupCheck(t, file, "updated")
}

func TestManifestHasOneMeaning(t *testing.T) {
	for _, raw := range []string{
		`{"id":"other","editable":false,"editable":true}`,
		`{"id":"other","editable":false,"Editable":true}`,
		`{"id":"other","https":[],"HTTPS":[]}`,
		`{"id":"other","verſion":"2"}`,
		`{"id":"other","graph":{"clients":{"api":{"kind":"mcp","url":"a","url":"b"}}}}`,
	} {
		if _, err := readApp(appFolder(t, map[string]string{"app.json": raw})); err == nil {
			t.Errorf("accepted ambiguous app.json %s", raw)
		}
	}
}

func TestOfferNeedsOneInstallationChoice(t *testing.T) {
	e := newShell(t)
	for _, body := range []string{`{"keep":true,"keep":false}`, `{"keep":true,"Keep":false}`, `{"keep":true,"Keep":false}`, `{"keep":false,"confirmReplace":false,"confirmReplace":true}`} {
		if res, _ := e.do("POST", "/shell/offers/missing", body, asJSON); res.StatusCode != 400 {
			t.Errorf("accepted ambiguous choice %s, status %d", body, res.StatusCode)
		}
	}
}
