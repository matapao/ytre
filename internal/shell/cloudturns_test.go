package shell

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// fakeCloud makes a fake Codex the program of the one driver, in the cloud: it
// writes what it was given where the test reads it, and ends with the test's word.
func fakeCloud(t *testing.T, e *shellEnv) string {
	t.Helper()
	out := fakeDriver(t, e) // its pipe, and no turn on Windows
	program := filepath.Join(t.TempDir(), "codex")
	script := `#!/bin/sh
out="` + out + `"
printf '%s\n' "$@" > "$out/args"
env > "$out/env"
pwd > "$out/cwd"
cat > "$out/prompt.part"
mv "$out/prompt.part" "$out/prompt"
echo '{"type":"thread.started","thread_id":"thread-1"}'
echo '{"type":"turn.started"}'
IFS= read -r answer < "$out/go"
printf '{"type":"item.completed","item":{"id":"item_0","type":"agent_message","text":"%s"}}\n' "$answer"
echo '{"type":"turn.completed","usage":{}}'
`
	if err := os.WriteFile(program, []byte(script), 0o755); err != nil { //nolint:gosec // the fake must be executable
		t.Fatal(err)
	}
	if err := writeParts(e.s.data, parts{Creator: true, Agents: []string{"codex-cloud"}, Paths: map[string]string{"codex": program}}); err != nil {
		t.Fatal(err)
	}
	return out
}

func finishCloud(t *testing.T, out string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(out, "go"), []byte("Finished\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(filepath.Join(out, "prompt"))
}

var turnNamed = regexp.MustCompile(`each with turn ([0-9a-f]{32,})\.`)

func cloudKey(t *testing.T, out string) string {
	t.Helper()
	m := turnNamed.FindStringSubmatch(waitFile(t, filepath.Join(out, "prompt")))
	if m == nil {
		t.Fatal("the message names no turn")
	}
	return m[1]
}

// letChat approves the chat, to take part in turns or not.
func (r *remoteEnv) letChat(id string, turns bool) {
	r.t.Helper()
	b, _ := json.Marshal(map[string]any{"version": 1, "code": r.s.remote.assistantCode(id), "turns": turns})
	if res, b := r.do("POST", "/shell/remote/assistants/"+id+"/approve", string(b), nil); res.StatusCode != http.StatusNoContent {
		r.t.Fatalf("approve: %d %s", res.StatusCode, b)
	}
}

// A driver in the cloud is off until the person turns it on, on a profile from
// before it too, and starts from the program of the one on this computer.
func TestCloudDriverInSettings(t *testing.T) {
	e := newShell(t)
	if p := readParts(e.data); len(p.Agents) != 2 {
		t.Fatalf("on by itself: %+v", p)
	}
	program := filepath.Join(t.TempDir(), "codex")
	if err := os.WriteFile(program, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if res, _ := e.do("PUT", "/shell/parts", `{"paths":{"codex-cloud":`+quoted(program)+`}}`, nil); res.StatusCode != 400 {
		t.Fatalf("a program of its own: %d", res.StatusCode)
	}
	if res, b := e.do("PUT", "/shell/parts", `{"paths":{"codex":`+quoted(program)+`},"agents":{"claude-code":false,"codex":false,"codex-cloud":true}}`, nil); res.StatusCode != 200 {
		t.Fatalf("%d %s", res.StatusCode, b)
	}
	if d := e.s.order(); len(d) != 1 || d[0].Kind != "codex-cloud" || d[0].Program != program {
		t.Fatalf("%+v", d)
	}
	if got := e.s.Runtimes()[0]; got.Cloud != "Codex" || got.Chat || !got.Found || !got.On {
		t.Fatalf("Settings: %+v", got)
	}
}

// The person's own turn in the cloud: its tools come by the AI chat the person
// let take part, by the key in its message, while it runs.
func TestCloudTurn(t *testing.T) {
	r := newRemote(t)
	out := fakeCloud(t, r.shellEnv)
	id, address := r.addAssistant("Chat")
	cs := r.chat(address)

	// With no chat to come back by, it says so and starts nothing.
	done := next(t, r.startTurn(`{"app":"shell","prompt":"Test","folder":"chat"}`), "done").data
	if done["ok"] == true || !strings.Contains(fmt.Sprint(done["error"]), "AI chat") {
		t.Fatalf("%v", done)
	}
	if exists(filepath.Join(out, "args")) {
		t.Fatal("the program started")
	}

	r.letChat(id, true)
	ch := r.startTurn(`{"app":"shell","prompt":"Test","folder":"chat"}`)
	key := cloudKey(t, out)
	if args := waitFile(t, filepath.Join(out, "args")); args != "exec\n--cloud\n--json\n--skip-git-repo-check\n-\n" {
		t.Errorf("arguments: %q", args)
	}
	if env := waitFile(t, filepath.Join(out, "env")); strings.Contains(env, key) {
		t.Error("the key is in the environment")
	}
	if text, bad := call(t, cs, "turn_tools", map[string]any{"turn": key}); bad || !strings.Contains(text, `"deploy_app"`) || !strings.Contains(text, askUserTool) || !strings.Contains(text, "inputSchema") {
		t.Fatalf("its tools: %s", text)
	}
	if text, bad := call(t, cs, "turn_call", map[string]any{"turn": key, "tool": "list_apps"}); bad || !strings.Contains(text, "demo") {
		t.Fatalf("a call: %s", text)
	}
	if text, bad := call(t, cs, "turn_read", map[string]any{"turn": key, "tool": "list_apps"}); bad || !strings.Contains(text, "demo") {
		t.Fatalf("reading: %s", text)
	}
	if text, bad := call(t, cs, "turn_read", map[string]any{"turn": key, "tool": "deploy_app"}); !bad || !strings.Contains(text, "turn_call") {
		t.Fatalf("reading with a tool that writes: %s", text)
	}
	if _, bad := call(t, cs, "turn_call", map[string]any{"turn": key, "tool": "no_such"}); !bad {
		t.Error("called a tool it hasn't")
	}
	if _, bad := call(t, cs, "turn_tools", map[string]any{"turn": randID() + randID()}); !bad {
		t.Error("another key opened something")
	}
	// The key is no token on this computer.
	if _, ok := r.s.turns.caller(key); ok {
		t.Error("the key opens /mcp")
	}
	finishCloud(t, out)
	var states []string
	for ev := range ch {
		if ev.name == "progress" && ev.data["name"] == "list_apps" {
			states = append(states, fmt.Sprint(ev.data["state"]))
		}
		if ev.name == "done" {
			if ev.data["ok"] != true || ev.data["text"] != "Finished" || ev.data["session"] != "thread-1" {
				t.Fatalf("%v", ev.data)
			}
			break
		}
	}
	if strings.Join(states, " ") != "started completed started completed" {
		t.Errorf("shown: %v", states)
	}
	if _, bad := call(t, cs, "turn_tools", map[string]any{"turn": key}); !bad {
		t.Error("the turn is over")
	}

	// It goes on in the same thread, with a key of its own.
	ch = r.startTurn(`{"app":"shell","prompt":"More","folder":"chat","session":"thread-1"}`)
	again := cloudKey(t, out)
	if args := waitFile(t, filepath.Join(out, "args")); again == key || !strings.HasSuffix(args, "resume\nthread-1\n-\n") {
		t.Errorf("again: %q", args)
	}
	// Taken back, the chat reaches nothing more, though the turn runs.
	if res, b := r.do("POST", "/shell/remote/assistants/"+id+"/apps", `{"version":1}`, nil); res.StatusCode != 200 {
		t.Fatalf("%d %s", res.StatusCode, b)
	}
	if text, bad := call(t, cs, "turn_call", map[string]any{"turn": again, "tool": "list_apps"}); !bad || strings.Contains(text, "demo") {
		t.Errorf("after it was taken back: %s", text)
	}
	finishCloud(t, out)
	next(t, ch, "done")
}

// An app's turn in the cloud gets its folder as tools. One that needs no tools
// needs no chat, and nothing of this computer goes along.
func TestCloudAppTurn(t *testing.T) {
	r := newRemote(t)
	out := fakeCloud(t, r.shellEnv)
	ch := r.startTurn(`{"app":"demo","prompt":"Test","folder":"none"}`)
	if prompt := waitFile(t, filepath.Join(out, "prompt")); prompt != "Test" {
		t.Errorf("its message: %q", prompt)
	}
	if cwd := waitFile(t, filepath.Join(out, "cwd")); !strings.Contains(cwd, "run-") {
		t.Errorf("it started in %s", cwd)
	}
	finishCloud(t, out)
	if done := next(t, ch, "done").data; done["ok"] != true {
		t.Fatalf("%v", done)
	}

	id, address := r.addAssistant("Chat")
	cs := r.chat(address)
	r.letChat(id, true)
	ch = r.startTurn(`{"app":"demo","prompt":"Test","folder":"work"}`)
	key := cloudKey(t, out)
	if text, bad := call(t, cs, "turn_call", map[string]any{"turn": key, "tool": "folder_write", "arguments": map[string]any{"path": "notes/a.txt", "text": "Kept"}}); bad {
		t.Fatal(text)
	}
	if text, bad := call(t, cs, "turn_read", map[string]any{"turn": key, "tool": "folder_read", "arguments": map[string]any{"path": "notes/a.txt"}}); bad || text != "Kept" {
		t.Errorf("read back: %s", text)
	}
	if _, bad := call(t, cs, "turn_read", map[string]any{"turn": key, "tool": "folder_write", "arguments": map[string]any{"path": "b.txt", "text": "No"}}); !bad {
		t.Error("wrote by the tool that only reads")
	}
	if b, _ := os.ReadFile(filepath.Join(r.data, "folders", "demo", "work", "notes", "a.txt")); string(b) != "Kept" {
		t.Errorf("the file: %q", b)
	}
	finishCloud(t, out)
	next(t, ch, "done")
}

// A call that takes long is answered at once, and its result is collected.
func TestCloudCallWaits(t *testing.T) {
	release := make(chan struct{})
	srv := mcp.NewServer(&mcp.Implementation{Name: "test"}, nil)
	srv.AddTool(&mcp.Tool{Name: "slow", InputSchema: objectSchema(map[string]any{})}, toolHandler(func(_ context.Context, _ map[string]any) *mcp.CallToolResult {
		<-release
		return textResult("Finally")
	}))
	here, there := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(t.Context(), there, nil); err != nil {
		t.Fatal(err)
	}
	tools, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(t.Context(), here, nil)
	if err != nil {
		t.Fatal(err)
	}
	c := &cloudTurn{life: t.Context(), tools: tools, patience: time.Millisecond, calls: map[string]chan *mcp.CallToolResult{},
		started: func(string, string, map[string]any) {}, ended: func(string, *mcp.CallToolResult) {}}
	if text := resultText(c.call(t.Context(), "slow", map[string]any{})); !strings.Contains(text, "turn_wait with call call-1") {
		t.Fatal(text)
	}
	close(release)
	c.patience = time.Minute
	if text := resultText(c.wait(t.Context(), "call-1")); text != "Finally" {
		t.Fatal(text)
	}
	if !c.wait(t.Context(), "call-1").IsError {
		t.Error("collected twice")
	}
	c.patience = 0
	for range maxCloudCalls {
		c.calls[randID()] = make(chan *mcp.CallToolResult, 1)
	}
	if !c.call(t.Context(), "slow", map[string]any{}).IsError {
		t.Error("no limit on what waits")
	}
}
