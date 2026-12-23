package shell

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	ownerChat = `{"app":"shell","folder":"chat","prompt":"Make an app"}`
	demoMaker = `{"app":"shell","make":"demo","prompt":"Edit demo"}`
)

func editClient(t *testing.T, transport *mcp.StreamableClientTransport) *mcp.ClientSession {
	t.Helper()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "fake", Version: "1"}, nil).Connect(t.Context(), transport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

// The fake writes no app files. All edits go through the real turn's MCP server.
func (e *shellEnv) editTurn(spec string) (*mcp.ClientSession, func(string) map[string]any) {
	t := e.t
	t.Helper()
	out := fakeDriver(t, e)
	e.told = out
	ch := e.startTurn(spec)
	waitFile(t, filepath.Join(out, "ready"))
	return editClient(t, fakeDriverTransport(t, out)), func(answer string) map[string]any {
		t.Helper()
		if err := os.WriteFile(filepath.Join(out, "go"), []byte(answer+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		return next(t, ch, "done").data
	}
}

func TestLocalEditsNetworkGuidance(t *testing.T) {
	s := &shell{}
	check := func(tools []appTool, review bool) {
		t.Helper()
		for _, tool := range tools {
			if tool.tool.Name != "deploy_app" {
				continue
			}
			d := tool.tool.Description
			if !strings.Contains(d, "Keep graph and localTools") || strings.Contains(d, "Keep https grants unchanged") == review ||
				strings.Contains(d, "owner for approval") != review || strings.Contains(d, "GET or POST") != review {
				t.Fatalf("network review %t: %s", review, d)
			}
			return
		}
		t.Fatal("missing deploy_app")
	}
	edit := &turnEdits{turn: &turn{spec: turnSpec{App: "shell"}}}
	check(s.assistantTools("remote"), false)
	check(edit.tools(s), false)
	edit.review = func(*networkChange) bool { return false }
	check(edit.tools(s), true)
	edit.turn.spec.Make = "demo"
	check(edit.tools(s), true)
}

func TestLocalEditsCreate(t *testing.T) {
	e := newShell(t)
	cs, finish := e.editTurn(ownerChat)
	create := func(files ...deployFile) bool {
		_, bad := call(t, cs, "deploy_app", map[string]any{"name": "My Notes", "files": files})
		return !bad
	}
	if create(deployFile{Path: "style.css", Text: "p{}"}) || create(deployFile{Path: "index.html"}) || e.exists("apps", "my-notes") {
		t.Fatal("created an app without a page")
	}
	if !create(deployFile{Path: "index.html", Text: "<p>Notes</p>"}, deployFile{Path: "js/main.js", Text: "let n = 1"}) {
		t.Fatal("the assistant could not submit the app")
	}
	for path, want := range map[string]string{"": "<p>Notes</p>", "js/main.js": "let n = 1"} {
		if r, b := e.do("GET", "/apps/my-notes/"+path, "", e.as("my-notes", nil)); r.StatusCode != 200 || b != want {
			t.Fatalf("before the agent exits, %q: %d %q", path, r.StatusCode, b)
		}
	}
	if done := finish("Done"); done["ok"] != true || done["savedApp"] != "my-notes" || done["savedBuild"] != e.s.appAccess("my-notes").build {
		t.Fatalf("missing saved app: %v", done)
	}
	if revs := e.revisions("my-notes"); len(revs) == 0 || !strings.HasPrefix(revs[0].Message, "Assistant: ") {
		t.Fatalf("wrong app author: %+v", revs)
	}
}

func TestLocalEditsInstallBoundaries(t *testing.T) {
	e := newShell(t)
	before := head(e.data, "demo")
	cs, finish := e.editTurn(ownerChat)
	src := appFolder(t, map[string]string{"app.json": `{"id":"demo","name":"Other"}`, "index.html": "other"})
	if _, bad := call(t, cs, "install_app", map[string]any{"folder": src}); !bad {
		t.Fatal("home chat replaced an existing app from another folder")
	}
	if done := finish("Done"); done["savedApp"] != nil || head(e.data, "demo") != before {
		t.Fatal("a refused install created a receipt or revision")
	}
	backupCheck(t, filepath.Join(appDir(e.data, "demo"), "index.html"), "<p>demo</p>")

	cs, finish = e.editTurn(demoMaker)
	list, err := cs.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range list.Tools {
		if tool.Name == "install_app" {
			t.Error("maker was offered a folder installer")
		}
	}
	src = appFolder(t, map[string]string{"app.json": `{"id":"other","name":"Other"}`, "index.html": "other"})
	r, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "install_app", Arguments: map[string]any{"folder": src}})
	if done := finish("Done"); (err == nil && !r.IsError) || e.exists("apps", "other") || done["savedApp"] != nil {
		t.Fatal("maker installed a different app")
	}
	if _, log := e.do("GET", "/shell/activity", "", nil); !strings.Contains(log, "Assistant replied.") || !strings.Contains(log, "Creator replied.") {
		t.Fatalf("owner replies misattributed: %s", log)
	}
}

func TestLocalEditsReceiptNeedsCurrentSave(t *testing.T) {
	e := newShell(t)
	_, finish := e.editTurn(ownerChat)
	if done := finish("Saved the app as a ChatGPT Page."); done["savedApp"] != nil {
		t.Fatal("a runtime's claim became a save receipt")
	}
	res, log := e.do("GET", "/shell/activity", "", nil)
	if res.StatusCode != 200 || !strings.Contains(log, `"kind":"turn"`) || strings.Contains(log, "ChatGPT Page") || strings.Contains(log, `"text":"Saved `) {
		t.Fatalf("unexpected Activity after an unverified claim: %s", log)
	}

	cs, finish := e.editTurn(ownerChat)
	if text, bad := call(t, cs, "deploy_app", map[string]any{"name": "Notes", "files": []deployFile{{Path: "index.html", Text: "notes"}}}); bad {
		t.Fatal(text)
	}
	replaceFromFile(t, e, "notes")
	if done := finish("Saved Notes"); done["savedApp"] != nil {
		t.Fatal("the receipt pointed to a different installation")
	}
}

func TestLocalEditsRequireCurrentRead(t *testing.T) {
	e := newShell(t)
	e.save("demo", `{"value":42}`)
	cs, finish := e.editTurn(ownerChat)
	read := map[string]any{"app": "demo", "path": "index.html"}
	edit := map[string]any{"app": "demo", "files": []deployFile{{Path: "index.html", Text: "edited"}}}
	if _, bad := call(t, cs, "deploy_app", edit); !bad {
		t.Fatal("edited an app without reading it")
	}
	if text, bad := call(t, cs, "read_app", read); bad || text != "<p>demo</p>" {
		t.Fatal(text)
	}
	if text, bad := call(t, cs, "deploy_app", edit); bad {
		t.Fatal(text)
	}
	if done := finish("Edited"); done["ok"] != true || done["savedApp"] != "demo" {
		t.Fatal(done)
	}
	if _, b := e.do("GET", "/shell/apps/demo/state", "", nil); b != `{"value":42}` {
		t.Fatal("editing the app lost its document")
	}
	cs, finish = e.editTurn(ownerChat)
	if _, bad := call(t, cs, "deploy_app", edit); !bad {
		t.Fatal("a read carried over from the previous turn")
	}
	if text, bad := call(t, cs, "read_app", read); bad || text != "edited" {
		t.Fatal(text)
	}
	// A local writer can change a file without publishing a new build.
	backupWrite(t, filepath.Join(appDir(e.data, "demo"), "index.html"), "newer")
	if _, bad := call(t, cs, "deploy_app", edit); !bad {
		t.Fatal("overwrote an edit made after the assistant's read")
	}
	if text, bad := call(t, cs, "read_app", read); bad || text != "newer" {
		t.Fatal(text)
	}
	backupWrite(t, filepath.Join(appDir(e.data, "demo"), "index.html"), "another edit")
	if _, bad := call(t, cs, "read_app", map[string]any{"app": "demo", "path": "app.json"}); !bad {
		t.Fatal("reading a different file silently accepted a conflicting edit")
	}
	if text, bad := call(t, cs, "read_app", read); bad || text != "another edit" {
		t.Fatal(text)
	}
	replaceFromFile(t, e, "demo")
	if _, bad := call(t, cs, "deploy_app", edit); !bad {
		t.Fatal("an edit followed a replacement with the same id")
	}
	if done := finish("Saved"); done["savedApp"] != nil {
		t.Fatal("a refused change got a receipt")
	}
}

func TestLocalEditsUnchangedFiles(t *testing.T) {
	e := newShell(t)
	cs, finish := e.editTurn(ownerChat)
	read := map[string]any{"app": "demo", "path": "index.html"}
	text, bad := call(t, cs, "read_app", read)
	if bad {
		t.Fatal(text)
	}
	edit := map[string]any{"app": "demo", "files": []deployFile{{Path: "index.html", Text: text}}}
	if result, bad := call(t, cs, "deploy_app", edit); bad || !strings.Contains(result, "nothing changed") {
		t.Fatal(result)
	}
	done := finish("Done")
	res, log := e.do("GET", "/shell/activity", "", nil)
	if res.StatusCode != 200 || strings.Contains(log, "Assistant changed") || done["savedApp"] != nil || done["savedBuild"] != nil {
		t.Fatal("an unchanged app was reported as a save")
	}
}

func TestLocalEditsRespectReachAndLock(t *testing.T) {
	e := newShell(t)
	cs, finish := e.editTurn(ownerChat)
	before := head(e.data, "demo")
	if _, bad := call(t, cs, "read_app", map[string]any{"app": "demo", "path": "app.json"}); bad {
		t.Fatal("could not read the manifest")
	}
	manifest := deployFile{Path: "app.json", Text: `{"id":"demo","name":"Demo","https":[{"name":"new","method":"GET","url":"https://example.invalid/"}]}`}
	if _, bad := call(t, cs, "deploy_app", map[string]any{"app": "demo", "files": []deployFile{manifest}}); !bad {
		t.Fatal("changed the app's reach")
	}
	if res, _ := e.do("PUT", "/shell/apps/demo/lock", `{"locked":true}`, nil); res.StatusCode != 200 {
		t.Fatal("lock failed")
	}
	if _, bad := call(t, cs, "deploy_app", map[string]any{"app": "demo", "files": []deployFile{{Path: "index.html", Text: "locked"}}}); !bad {
		t.Fatal("edited a locked app")
	}
	if done := finish("Done"); done["savedApp"] != nil || head(e.data, "demo") != before {
		t.Fatal("refused edits produced a receipt or revision")
	}
}

func TestLocalEditsMaker(t *testing.T) {
	for _, result := range []string{"success", "failure", "written"} {
		t.Run(result, func(t *testing.T) {
			e := newShell(t)
			installAnother(t, e, `{"id":"other","name":"Other"}`)
			cs, finish := e.editTurn(demoMaker)
			if _, bad := call(t, cs, "read_app", map[string]any{"app": "other", "path": "app.json"}); !bad {
				t.Fatal("maker read another app")
			}
			files := []deployFile{{Path: "index.html", Text: "made"}}
			for _, target := range []map[string]any{{"app": "other", "files": files}, {"name": "New", "files": files}} {
				if _, bad := call(t, cs, "deploy_app", target); !bad {
					t.Fatal("maker could target another app")
				}
			}
			before := head(e.data, "demo")
			if text, bad := call(t, cs, "deploy_app", map[string]any{"app": "demo", "files": files}); bad {
				t.Fatal(text)
			}
			if text, bad := call(t, cs, "read_app", map[string]any{"app": "demo", "path": "index.html"}); bad || text != "<p>demo</p>" {
				t.Fatalf("queued changes should leave the original readable: %q", text)
			}
			page := func() string {
				_, b := e.do("GET", "/apps/demo/", "", e.as("demo", nil))
				return b
			}
			if page() != "<p>demo</p>" || head(e.data, "demo") != before {
				t.Fatal("published while the maker was still working")
			}
			if result == "failure" {
				done := finish(`"`) // malformed completion event from the fake
				if done["ok"] != false || done["revision"] != nil || done["savedApp"] != nil || page() != "<p>demo</p>" || head(e.data, "demo") != before {
					t.Fatalf("failed maker published its files: %v", done)
				}
				if _, log := e.do("GET", "/shell/activity", "", nil); !strings.Contains(log, "Creator could not finish.") {
					t.Fatalf("failed Creator turn misattributed: %s", log)
				}
				return
			}
			want := []string{"Creator: changed it", "Installed Demo 1.0.0"}
			if result == "written" { // the runtime also writes files itself: a version before the change it sent
				backupWrite(t, filepath.Join(appDir(e.data, "demo"), "index.html"), "written")
				backupWrite(t, filepath.Join(appDir(e.data, "demo"), "more.js"), "more()")
				want = slices.Insert(want, 1, "Edit demo")
			}
			done := finish("Made")
			revs := e.revisions("demo")
			var got []string
			for _, r := range revs {
				got = append(got, r.Message)
			}
			if done["ok"] != true || page() != "made" || !slices.Equal(got, want) || revs[0].Hash != done["revision"] || revs[len(revs)-1].Hash != before {
				t.Fatalf("maker should publish once: %v %+v", done, revs)
			}
			if result == "written" {
				backupCheck(t, filepath.Join(appDir(e.data, "demo"), "more.js"), "more()")
			}
		})
	}
}

func TestLocalEditsStayWithOwnerTurns(t *testing.T) {
	e := newShell(t)
	app, finish := e.editTurn(`{"app":"demo","prompt":"Read my files"}`)
	for _, cs := range []*mcp.ClientSession{app, editClient(t, e.mcpTransport())} {
		list, err := cs.ListTools(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, tool := range list.Tools {
			if tool.Name == "read_app" || tool.Name == "deploy_app" {
				t.Fatalf("%s escaped the owner's turn", tool.Name)
			}
		}
	}
	finish("Done")
}
