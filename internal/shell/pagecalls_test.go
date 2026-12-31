package shell

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/matapao/ytre/internal/graph"
)

const pdf = "%PDF-1.7\n\xff\xfe\x00\x80 a file that isn't text"

// mailbox is a service with a list, and a file as it is and in a JSON field.
// It counts what it was asked.
func mailbox(t *testing.T, e *shellEnv) *atomic.Int32 {
	t.Helper()
	asked := new(atomic.Int32)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		if r.URL.RawQuery != "" {
			t.Errorf("the service was sent %s", r.URL.RawQuery)
		}
		switch r.URL.Path {
		case "/list":
			writeJSON(w, 200, map[string]any{"value": []string{strings.Repeat("a long list ", 4000)}})
		case "/file":
			if r.Header.Get("Accept") != "*/*" {
				t.Errorf("a file was asked for as %s", r.Header.Get("Accept"))
			}
			_, _ = w.Write([]byte(pdf))
		case "/field":
			writeJSON(w, 200, map[string]any{"size": len(pdf), "data": base64.URLEncoding.EncodeToString([]byte(pdf))})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	node := func(path string, save map[string]any) map[string]any {
		call := map[string]any{"method": "GET", "path": path}
		if save != nil {
			call["save"] = save
		}
		return map[string]any{"description": "Reads.", "annotations": map[string]any{"readOnlyHint": true}, "behind": map[string]any{"call": call}}
	}
	b, _ := json.Marshal(map[string]any{"app": "demo", "id": "mail", "kind": "http", "base_url": srv.URL, "enabled": true, "nodes": map[string]any{
		"list":  node("/list", nil),
		"file":  node("/file", map[string]any{"to": "save_as"}),
		"field": node("/field", map[string]any{"to": "save_as", "from": "data", "encoding": "base64url"}),
		"none":  node("/list", map[string]any{"to": "save_as", "from": "data", "encoding": "base64"}),
	}})
	if res, body := e.do("POST", "/shell/connections", string(b), e.as("demo", nil)); res.StatusCode != 200 {
		t.Fatalf("add: %d %s", res.StatusCode, body)
	}
	return asked
}

// A page calls a tool of its app's own connection: the whole answer, once the
// person lets it through, and of no other app's, nor one that saves a file.
func TestPageCallsItsConnection(t *testing.T) {
	e := newShell(t)
	asked := mailbox(t, e)
	const at, list = "/shell/connections/demo/mail/call", `{"name":"mail_list"}`
	for name, try := range map[string]struct {
		at, body string
		as       map[string]string
	}{
		"the person":         {at, list, nil},
		"another app":        {at, list, e.as("other", nil)},
		"another connection": {"/shell/connections/demo/else/call", list, e.as("demo", nil)},
		"no tool":            {at, `{"name":"mail_gone"}`, e.as("demo", nil)},
		"a tool of its own":  {at, `{"name":"demo_send"}`, e.as("demo", nil)},
	} {
		if res, b := e.do("POST", try.at, try.body, try.as); res.StatusCode < 400 {
			t.Errorf("%s: %d %s", name, res.StatusCode, b)
		}
	}

	// Nobody has allowed it: it waits, and goes no further when the page stops waiting.
	waiting := func() string {
		var items []struct{ ID, Status string }
		_, b := e.do("GET", "/boxes", "", e.as("demo", nil))
		_ = json.Unmarshal([]byte(b), &items)
		if len(items) == 0 {
			return ""
		}
		return items[0].ID
	}
	ctx, leave := context.WithCancel(t.Context())
	n := e.s.g.Node("mail_list")
	_, h, _ := e.s.srv.Dispatch(&mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{Name: n.Name}}, n, map[string]any{}, &graph.Origin{App: "demo"}, "")
	if h == nil || waiting() == "" {
		t.Fatal("a call nobody allowed didn't wait")
	}
	leave()
	if e.s.awaitCall(ctx, h) != nil || waiting() != "" || asked.Load() != 0 {
		t.Fatalf("a call nobody waits for: %q waits, %d sent", waiting(), asked.Load())
	}

	e.allow("demo")
	res, b := e.do("POST", at, list, e.as("demo", nil))
	var got struct {
		IsError           bool
		StructuredContent map[string]any
		Content           []struct{ Text string }
	}
	if err := json.Unmarshal([]byte(b), &got); err != nil || res.StatusCode != 200 || got.IsError || len(got.Content) != 1 || len(got.Content[0].Text) < 48000 {
		t.Fatalf("allowed: %d %.300s", res.StatusCode, b)
	}
	before := asked.Load()
	if _, b := e.do("POST", at, `{"name":"mail_file","arguments":{"save_as":"a.pdf"}}`, e.as("demo", nil)); !strings.Contains(b, `"isError":true`) || asked.Load() != before {
		t.Errorf("a page got a file: %s", b)
	}
}

// A call that saves its answer puts the exact bytes in the work's folder once
// they are let in, beside what is there, and tells the runtime where.
func TestTurnSavesAFile(t *testing.T) {
	e := newShell(t)
	mailbox(t, e)
	dir := t.TempDir()
	tr := &turn{ID: "turn-demo", spec: turnSpec{App: "demo", Tools: raws(`"mail_file"`, `"mail_field"`, `"mail_none"`)}}
	if err := e.s.turns.validateTurnTools(&tr.spec); err != nil {
		t.Fatal(err)
	}
	tr.cond = sync.NewCond(&tr.mu)
	exposed, _ := e.s.turns.exposed(tr)
	server := e.s.turns.server(tr, &graph.Origin{App: "demo", Turn: tr.ID, Save: func(p string, b []byte) (string, error) { return e.s.saveInFolder(dir, p, b) }}, exposed, "")
	ct, st := mcp.NewInMemoryTransports()
	if _, err := server.Connect(t.Context(), st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(t.Context(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	call := func(name string, args map[string]any) *mcp.CallToolResult {
		t.Helper()
		res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	is := func(name, want string) {
		t.Helper()
		if b, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(b) != want { //nolint:gosec // in the test's own folder
			t.Errorf("%s: %q %v", name, b, err)
		}
	}

	// The answer waits: nothing is in the folder until the person lets it in.
	done := make(chan *mcp.CallToolResult, 1)
	go func() {
		res, _ := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "mail_file", Arguments: map[string]any{"save_as": "Inbox files/a.pdf"}})
		done <- res
	}()
	next := 0
	for _, box := range []string{"ob-", "ib-"} {
		var held string
		held, next = heldBy(t, tr, next)
		if left, _ := os.ReadDir(dir); !strings.HasPrefix(held, box) || len(left) != 0 {
			t.Fatalf("%s waits with %v in the folder", held, left)
		}
		if res, b := e.do("POST", "/boxes/"+held+"/approve", `{}`, nil); res.StatusCode != 200 {
			t.Fatalf("%d %s", res.StatusCode, b)
		}
	}
	if res := <-done; res == nil || res.IsError || !strings.HasPrefix(textOf(res), "Saved as Inbox files/a.pdf (") {
		t.Fatalf("%+v", res)
	}
	is("Inbox files/a.pdf", pdf)

	e.allow("demo")
	if res := call("mail_field", map[string]any{"save_as": "Inbox files/a.pdf"}); !strings.HasPrefix(textOf(res), "Saved as Inbox files/a (2).pdf (") {
		t.Errorf("a name that is taken: %s", textOf(res))
	}
	is("Inbox files/a.pdf", pdf)
	is("Inbox files/a (2).pdf", pdf)
	for _, p := range []any{nil, "", 4, "../a.pdf", "/a.pdf", ".claude/settings.json", "a/.b", `a\b`, "c:x", strings.Repeat("d/", maxAppDepth) + "a"} {
		if res := call("mail_file", map[string]any{"save_as": p}); !res.IsError {
			t.Errorf("saved as %v: %s", p, textOf(res))
		}
	}
	if res := call("mail_none", map[string]any{"save_as": "b.pdf"}); !res.IsError {
		t.Errorf("an answer without the file: %s", textOf(res))
	}
	if left, _ := os.ReadDir(dir); len(left) != 1 {
		t.Errorf("the folder has %v", left)
	}
}

// No link on the way leads the file elsewhere.
func TestSavedFileFollowsNoLink(t *testing.T) {
	e, dir, outside := newShell(t), t.TempDir(), t.TempDir()
	if os.Symlink(outside, filepath.Join(dir, "out")) != nil || os.Symlink(filepath.Join(outside, "b"), filepath.Join(dir, "b")) != nil {
		t.Skip("no links here")
	}
	if _, err := e.s.saveInFolder(dir, "out/a", []byte("x")); err == nil {
		t.Error("saved through a linked folder")
	}
	if at, err := e.s.saveInFolder(dir, "b", []byte("x")); err != nil || at != "b (2)" {
		t.Errorf("a link by that name: %q %v", at, err)
	}
	if left, _ := os.ReadDir(outside); len(left) != 0 {
		t.Errorf("outside: %v", left)
	}
}
