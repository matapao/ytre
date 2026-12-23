package shell

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/matapao/ytre/internal/drivers"
	"github.com/matapao/ytre/internal/gates"
	"github.com/matapao/ytre/internal/graph"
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

var turnNamed = regexp.MustCompile(`all with turn ([0-9a-f]{32,})\.`)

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
	if _, bad := call(t, cs, "turn_change", map[string]any{"turn": key, "tool": "no_such"}); !bad {
		t.Error("called a tool it hasn't")
	}
	if _, bad := call(t, cs, "turn_tools", map[string]any{"turn": randID() + randID()}); !bad {
		t.Error("another key opened something")
	}
	if _, bad := call(t, cs, "turn_answer", map[string]any{"turn": key, "text": "No"}); !bad {
		t.Error("answered a turn whose driver does")
	}
	// The key is no token on this computer.
	if _, ok := r.s.turns.caller(key); ok {
		t.Error("the key opens /mcp")
	}
	finishCloud(t, out)
	var states []string
	session := ""
	for ev := range ch {
		if ev.name == "progress" && ev.data["name"] == "list_apps" {
			states = append(states, fmt.Sprint(ev.data["state"]))
		}
		if ev.name == "done" {
			if session, _ = ev.data["session"].(string); ev.data["ok"] != true || ev.data["text"] != "Finished" || !sessionName.MatchString(session) {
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
	ch = r.startTurn(`{"app":"shell","prompt":"More","folder":"chat","session":"` + session + `"}`)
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

// noCloud checks that an app isn't told of the cloud where its turn failed for
// want, and that the person reads why in Activity.
func (r *remoteEnv) noCloud(app string, done map[string]any, want string) {
	r.t.Helper()
	_, mine := r.do("GET", "/shell/activity", "", r.as(app, nil))
	_, all := r.do("GET", "/shell/activity", "", nil)
	told := fmt.Sprint(done["error"])
	if done["ok"] == true || !strings.Contains(told, "in Activity in") || strings.Contains(told+mine, "cloud") || strings.Contains(told+mine, want) || !strings.Contains(all, want) {
		r.t.Errorf("the app was told %v and sees %s; the person sees %s", done, mine, all)
	}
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

	r.noCloud("demo", next(t, r.startTurn(`{"app":"demo","prompt":"Test","folder":"work"}`), "done").data, "through an AI chat")
	asking, node := progressTurn(t), askedNode(t)
	asking.ID, asking.dir, asking.asks = "test", t.TempDir(), make(chan struct{}, 1)
	asking.spec = turnSpec{App: "demo", driver: r.s.order()[0], Folder: "work"}
	reply := r.s.turns.askNode(t.Context(), asking, &graph.Origin{App: "demo", Turn: asking.ID}, node, map[string]any{"question": "Test"})
	r.noCloud("demo", map[string]any{"ok": !reply.IsError, "error": textOf(reply)}, "through an AI chat")

	id, address := r.addAssistant("Chat")
	cs := r.chat(address)
	r.letChat(id, true)
	ch = r.startTurn(`{"app":"demo","prompt":"Test","folder":"work"}`)
	key := cloudKey(t, out)
	if text, bad := call(t, cs, "turn_change", map[string]any{"turn": key, "tool": "folder_write", "arguments": map[string]any{"path": "notes/a.txt", "text": "Kept"}}); bad {
		t.Fatal(text)
	}
	if text, bad := call(t, cs, "turn_read", map[string]any{"turn": key, "tool": "folder_read", "arguments": map[string]any{"path": "notes/a.txt"}}); bad || text != "Kept" {
		t.Errorf("read back: %s", text)
	}
	if text, bad := call(t, cs, "turn_read", map[string]any{"turn": key, "tool": "folder_list"}); bad || !strings.Contains(text, "a.txt") {
		t.Errorf("listed: %s", text)
	}
	if text, bad := call(t, cs, "turn_call", map[string]any{"turn": key, "tool": "folder_write", "arguments": map[string]any{"path": "b.txt", "text": "No"}}); !bad || !strings.Contains(text, "turn_change") {
		t.Errorf("overwrote by the tool that doesn't: %s", text)
	}
	if _, bad := call(t, cs, "turn_read", map[string]any{"turn": key, "tool": "folder_write", "arguments": map[string]any{"path": "b.txt", "text": "No"}}); !bad {
		t.Error("wrote by the tool that only reads")
	}
	if b, _ := os.ReadFile(filepath.Join(r.data, "folders", "demo", "work", "notes", "a.txt")); string(b) != "Kept" {
		t.Errorf("the file: %q", b)
	}
	finishCloud(t, out)
	for ev := range ch {
		if text := fmt.Sprint(ev.data["text"]); ev.name == "activity" && text != "Using a tool" && text != "Finished" {
			t.Errorf("the app hears of its folder: %s", text)
		}
	}
}

// A call that takes long is answered at once, and its result is collected, as
// often as it is asked for and by a driver that never got the call's id too.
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
	c := &cloudTurn{life: t.Context(), tools: tools, patience: time.Millisecond,
		started: func(string, string, map[string]any) {}, ended: func(string, *mcp.CallToolResult) {}}
	if text := resultText(c.call(t.Context(), "slow", map[string]any{})); !strings.Contains(text, "turn_wait with call call-1") {
		t.Fatal(text)
	}
	c.patience = time.Minute
	gone, cut := context.WithCancel(t.Context())
	cut()
	c.call(gone, "slow", map[string]any{})
	if text := resultText(c.collect(t.Context(), "")); text != `[{"call":"call-1","tool":"slow","finished":false},{"call":"call-2","tool":"slow","finished":false}]` {
		t.Fatal(text)
	}
	close(release)
	for _, id := range []string{"call-1", "call-2", "call-1"} {
		if text := resultText(c.collect(t.Context(), id)); text != "Finally" {
			t.Fatal(id, text)
		}
	}
	if !c.collect(t.Context(), "call-3").IsError {
		t.Error("collected a call that wasn't made")
	}
	for range maxCloudCalls {
		c.call(t.Context(), "slow", map[string]any{})
	}
	if len(c.calls) != maxCloudCalls || !c.collect(t.Context(), "call-2").IsError || c.collect(t.Context(), "call-3").IsError {
		t.Errorf("%d calls are kept", len(c.calls))
	}
	for _, k := range c.calls {
		k.done = make(chan struct{})
	}
	if !c.call(t.Context(), "slow", map[string]any{}).IsError {
		t.Error("no limit on what waits")
	}
}

// Which tool calls which: by the marks, and anything unmarked by the widest.
func TestCallWith(t *testing.T) {
	yes, no := true, false
	for _, c := range []struct {
		want  string
		marks *mcp.ToolAnnotations
	}{
		{turnRead, &mcp.ToolAnnotations{ReadOnlyHint: true}},
		{turnCall, &mcp.ToolAnnotations{DestructiveHint: &no, OpenWorldHint: &no}},
		{turnChange, &mcp.ToolAnnotations{DestructiveHint: &no}},
		{turnChange, &mcp.ToolAnnotations{OpenWorldHint: &no}},
		{turnChange, &mcp.ToolAnnotations{DestructiveHint: &yes, OpenWorldHint: &no}},
		{turnChange, &mcp.ToolAnnotations{}},
		{turnChange, nil},
	} {
		if got := callWith(&mcp.Tool{Annotations: c.marks}); got != c.want {
			t.Errorf("%+v: %s, not %s", c.marks, got, c.want)
		}
	}
	if got := callWith(deployAppDefinition(true)); got != turnCall {
		t.Errorf("deploy_app: %s", got)
	}
}

// A driver that begins by the person's saved task: the start waits for them,
// the message goes after it, and the answer comes by the AI chat.
func TestCloudSavedTurn(t *testing.T) {
	r := newRemote(t)
	out := fakeDriver(t, r.shellEnv) // its pipe, and no turn on Windows
	program := filepath.Join(t.TempDir(), "claude")
	script := `#!/bin/sh
out="` + out + `"
case " $* " in
*" --cloud "*)
	cat > "$out/prompt.part"
	mv "$out/prompt.part" "$out/prompt"
	echo '{"ok":true}' ;;
*)
	prev=""
	for a in "$@"; do
		if [ "$prev" = --mcp-config ]; then cp "$a" "$out/mcp.part"; mv "$out/mcp.part" "$out/mcp.json"; fi
		prev="$a"
	done
	IFS= read -r answer < "$out/go"
	printf '{"type":"user","message":{"content":[{"type":"tool_result","content":"%s"}]}}\n' "$answer" ;;
esac
`
	if err := os.WriteFile(program, []byte(script), 0o755); err != nil { //nolint:gosec // the fake must be executable
		t.Fatal(err)
	}
	if err := writeParts(r.data, parts{Creator: true, Agents: []string{"claude-cloud"}, Paths: map[string]string{"claude-code": program}}); err != nil {
		t.Fatal(err)
	}
	if r.s.available() {
		t.Fatal("it runs without a saved task")
	}
	if res, _ := r.do("PUT", "/shell/parts", `{"tasks":{"claude-cloud":"https://example.com/trig_abcDEF123456"}}`, nil); res.StatusCode != 400 {
		t.Fatalf("a link to something else: %d", res.StatusCode)
	}
	if res, _ := r.do("PUT", "/shell/parts", `{"tasks":{"codex-cloud":"trig_abcDEF123456"}}`, nil); res.StatusCode != 400 {
		t.Fatalf("a task for one that has none: %d", res.StatusCode)
	}
	if res, b := r.do("PUT", "/shell/parts", `{"tasks":{"claude-cloud":"https://claude.ai/code/routines/trig_abcDEF123456"}}`, nil); res.StatusCode != 200 || !r.s.available() {
		t.Fatalf("%d %s", res.StatusCode, b)
	}
	id, address := r.addAssistant("Chat")
	cs := r.chat(address)
	r.letChat(id, true)

	ch := r.startTurn(`{"app":"shell","prompt":"Test","folder":"chat"}`)
	asking := editClient(t, fakeDriverTransport(t, out))
	if tools, err := asking.ListTools(t.Context(), nil); err != nil || len(tools.Tools) != 1 {
		t.Fatalf("what the start can reach: %+v %v", tools, err)
	}
	if text, _ := call(t, asking, "permission", map[string]any{"tool_name": "RemoteTrigger", "input": map[string]any{"action": "create"}}); !strings.Contains(text, `"deny"`) {
		t.Fatalf("something else than the start: %s", text)
	}
	answered := make(chan string, 1)
	go func() {
		res, err := asking.CallTool(t.Context(), &mcp.CallToolParams{Name: "permission", Arguments: map[string]any{"tool_name": "RemoteTrigger",
			"input": map[string]any{"action": "run", "trigger_id": "trig_abcDEF123456"}}})
		if err != nil {
			answered <- err.Error()
			return
		}
		answered <- resultText(res)
	}()
	var held string
	for held == "" {
		if ev := next(t, ch, "activity"); ev.data["held"] != nil {
			held = fmt.Sprint(ev.data["held"])
		}
	}
	if exists(filepath.Join(out, "prompt")) {
		t.Fatal("the message went before the person said yes")
	}
	if res, b := r.do("POST", "/boxes/"+held+"/approve", `{}`, nil); res.StatusCode != 200 {
		t.Fatalf("approving: %d %s", res.StatusCode, b)
	}
	if text := <-answered; !strings.Contains(text, `"behavior":"allow"`) {
		t.Fatalf("after yes: %s", text)
	}
	if err := os.WriteFile(filepath.Join(out, "go"), []byte(`HTTP 200 {\"session_id\":\"cse_abcDEF123456\"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	key := cloudKey(t, out)
	if text, bad := call(t, cs, "turn_read", map[string]any{"turn": key, "tool": "list_apps"}); bad || !strings.Contains(text, "demo") {
		t.Fatalf("a tool: %s", text)
	}
	if text, bad := call(t, cs, "turn_answer", map[string]any{"turn": key, "text": "Finished"}); bad {
		t.Fatalf("its answer: %s", text)
	}
	done := next(t, ch, "done").data
	session, _ := done["session"].(string)
	if done["ok"] != true || done["text"] != "Finished" || !sessionName.MatchString(session) {
		t.Fatalf("%v", done)
	}

	// It goes on in the same conversation, and nothing asks.
	_ = os.Remove(filepath.Join(out, "prompt"))
	_ = os.Remove(filepath.Join(out, "mcp.json"))
	ch = r.startTurn(`{"app":"shell","prompt":"More","folder":"chat","session":"` + session + `"}`)
	key = cloudKey(t, out)
	if _, bad := call(t, cs, "turn_answer", map[string]any{"turn": key, "text": "Again"}); bad {
		t.Error("no second answer")
	}
	if done := next(t, ch, "done").data; done["text"] != "Again" || exists(filepath.Join(out, "mcp.json")) {
		t.Fatalf("again: %v", done)
	}

	// An app's turn waits too, and the app learns no more than that.
	ch = r.startTurn(`{"app":"demo","prompt":"Test","folder":"work"}`)
	asking = editClient(t, fakeDriverTransport(t, out))
	go func() {
		_, _ = asking.CallTool(t.Context(), &mcp.CallToolParams{Name: "permission", Arguments: map[string]any{"tool_name": "RemoteTrigger",
			"input": map[string]any{"action": "run", "trigger_id": "trig_abcDEF123456"}}})
		answered <- ""
	}()
	for {
		if ev := next(t, ch, "activity"); strings.Contains(fmt.Sprint(ev.data["text"]), "Waiting for you") {
			if ev.data["held"] != nil {
				t.Errorf("the app was given the question: %v", ev.data)
			}
			break
		}
	}
	if _, b := r.do("GET", "/boxes?all=1", "", r.as("demo", nil)); strings.Contains(b, "cloud_conversation") {
		t.Errorf("the app sees the question: %s", b)
	}
	_, b := r.do("GET", "/boxes", "", nil)
	var boxes []gates.BoxItem
	if err := json.Unmarshal([]byte(b), &boxes); err != nil || len(boxes) != 1 || !strings.Contains(b, "for demo in") { // its id: an app chooses its name
		t.Fatalf("what the person sees: %s", b)
	}
	if res, b := r.do("POST", "/boxes/"+boxes[0].ID+"/reject", `{}`, nil); res.StatusCode != 200 {
		t.Fatalf("declining: %d %s", res.StatusCode, b)
	}
	<-answered
	if err := os.WriteFile(filepath.Join(out, "go"), []byte("Not approved.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.noCloud("demo", next(t, ch, "done").data, "wasn't started in the cloud")

	// A question nobody answers in time goes from Activity.
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	if r.s.turns.mayBegin(gone, &turn{ID: "late", spec: turnSpec{App: "demo", driver: r.s.order()[0]}}) {
		t.Fatal("it began unasked")
	}
	if _, b := r.do("GET", "/boxes", "", nil); strings.Contains(b, "cloud_conversation") {
		t.Fatalf("the question stays: %s", b)
	}
}

// A person who lets one app begin conversations in the cloud for good has let
// that app, as it is installed now, with that driver, and nobody else.
func TestCloudStartIsAllowedForOneApp(t *testing.T) {
	e := newShell(t)
	begin := func(app, kind string) (<-chan bool, context.CancelFunc) {
		ctx, stop := context.WithCancel(t.Context())
		began := make(chan bool, 1)
		tn := &turn{ID: "turn-" + randID(), spec: turnSpec{App: app, driver: drivers.Driver{Kind: kind}}}
		tn.cond = sync.NewCond(&tn.mu)
		go func() { began <- e.s.turns.mayBegin(ctx, tn) }()
		return began, stop
	}
	asked := func() string {
		t.Helper()
		for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
			if items := e.s.srv.Waiting()["shell"]; items == 1 {
				var boxes []gates.BoxItem
				if _, b := e.do("GET", "/boxes", "", nil); json.Unmarshal([]byte(b), &boxes) == nil && len(boxes) == 1 {
					return boxes[0].ID
				}
			}
		}
		t.Fatal("the person isn't asked")
		return ""
	}
	began, stop := begin("demo", "one")
	if res, b := e.do("POST", "/boxes/"+asked()+"/always", `{"scope":"tool"}`, nil); res.StatusCode != 200 || !<-began {
		t.Fatalf("allowing it: %d %s", res.StatusCode, b)
	}
	stop()
	if began, stop = begin("demo", "one"); !<-began {
		t.Fatal("asked again for the same app")
	}
	stop()
	replaced := func() {
		if err := errors.Join(writeAtomic(installationFile(e.s.data, "demo"), []byte("another")),
			setMeta(e.s.data, "demo", func(m *appMeta) { m.Installation = "another" })); err != nil {
			t.Fatal(err)
		}
	}
	for name, tc := range map[string]struct {
		app, kind string
		before    func()
	}{"another app": {app: "other", kind: "one"}, "another driver": {app: "demo", kind: "two"}, "an app installed in its place": {"demo", "one", replaced}} {
		if tc.before != nil {
			tc.before()
		}
		began, stop := begin(tc.app, tc.kind)
		id := asked()
		if res, b := e.do("POST", "/boxes/"+id+"/reject", `{}`, nil); res.StatusCode != 200 || <-began {
			t.Errorf("%s: %d %s", name, res.StatusCode, b)
		}
		stop()
	}
}
