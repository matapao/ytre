package drivers

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSavedTaskLinks(t *testing.T) {
	for link, want := range map[string]string{
		"https://claude.ai/code/routines/trig_abcDEF123456": "trig_abcDEF123456",
		"https://claude.ai/code/routines/trig_abcDEF12345/": "trig_abcDEF12345",
		"trig_abcDEF123456": "trig_abcDEF123456",
		"https://claude.ai.example/code/routines/trig_abcDEF123456": "",
		"trig_abc\"DEF123456": "", "trig_1": "", "": "",
	} {
		if got := TaskOf(link); got != want {
			t.Errorf("%q: %q, not %q", link, got, want)
		}
	}
}

// Only the start of the person's own saved task is put to them.
func TestSavedTaskQuestion(t *testing.T) {
	d := Driver{Kind: "claude-cloud", Task: "trig_abcDEF123456"}
	ask := func(tool string, input map[string]any) bool {
		return d.Begins(map[string]any{"tool_name": tool, "input": input})
	}
	if !ask("RemoteTrigger", map[string]any{"action": "run", "trigger_id": "trig_abcDEF123456"}) {
		t.Error("the start isn't one")
	}
	for _, input := range []map[string]any{
		{"action": "run", "trigger_id": "trig_other1234567"},
		{"action": "create", "trigger_id": "trig_abcDEF123456"},
		{"action": "run", "trigger_id": "trig_abcDEF123456", "body": map[string]any{"text": "more"}},
		nil,
	} {
		if ask("RemoteTrigger", input) {
			t.Errorf("a start: %v", input)
		}
	}
	if ask("Bash", map[string]any{"action": "run", "trigger_id": "trig_abcDEF123456"}) {
		t.Error("another tool is a start")
	}
	if (Driver{Kind: "claude-code", Task: d.Task}).Begins(map[string]any{"tool_name": "RemoteTrigger", "input": map[string]any{"action": "run", "trigger_id": d.Task}}) {
		t.Error("another driver begins by it")
	}
}

const savedProgram = `case " $* " in
*" --cloud "*) printf '%s\n' "$@" > "$OUT/send"; cat > "$OUT/message"; printf '%s' "$` + TokenVariable + `" > "$OUT/token"; echo "$SENT" ;;
*) printf '%s\n' "$@" > "$OUT/begin"; cat > "$OUT/ask"
prev=""
for a in "$@"; do
	if [ "$prev" = --mcp-config ]; then cp "$a" "$OUT/mcp.json"; fi
	prev="$a"
done
echo '{"type":"assistant","message":{"content":[{"type":"text","text":"\"session_id\":\"cse_wrongwrong\""}]}}'
printf '%s\n' "$BEGUN" ;;
esac`

// A conversation begins by the saved task, takes its message on stdin, and
// ends with the answer the person's AI chat gives.
func TestSavedTaskRun(t *testing.T) {
	out := t.TempDir()
	t.Setenv("OUT", out)
	t.Setenv("SENT", `{"ok":true,"session_id":"cse_abcDEF123456"}`)
	t.Setenv("BEGUN", `{"type":"user","message":{"role":"user","content":[{"type":"tool_result","content":"HTTP 200\n{\"session_id\":\"cse_abcDEF123456\"}"}]}}`)
	t.Setenv(TokenVariable, "stale")
	d := fakeDriver(t, "claude-cloud", savedProgram)
	h := Headless{Driver: d, Dir: t.TempDir(), Files: t.TempDir(), Prompt: "Hello", Instructions: []string{"Be brief."}, MCPURL: "http://127.0.0.1:1/mcp",
		Token: "the-turn", StartToken: "start-token", PermissionTool: "mcp__webapps__permission"}
	if r := h.Run(t.Context()); r.OK || !strings.Contains(r.Err, "saved task") {
		t.Fatalf("with no task: %+v", r)
	}
	h.Driver.Task = "https://claude.ai/code/routines/trig_abcDEF123456"
	answers := make(chan string, 1)
	h.Answers = answers
	var session string
	h.OnSession = func(id string) { session = id }
	read := func(name string) string {
		b, _ := os.ReadFile(filepath.Join(out, name)) //nolint:gosec // the test's own temporary folder
		return string(b)
	}

	answers <- "Finished"
	if r := h.Run(t.Context()); !r.OK || r.Text != "Finished" || session != "cse_abcDEF123456" {
		t.Fatalf("%+v in %q", r, session)
	}
	if args := read("begin"); strings.Contains(args, "token") || !strings.Contains(args, "--tools\nRemoteTrigger\n--permission-prompt-tool\nmcp__webapps__permission\n") || !strings.Contains(args, "--strict-mcp-config\n") {
		t.Errorf("to begin: %q", args)
	}
	if ask := read("ask"); !strings.Contains(ask, `{"action":"run","trigger_id":"trig_abcDEF123456"}`) || strings.Contains(ask, "Hello") {
		t.Errorf("asked to begin: %q", ask)
	}
	if cfg := read("mcp.json"); !strings.Contains(cfg, "Bearer start-token") || strings.Contains(cfg, "the-turn") {
		t.Errorf("mcp config: %s", cfg)
	}
	if args := read("send"); args != "-p\n--cloud\ncse_abcDEF123456\n--output-format\njson\n" {
		t.Errorf("to send: %q", args)
	}
	if m := read("message"); !strings.Contains(m, "all with turn the-turn.") || !strings.Contains(m, "turn_answer") || !strings.HasSuffix(m, "\n\nBe brief.\n\nHello") {
		t.Errorf("the message: %q", m)
	}
	if read("token") != "" {
		t.Error("a token is in its environment")
	}

	// It goes on in a session it has, and begins none.
	_ = os.Remove(filepath.Join(out, "begin"))
	h.Session = "cse_other1234567"
	answers <- "More"
	if r := h.Run(t.Context()); !r.OK || r.Text != "More" || read("begin") != "" || !strings.Contains(read("send"), "cse_other1234567") {
		t.Fatalf("again: %+v, %q", r, read("send"))
	}

	// Not begun, not sent, or stopped as it waits.
	h.Session = ""
	t.Setenv("BEGUN", `{"type":"user","message":{"content":[{"type":"tool_result","is_error":true,"content":"\"session_id\":\"cse_abcDEF123456\""}]}}`)
	if r := h.Run(t.Context()); r.OK || !strings.Contains(r.Err, "wasn't started") {
		t.Errorf("not begun: %+v", r)
	}
	h.Session = "cse_abcDEF123456"
	t.Setenv("SENT", `{"ok":false}`)
	if r := h.Run(t.Context()); r.OK || !strings.Contains(r.Err, "couldn't be sent") {
		t.Errorf("not sent: %+v", r)
	}
	for _, session := range []string{"", h.Session} {
		old := h
		old.Session, old.Driver.Program = session, fakeDriver(t, "claude-cloud", `echo "error: unknown option '--fixture'" >&2; exit 1`).Program
		if r := old.Run(t.Context()); r.OK || !strings.Contains(r.Err, "too old") || !strings.Contains(r.Said, "--fixture") {
			t.Errorf("too old, in session %q: %+v", session, r)
		}
	}
	t.Setenv("SENT", `{"ok":true}`)
	ctx, cancel := context.WithCancel(t.Context())
	h.OnSession = func(string) { cancel() }
	if r := h.Run(ctx); r.OK || r.Err != "Stopped" {
		t.Errorf("stopped: %+v", r)
	}
	if left, _ := os.ReadDir(h.Files); len(left) != 0 {
		t.Errorf("the run's files are still there: %v", left)
	}
}
