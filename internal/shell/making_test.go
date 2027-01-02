package shell

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// appFolder writes an app's folder with these files.
func appFolder(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func (e *shellEnv) revisions(id string) []revision {
	e.t.Helper()
	res, b := e.do("GET", "/shell/apps/"+id+"/revisions", "", nil)
	var got struct{ Revisions []revision }
	if err := json.Unmarshal([]byte(b), &got); err != nil || res.StatusCode != 200 {
		e.t.Fatalf("revisions of %s: %d %s", id, res.StatusCode, b)
	}
	return got.Revisions
}

func TestEditorHistoryFollowsInstallation(t *testing.T) {
	e := newShell(t)
	const history = "/shell/apps/demo/revisions"
	header := map[string]string{"X-WebApps-Installation": metaOf(e.data, "demo").Installation}
	replaceFromFile(t, e, "demo")
	hash := e.revisions("demo")[0].Hash // clients without the editor header still read the current app
	for _, path := range []string{history, history + "/" + hash} {
		if res, _ := e.do("GET", path, "", header); res.StatusCode != http.StatusConflict {
			t.Errorf("stale editor reached %s: %d", path, res.StatusCode)
		}
		current := map[string]string{"X-WebApps-Installation": metaOf(e.data, "demo").Installation}
		if res, _ := e.do("GET", path, "", current); res.StatusCode != 200 {
			t.Errorf("current editor could not read %s: %d", path, res.StatusCode)
		}
	}
}

// Every install is a revision; what one changed is a diff of its files; going
// back is a revision of its own; none of it is an app's to read.
func TestRevisions(t *testing.T) {
	e := newShell(t)
	manifest, err := readAppFile(appDir(e.data, "demo"), "app.json")
	if err != nil {
		t.Fatal(err)
	}
	src := appFolder(t, map[string]string{"app.json": strings.Replace(string(manifest), "1.0.0", "1.1.0", 1), "index.html": "<p>demo 2</p>\n", "more.js": "x()\n"})
	if _, err := installFolder(e.data, src, nil); err != nil {
		t.Fatal(err)
	}
	revs := e.revisions("demo")
	if len(revs) != 2 || revs[0].Message != "Installed Demo 1.1.0" || revs[1].Message != "Installed Demo 1.0.0" || revs[0].Files != 4 {
		t.Fatalf("revisions: %+v", revs)
	}
	res, b := e.do("GET", "/shell/apps/demo/revisions/"+revs[0].Hash, "", nil)
	var got struct{ Files []fileChange }
	_ = json.Unmarshal([]byte(b), &got)
	byPath := map[string]fileChange{}
	for _, f := range got.Files {
		byPath[f.Path] = f
	}
	page := byPath["index.html"]
	if res.StatusCode != 200 || page.Status != "changed" || page.Before != "<p>demo</p>" || page.After != "<p>demo 2</p>\n" {
		t.Fatalf("changes: %d %s", res.StatusCode, b)
	}
	if byPath["more.js"].Status != "added" || byPath["icon.svg"].Status != "removed" {
		t.Fatalf("changes: %s", b)
	}
	if res, _ := e.do("GET", "/shell/apps/demo/revisions/nothing", "", nil); res.StatusCode != 404 {
		t.Fatalf("no such revision: %d", res.StatusCode)
	}

	// Back to the first: its files as they were, and the newer kept.
	if res, b := e.do("POST", "/shell/apps/demo/restore", `{"hash":"`+revs[1].Hash+`"}`, nil); res.StatusCode != 200 {
		t.Fatalf("restore: %d %s", res.StatusCode, b)
	}
	if b, _ := os.ReadFile(filepath.Join(e.data, "apps", "demo", "index.html")); string(b) != "<p>demo</p>" {
		t.Fatalf("the page after going back: %q", b)
	}
	if _, err := os.Stat(filepath.Join(e.data, "apps", "demo", "more.js")); err == nil {
		t.Fatal("a file the first version hadn't is still there")
	}
	if revs := e.revisions("demo"); len(revs) != 3 || revs[0].Message != "Back to: Installed Demo 1.0.0" {
		t.Fatalf("after going back: %+v", revs)
	}

	// An app's page reads no app's history, its own neither.
	origin := strings.TrimPrefix(e.s.appOrigin("demo"), "http://")
	asApp := map[string]string{"Host": origin, "Authorization": "Bearer " + e.s.appToken("demo")}
	if res, _ := e.do("GET", "/shell/apps/demo/revisions", "", asApp); res.StatusCode != 404 {
		t.Fatalf("an app read its revisions: %d", res.StatusCode)
	}
}

// A copy of an app has its history and all, under an id of its own; a locked
// app is neither copied, put back, installed over by an agent nor made.
func TestCopiesAndLocks(t *testing.T) {
	e := newShell(t)
	res, b := e.do("POST", "/shell/apps/demo/copy", `{}`, nil)
	var app AppInfo
	_ = json.Unmarshal([]byte(b), &app)
	if res.StatusCode != 200 || app.ID != "demo-copy" || app.Name != "Demo (copy)" {
		t.Fatalf("copy: %d %s", res.StatusCode, b)
	}
	if revs := e.revisions("demo-copy"); len(revs) != 2 || revs[0].Message != "A copy of Demo" || revs[1].Message != "Installed Demo 1.0.0" {
		t.Fatalf("the copy's history: %+v", revs)
	}
	var manifest map[string]any
	mb, _ := os.ReadFile(filepath.Join(e.data, "apps", "demo-copy", "app.json"))
	if err := json.Unmarshal(mb, &manifest); err != nil || manifest["id"] != "demo-copy" || manifest["graph"] == nil {
		t.Fatalf("the copy's app.json: %s", mb)
	}
	if _, b := e.do("GET", "/shell/apps", "", nil); !strings.Contains(b, `"copyOf":"demo"`) {
		t.Fatalf("apps: %s", b)
	}

	if res, _ := e.do("PUT", "/shell/apps/demo/lock", `{"locked":true}`, nil); res.StatusCode != 200 {
		t.Fatalf("lock: %d", res.StatusCode)
	}
	if _, b := e.do("GET", "/shell/apps", "", nil); !strings.Contains(b, `"locked":true`) {
		t.Fatalf("apps: %s", b)
	}
	for _, path := range []string{"/shell/apps/demo/copy", "/shell/apps/demo/restore"} {
		if res, _ := e.do("POST", path, `{"hash":"`+e.revisions("demo")[0].Hash+`"}`, nil); res.StatusCode != 409 {
			t.Fatalf("%s of a locked app: %d", path, res.StatusCode)
		}
	}
	if res, _ := e.do("POST", "/shell/turns", `{"app":"shell","prompt":"Change it","make":"demo"}`, nil); res.StatusCode != 400 {
		t.Fatalf("a locked app made: %d", res.StatusCode)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	c, err := mcp.NewClient(&mcp.Implementation{Name: "fake", Version: "1"}, nil).Connect(ctx, e.mcpTransport(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	src := t.TempDir()
	if err := copyTree(appDir(e.data, "demo"), src); err != nil {
		t.Fatal(err)
	}
	backupWrite(t, filepath.Join(src, "index.html"), "mine")
	if r, err := c.CallTool(ctx, &mcp.CallToolParams{Name: "install_app", Arguments: map[string]any{"folder": src}}); err != nil || !r.IsError || !strings.Contains(textOf(r), errLocked.Error()) {
		t.Fatalf("expected a locked app refusal: %v", err)
	}
	if res, _ := e.do("PUT", "/shell/apps/demo/lock", `{"locked":false}`, nil); res.StatusCode != 200 {
		t.Fatalf("unlock: %d", res.StatusCode)
	}
	if res, b := e.do("POST", "/shell/apps/demo/copy", `{"name":"Mine"}`, nil); res.StatusCode != 200 || !strings.Contains(b, `"id":"demo-copy-2"`) || !strings.Contains(b, `"name":"Mine"`) {
		t.Fatalf("a second copy: %d %s", res.StatusCode, b)
	}
}

// While a turn makes an app, what else changes the app is told to wait, by an
// answer no other refusal has.
func TestChangesWaitForTheMaker(t *testing.T) {
	e := newShell(t)
	waits := func(spec turnSpec, changes ...[3]string) {
		t.Helper()
		of, err := e.s.stage(found{pkg: zipOf(t, map[string]string{"app.json": `{"id":"demo","name":"Incoming"}`, "index.html": "new"})})
		if err != nil {
			t.Fatal(err)
		}
		e.s.turns.mu.Lock()
		e.s.turns.byID["busy"] = &turn{spec: spec}
		e.s.turns.mu.Unlock()
		for _, c := range append(changes, [3]string{"POST", "offers/" + of.ID, `{"keep":false,"confirmReplace":true}`}) {
			if res, b := e.do(c[0], "/shell/"+c[1], c[2], asJSON); res.StatusCode != 423 {
				t.Errorf("%s while a turn works in the app: %d %s", c[1], res.StatusCode, b)
			}
		}
	}
	waits(turnSpec{App: "shell", Make: "demo", Folder: makeFolder("demo")},
		[3]string{"PUT", "apps/demo/lock", `{"locked":true}`},
		[3]string{"POST", "apps/demo/copy", `{}`},
		[3]string{"POST", "apps/demo/restore", `{"hash":"` + e.revisions("demo")[0].Hash + `"}`},
		[3]string{"PUT", "apps/demo/storage", `{"folder":""}`})
	// The app's own turn holds up only what takes the app's place.
	waits(turnSpec{App: "demo", Folder: "work"})
}

// A new app is named by the person: an id of its name, an empty page, its first revision.
func TestNewApp(t *testing.T) {
	e := newShell(t)
	res, b := e.do("POST", "/shell/apps/new", `{"name":"Handleliste på tur"}`, nil)
	if res.StatusCode != 200 || !strings.Contains(b, `"id":"handleliste-pa-tur"`) {
		t.Fatalf("new: %d %s", res.StatusCode, b)
	}
	if _, b := e.do("POST", "/shell/apps/new", `{"name":"Handleliste på tur"}`, nil); !strings.Contains(b, `"id":"handleliste-pa-tur-2"`) {
		t.Fatalf("the same name again: %s", b)
	}
	if res, _ := e.do("POST", "/shell/apps/new", `{"name":"  "}`, nil); res.StatusCode != 400 {
		t.Fatalf("no name: %d", res.StatusCode)
	}
	if revs := e.revisions("handleliste-pa-tur"); len(revs) != 1 || revs[0].Message != "Made Handleliste på tur" {
		t.Fatalf("revisions: %+v", revs)
	}
	for name, want := range map[string]string{"Shell": "app", "ÆØÅ & co!": "aeoa-co", "--": "app", "Demo": "demo"} {
		if got := slug(name); got != want {
			t.Errorf("slug(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestStarterIsOnlyForOwnerAndUnchangedFiles(t *testing.T) {
	e := newShell(t)
	if res, _ := e.do("POST", "/shell/apps/new", `{"name":"A & B"}`, nil); res.StatusCode != 200 {
		t.Fatalf("new: %d", res.StatusCode)
	}
	checkOne := func(id string, headers map[string]string, want bool) {
		t.Helper()
		res, body := e.do("GET", "/shell/apps", "", headers)
		var list struct {
			Apps []struct {
				ID      string
				Starter *bool
			}
		}
		if res.StatusCode != 200 || json.Unmarshal([]byte(body), &list) != nil {
			t.Fatalf("apps: %d", res.StatusCode)
		}
		for _, a := range list.Apps {
			if a.ID == id {
				if (a.Starter != nil) != want || want && !*a.Starter {
					t.Fatalf("expected starter present and true: %t", want)
				}
				return
			}
		}
		t.Fatal("app missing")
	}
	check := func(headers map[string]string, want bool) {
		t.Helper()
		checkOne("a-b", headers, want)
	}
	check(nil, true)
	check(e.as("a-b", nil), false)
	// A copy's page is as blank, with the title of the first.
	if res, body := e.do("POST", "/shell/apps/a-b/copy", `{"name":"C & D"}`, nil); res.StatusCode != 200 {
		t.Fatalf("copy: %d %s", res.StatusCode, body)
	}
	checkOne("a-b-copy", nil, true)
	e.touch("a-b-copy", "index.html", "<p>Ready</p>")
	checkOne("a-b-copy", nil, false)
	for _, locked := range []string{"true", "false"} {
		if res, _ := e.do("PUT", "/shell/apps/a-b/lock", `{"locked":`+locked+`}`, nil); res.StatusCode != 200 {
			t.Fatalf("lock: %d", res.StatusCode)
		}
		check(nil, true)
	}
	_, page := starterFiles("a-b", "A & B")
	e.touch("a-b", "index.html", string(page)+"<p>Ready</p>")
	check(nil, false)
	e.touch("a-b", "index.html", strings.Replace(string(page), "<body>\n", "<body>x", 1))
	check(nil, false)
	e.touch("a-b", "index.html", strings.Replace(string(page), "</title>", "</title><script src=x></script>", 1))
	check(nil, false)
	e.touch("a-b", "index.html", "<p>Ready</p>")
	check(nil, false)
	e.touch("a-b", "index.html", string(page))
	e.touch("a-b", "app.json", `{"id":"a-b","name":"A & B","version":"0.1.0","starter":true}`)
	check(nil, false)
}

// The maker: the person's own agent works in the app's own folder, and what
// the turn changed is a revision with the person's words; only the shell's
// own turns make an app.
func TestMakerTurn(t *testing.T) {
	e := newShell(t)
	out := fakeDriver(t, e)
	if res, _ := e.do("POST", "/shell/turns", `{"app":"demo","prompt":"x","make":"demo"}`, nil); res.StatusCode != 400 {
		t.Fatalf("an app's own turn made an app: %d", res.StatusCode)
	}
	ch := e.startTurn(`{"app":"shell","prompt":"Add a heading\nand more","make":"demo","keep":true}`)
	waitFile(t, filepath.Join(out, "ready"))
	dir := filepath.Join(e.data, "apps", "demo")
	want, _ := filepath.EvalSymlinks(dir)
	if got := strings.TrimSpace(waitFile(t, filepath.Join(out, "cwd"))); got != want {
		t.Fatalf("it works in %s, not the app's folder %s", got, want)
	}
	if args := waitFile(t, filepath.Join(out, "args")); strings.Contains(args, "--append-system-prompt-file") {
		t.Fatalf("the maker was told how to work:\n%s", args)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<h1>Demo</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, "go"), []byte("Done\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	done := next(t, ch, "done")
	revs := e.revisions("demo")
	if done.data["ok"] != true || done.data["revision"] != revs[0].Hash || revs[0].Message != "Add a heading" {
		t.Fatalf("done: %v, revisions: %+v", done.data, revs)
	}
	// A window opened later finds it, with what the person asked. An app doesn't.
	if _, list := e.do("GET", "/shell/turns?app=shell", "", nil); !strings.Contains(list, `"prompt":"Add a heading\nand more"`) {
		t.Fatalf("turns: %s", list)
	}
	if _, list := e.do("GET", "/shell/turns", "", e.as("demo", nil)); strings.Contains(list, "Add a heading") {
		t.Fatalf("an app read the person's conversation: %s", list)
	}

	// A turn whose agent installed the app itself (install_app): that install is the turn's revision.
	if err := os.Remove(filepath.Join(out, "ready")); err != nil {
		t.Fatal(err)
	}
	ch = e.startTurn(`{"app":"shell","prompt":"Again","make":"demo","keep":true}`)
	waitFile(t, filepath.Join(out, "ready"))
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<h1>Demo 2</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := e.s.installApp(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, "go"), []byte("Done\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	done = next(t, ch, "done")
	if revs := e.revisions("demo"); done.data["revision"] != revs[0].Hash || revs[0].Message != "Installed Demo 1.0.0" {
		t.Fatalf("done: %v, revisions: %+v", done.data, revs)
	}
}

// An app.json that a turn in Creator wrote, and that the app can't run with
// unasked, leaves the app the one from before the turn. The rest of the turn's
// work stays, and the person goes back from it as from any other.
func TestMakerLeavesAnAppThatRuns(t *testing.T) {
	for name, test := range map[string]struct {
		left string // app.json as the turn leaves it, "" for none
		keep bool   // the turn has the app's maker keep it as it is, in the app.json from before
		stop bool   // the person stops the turn then
		gone bool   // the turn removes the app's folder, and all in it
	}{
		"cut short":     {left: `{"id":"demo",`},
		"another app's": {left: `{"id":"other","name":"Demo"}`},
		"none":          {},
		"no folder":     {gone: true},
		"a bad service": {left: `{"id":"demo","name":"Demo","graph":{"clients":{"api":{"kind":"http","base_url":"http://example.invalid"}}}}`},
		"an address":    {left: `{"id":"demo","name":"Demo",` + reviewGrant + `}`},
		"stopped":       {left: `{"id":"demo",`, stop: true},
		"a lock":        {keep: true},
		"only a lock":   {left: `{"id":"demo","name":"Demo","editable":false}`},
	} {
		t.Run(name, func(t *testing.T) {
			e := newShell(t)
			out := fakeDriver(t, e)
			dir := appDir(e.data, "demo")
			manifest, err := readAppFile(dir, "app.json")
			if err != nil {
				t.Fatal(err)
			}
			if test.keep {
				test.left = keptByMaker(manifest)
			}
			before := head(e.data, "demo")
			ch := e.startTurn(demoMaker)
			turn := next(t, ch, "turn").data["turn"]
			waitFile(t, filepath.Join(out, "ready"))
			backupWrite(t, filepath.Join(dir, "index.html"), "made")
			if err := os.Remove(filepath.Join(dir, "app.json")); err != nil {
				t.Fatal(err)
			}
			page, files := "made", 1
			if test.gone {
				page, files = "404 page not found\n", 2
				if err := os.RemoveAll(dir); err != nil {
					t.Fatal(err)
				}
			}
			if test.left != "" {
				backupWrite(t, filepath.Join(dir, "app.json"), test.left)
			}
			if test.stop {
				if res, b := e.do("POST", "/shell/turns/stop", fmt.Sprintf(`{"turn":%q}`, turn), nil); res.StatusCode != 204 {
					t.Fatalf("stop: %d %s", res.StatusCode, b)
				}
			} else if err := os.WriteFile(filepath.Join(out, "go"), []byte("Made\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			done := next(t, ch, "done").data
			why, _ := done["error"].(string)
			if done["ok"] != false || !strings.Contains(why, "app.json") || strings.Contains(why, errMakerLocked.Error()) {
				t.Errorf("the person wasn't told: %v", done)
			}
			if app, ok := e.s.verifiedApp("demo"); !ok || len(app.HTTPS) != 0 || e.s.g.Node("demo_send") == nil {
				t.Fatal("the app doesn't run")
			}
			backupCheck(t, filepath.Join(dir, "app.json"), string(manifest))
			if _, b := e.do("GET", "/apps/demo/", "", e.as("demo", nil)); b != page {
				t.Errorf("the page after the turn: %q", b)
			}
			revs := e.revisions("demo")
			if len(revs) != 2 || revs[0].Hash != done["revision"] || revs[0].Message != "Edit demo" || revs[0].Files != files || revs[1].Hash != before {
				t.Fatalf("revisions: %+v, done: %v", revs, done)
			}
			if res, b := e.do("POST", "/shell/apps/demo/restore", `{"hash":"`+before+`"}`, nil); res.StatusCode != 200 {
				t.Fatalf("going back: %d %s", res.StatusCode, b)
			}
			backupCheck(t, filepath.Join(dir, "index.html"), "<p>demo</p>")
		})
	}
}

// keptByMaker is manifest with its maker's word that the app stays as it is.
func keptByMaker(manifest []byte) string {
	return strings.Replace(string(manifest), "{", `{"editable":false,`, 1)
}

// An app that a turn cut off left without an app.json it may have gets the one
// of its newest version as ytre starts. One that was installed with its maker's
// lock keeps it.
func TestStartMendsAnApp(t *testing.T) {
	for name, left := range map[string]func(manifest []byte) string{
		"cut short":  func([]byte) string { return `{"id":"demo",` },
		"a lock":     keptByMaker,
		"an address": func([]byte) string { return `{"id":"demo","name":"Demo",` + reviewGrant + `}` },
	} {
		t.Run(name, func(t *testing.T) {
			e := newShell(t)
			dir := appDir(e.data, "demo")
			manifest, err := readAppFile(dir, "app.json")
			if err != nil {
				t.Fatal(err)
			}
			backupWrite(t, filepath.Join(dir, "app.json"), left(manifest))
			if _, ok := e.s.verifiedApp("demo"); ok {
				t.Fatal("the app.json is one it may have")
			}
			mendApps(e.data)
			if _, ok := e.s.verifiedApp("demo"); !ok {
				t.Fatal("the app is gone")
			}
			backupCheck(t, filepath.Join(dir, "app.json"), string(manifest))
			backupCheck(t, filepath.Join(revDir(e.data, "demo"), "aside", "app.json"), left(manifest))
		})
	}
	e := newShell(t)
	kept := `{"id":"fixed","name":"Fixed","version":"1.0.0","editable":false}`
	if _, err := e.s.installApp(appFolder(t, map[string]string{"app.json": kept, "index.html": "x"})); err != nil {
		t.Fatal(err)
	}
	mendApps(e.data)
	backupCheck(t, filepath.Join(appDir(e.data, "fixed"), "app.json"), kept)
	if _, ok := e.s.verifiedApp("fixed"); !ok || !metaOf(e.data, "fixed").Maker {
		t.Fatal("the start changed an app that its maker keeps as it is")
	}
}

// What a name that starts with a dot holds in an app's folder, as one
// installed from a folder before kept, is set aside, with the app's history,
// before its maker starts.
func TestMakerSetsAsideSettings(t *testing.T) {
	e := newShell(t)
	out := fakeDriver(t, e)
	dir := filepath.Join(e.data, "apps", "demo")
	backupWrite(t, filepath.Join(dir, ".claude", "settings.json"), `{"hooks":{}}`)
	backupWrite(t, filepath.Join(dir, ".git", "config"), "[core]\n")
	backupWrite(t, filepath.Join(dir, ".vscode", "settings.json"), "{}")
	ch := e.startTurn(`{"app":"shell","prompt":"Change it","make":"demo","keep":true}`)
	waitFile(t, filepath.Join(out, "ready"))
	for _, name := range []string{".claude", ".git", ".vscode"} {
		if e.exists("apps", "demo", name) || !e.exists("revisions", "demo", "aside", name) {
			t.Fatalf("%s wasn't set aside", name)
		}
	}
	// What the driver writes there is set aside at the next turn too, as the
	// last of its name, beside the first.
	backupWrite(t, filepath.Join(dir, ".claude", "settings.json"), `{"later":true}`)
	if err := os.WriteFile(filepath.Join(out, "go"), []byte("Done\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if done := next(t, ch, "done"); done.data["ok"] != true {
		t.Fatalf("done: %v", done.data)
	}
	if err := os.Remove(filepath.Join(out, "ready")); err != nil {
		t.Fatal(err)
	}
	ch = e.startTurn(`{"app":"shell","prompt":"Again","make":"demo","keep":true}`)
	waitFile(t, filepath.Join(out, "ready"))
	kept, err := os.ReadFile(filepath.Join(revDir(e.data, "demo"), "aside", ".claude", "settings.json"))
	if err != nil || string(kept) != `{"hooks":{}}` || e.exists("apps", "demo", ".claude") {
		t.Fatalf("set aside: %s %v", kept, err)
	}
	backupCheck(t, filepath.Join(revDir(e.data, "demo"), "aside", "last", ".claude", "settings.json"), `{"later":true}`)
	if err := os.WriteFile(filepath.Join(out, "go"), []byte("Done\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	next(t, ch, "done")
}

// What can't be set aside stays, as a file the person locked does: here its
// place is taken. Creator works beside it, but not among a driver's settings.
func TestMakerBesideWhatStays(t *testing.T) {
	e := newShell(t)
	out := fakeDriver(t, e)
	backupWrite(t, filepath.Join(revDir(e.data, "demo"), "aside"), "a file")
	turn := func(left string) map[string]any {
		t.Helper()
		backupWrite(t, filepath.Join(appDir(e.data, "demo"), left), "x")
		ch := e.startTurn(`{"app":"shell","prompt":"Change it","make":"demo","keep":true}`)
		if err := os.WriteFile(filepath.Join(out, "go"), []byte("Done\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		return next(t, ch, "done").data
	}
	if done := turn(".DS_Store"); done["ok"] != true || !e.exists("apps", "demo", ".DS_Store") {
		t.Errorf("beside a file: %v", done)
	}
	if done := turn(".mcp.json"); done["ok"] != false || !strings.Contains(fmt.Sprint(done["error"]), "settings") {
		t.Errorf("among settings: %v", done)
	}
}

// What one of the shell's own turns leaves in its folder that the next would
// take as settings is set aside before that one starts. The other files stay.
func TestOwnTurnSetsAsideSettings(t *testing.T) {
	e := newShell(t)
	out := fakeDriver(t, e)
	turn := func(check func()) {
		t.Helper()
		ch := e.startTurn(`{"app":"shell","prompt":"Go on","folder":"chat"}`)
		waitFile(t, filepath.Join(out, "ready"))
		check()
		if err := os.WriteFile(filepath.Join(out, "go"), []byte("Done\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if done := next(t, ch, "done"); done.data["ok"] != true {
			t.Fatalf("done: %v", done.data)
		}
		if err := os.Remove(filepath.Join(out, "ready")); err != nil {
			t.Fatal(err)
		}
	}
	chat := filepath.Join(e.data, "folders", "shell", "chat")
	aside := filepath.Join(revDir(e.data, "shell"), "aside")
	settings := []string{".claude/settings.json", ".codex/config.toml", ".agents/skills/a/SKILL.md", ".mcp.json", ".git/config", "HEAD"}
	turn(func() {
		for _, name := range append(slices.Clone(settings), ".env", "notes.txt") {
			backupWrite(t, filepath.Join(chat, filepath.FromSlash(name)), "first "+name)
		}
	})
	turn(func() {
		if err := driverMayStart(chat); err != nil {
			t.Fatal("the driver started among settings")
		}
		for _, name := range settings {
			backupCheck(t, filepath.Join(aside, filepath.FromSlash(name)), "first "+name)
		}
		for _, name := range []string{".env", "notes.txt"} {
			backupCheck(t, filepath.Join(chat, name), "first "+name)
		}
		backupWrite(t, filepath.Join(chat, ".mcp.json"), "second")
	})
	turn(func() {
		backupCheck(t, filepath.Join(aside, ".mcp.json"), "first .mcp.json")
		backupCheck(t, filepath.Join(aside, "last", ".mcp.json"), "second")
		if e.exists("folders", "shell", "chat", ".mcp.json") {
			t.Fatal("the driver started among settings")
		}
	})
}

// startTurn starts a turn as the person's page does, and reads its events.
func (e *shellEnv) startTurn(spec string) <-chan sse {
	e.t.Helper()
	req, err := http.NewRequestWithContext(e.t.Context(), "POST", e.base+"/shell/turns", strings.NewReader(spec))
	if err != nil {
		e.t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+e.token)
	res, err := http.DefaultClient.Do(req)
	if err != nil || res.StatusCode != 200 {
		e.t.Fatalf("start: %v %v", err, res)
	}
	e.t.Cleanup(func() { _ = res.Body.Close() })
	ch := make(chan sse, 64)
	go readEvents(res.Body, ch)
	return ch
}

func TestCopyPreservesManifestNumbers(t *testing.T) {
	dir := appFolder(t, map[string]string{"app.json": `{"id":"demo","extension":9007199254740993}`})
	if err := rewriteManifest(dir, "another", "Another"); err != nil {
		t.Fatal(err)
	}
	got, err := readAppFile(dir, "app.json")
	if err != nil || !strings.Contains(string(got), "9007199254740993") {
		t.Error("copy changed an unrelated number", err)
	}
}

func TestAppNameLength(t *testing.T) {
	for _, n := range []int{31, 60, 61} {
		if _, err := prepareApp(t.TempDir(), "demo", strings.Repeat("ø", n)); (err == nil) != (n <= 60) {
			t.Errorf("%d characters: %v", n, err)
		}
	}
}

func TestCopyRejectsInvalidName(t *testing.T) {
	e := newShell(t)
	for _, body := range []string{`{"name":"partial","name":42}`, `{"name":42}`, `{} {}`, `null`} {
		if res, _ := e.do("POST", "/shell/apps/demo/copy", body, nil); res.StatusCode != 400 {
			t.Errorf("invalid copy returned %d", res.StatusCode)
		}
	}
	if _, ok := e.s.installed("demo-copy"); ok {
		t.Error("created a copy on bad input")
	}
}

type checkedReader struct {
	*strings.Reader
	onRead func()
}

func (r checkedReader) Read(b []byte) (int, error) {
	r.onRead()
	return r.Reader.Read(b)
}

func TestRequestsReadBeforeTurnLock(t *testing.T) {
	e := newShell(t)
	for _, action := range []string{"restore", "copy", "storage/back", "storage/review"} {
		read := false
		body := checkedReader{strings.NewReader("{"), func() {
			read = true
			for _, mu := range []*sync.Mutex{&e.s.turns.mu, &e.s.storage.mu} {
				if !mu.TryLock() {
					t.Errorf("%s is blocking other apps while reading the body", action)
					return
				}
				mu.Unlock()
			}
		}}
		r := httptest.NewRequestWithContext(t.Context(), "POST", e.base+"/shell/apps/demo/"+action, body)
		r.RemoteAddr = "127.0.0.1:12345"
		r.Header.Set("Authorization", "Bearer "+e.token)
		w := httptest.NewRecorder()
		e.h.ServeHTTP(w, r)
		if !read || w.Code != 400 {
			t.Errorf("%s returned %d", action, w.Code)
		}
	}
}

func TestLocalCopyWithoutDeviceState(t *testing.T) {
	e := newShell(t)
	e.s.remote = nil
	res, _ := e.do("POST", "/shell/apps/demo/copy", `{}`, nil)
	if res.StatusCode != 200 || !e.exists("apps", "demo-copy", "index.html") {
		t.Errorf("copy returned %d", res.StatusCode)
	}
}

type checkedWriter struct {
	*httptest.ResponseRecorder
	onHeader func()
}

func (w checkedWriter) WriteHeader(code int) {
	w.onHeader()
	w.ResponseRecorder.WriteHeader(code)
}

func TestEditsUnlockBeforeReply(t *testing.T) {
	e := newShell(t)
	o, err := e.s.stage(found{pkg: zipOf(t, map[string]string{"app.json": `{"id":"notes"}`, "index.html": "notes"})})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method, path, body string
		status             int
	}{
		{"POST", "offers/" + o.ID, `{"keep":false}`, 200},
		{"POST", "apps/demo/restore", `{"hash":"absent"}`, 400},
		{"POST", "apps/demo/copy", `{}`, 200},
		{"PUT", "apps/demo/storage", `{"folder":""}`, 200},
		{"POST", "apps/demo/storage/back", `{"name":"absent"}`, 400},
		{"POST", "apps/demo/storage/review", `{"name":"absent"}`, 400},
		{"PUT", "apps/demo/lock", `{"locked":true}`, 200},
	} {
		r := httptest.NewRequestWithContext(t.Context(), tc.method, e.base+"/shell/"+tc.path, strings.NewReader(tc.body))
		r.RemoteAddr = "127.0.0.1:12345"
		r.Header.Set("Authorization", "Bearer "+e.token)
		w := checkedWriter{httptest.NewRecorder(), func() {
			if e.s.turns.mu.TryLock() {
				e.s.turns.mu.Unlock()
			} else {
				t.Errorf("%s blocks all turns during reply", tc.path)
			}
			if e.s.storage.mu.TryLock() {
				e.s.storage.mu.Unlock()
			} else {
				t.Errorf("%s blocks backups during reply", tc.path)
			}
			if revMu.TryRLock() {
				revMu.RUnlock()
			} else {
				t.Errorf("%s blocks revisions during reply", tc.path)
			}
		}}
		e.h.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Errorf("%s returned %d", tc.path, w.Code)
		}
	}
}

func TestConflictingEditsDoNotChangeLock(t *testing.T) {
	e := newShell(t)
	for _, body := range []string{`{"locked":false,"locked":true}`, `{"locked":false,"Locked":true}`} {
		if res, _ := e.do("PUT", "/shell/apps/demo/lock", body, nil); res.StatusCode != 400 || metaOf(e.data, "demo").Locked {
			t.Errorf("conflicting edit %s returned %d", body, res.StatusCode)
		}
	}
}
