package shell

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/matapao/ytre/internal/drivers"
	"github.com/matapao/ytre/internal/graph"
)

// Every call to gen reaches a driver through internal/drivers, in the
// person's order (§10): the first that is on and has its program, the one the
// person chose for a turn of their own, or the one that issued the thread it
// goes on in. What an app says of a driver counts for nothing, and a turn's
// nested asks stay on its driver. The fakes count every start.
func TestGenInThePersonsOrder(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fakes are shell scripts")
	}
	const script = `#!/bin/sh
set -eu
name=${0##*/}
echo "$name" >> "${0%/*}/starts"
case "$name" in
claude)
  echo '{"type":"system","subtype":"init","session_id":"s-claude","permissionMode":"default","mcp_servers":[{"name":"webapps","status":"connected"}]}'
  echo '{"type":"assistant","message":{"content":[{"type":"text","text":"Claude"}]}}'
  echo '{"type":"result","subtype":"success","result":"Claude"}' ;;
codex)
  echo '{"type":"thread.started","thread_id":"s-codex"}'
  echo '{"type":"item.completed","item":{"type":"agent_message","text":"Codex"}}'
  echo '{"type":"turn.completed"}' ;;
esac
`
	bin := t.TempDir()
	for _, name := range []string{"codex", "claude"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o700); err != nil { //nolint:gosec // executable test fixtures
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", t.TempDir()) // nothing is looked for there
	claude := drivers.Driver{Kind: "claude-code", Program: filepath.Join(bin, "claude")}
	codex := drivers.Driver{Kind: "codex", Program: filepath.Join(bin, "codex")}
	e := newShell(t)
	e.drive(claude, codex)
	for _, body := range []string{
		`{"app":"shell","prompt":"Test","helper":"codex"}`,
		`{"app":"shell","prompt":"Test","make":"demo","helper":"claude-code"}`,
		`{"app":"shell","prompt":"Test","Helper":null}`,
	} {
		if res, _ := e.do("POST", "/shell/turns", body, nil); res.StatusCode != 400 {
			t.Fatalf("accepted a second driver: %d", res.StatusCode)
		}
	}
	starts := filepath.Join(bin, "starts")
	if _, err := os.Stat(starts); !os.IsNotExist(err) {
		t.Fatal("a rejected turn started a driver")
	}

	const nodes = `"graph":{"entry":"main","nodes":[{"id":"main","exports":["review","check"]},{"id":"review","run":{"runtime":"claude-code"}},{"id":"check","run":{}}]}`
	missing := drivers.Driver{Kind: "claude-code", Program: filepath.Join(bin, "missing")}
	for _, tc := range []struct {
		order       []drivers.Driver
		body, reply string
	}{
		{[]drivers.Driver{codex, claude}, `{"app":"shell","prompt":"Test","runtime":"claude-code","folder":"chat"}`, "Claude"},
		{[]drivers.Driver{claude, codex}, `{"app":"shell","prompt":"Test","runtime":"codex","make":"demo"}`, "Codex"},
		{[]drivers.Driver{codex, claude}, `{"app":"shell","prompt":"Test","folder":"chat"}`, "Codex"},
		{[]drivers.Driver{codex, claude}, `{"app":"demo","prompt":"Test","runtime":"claude-code"}`, "Codex"},
		{[]drivers.Driver{codex, claude}, `{"app":"shell","prompt":"Again","runtime":"codex","folder":"chat","session":"s-claude"}`, "Claude"},
		{[]drivers.Driver{codex, claude}, `{"app":"shell","prompt":"Again","folder":"chat","session":"s-claude"}`, "Claude"},
		{[]drivers.Driver{missing, codex}, `{"app":"demo","prompt":"Test",` + nodes + `}`, "Codex"},
	} {
		e.drive(tc.order...)
		ch := e.startTurn(tc.body)
		if d := next(t, ch, "done").data; d["ok"] != true || d["text"] != tc.reply {
			t.Fatalf("%s: %v", tc.body, d)
		}
	}
	e.drive(codex)
	if res, _ := e.do("POST", "/shell/turns", `{"app":"shell","prompt":"Again","folder":"chat","session":"s-claude"}`, nil); res.StatusCode != 400 {
		t.Fatalf("a thread went on with another driver: %d", res.StatusCode)
	}
	for _, kind := range []string{"claude-code", "other"} {
		if res, _ := e.do("POST", "/shell/turns", `{"app":"shell","prompt":"Test","folder":"chat","runtime":"`+kind+`"}`, nil); res.StatusCode != 400 {
			t.Fatalf("a turn went to another driver than the one chosen: %d", res.StatusCode)
		}
	}
	// A turn's nested ask stays on the turn's driver, whatever the order is now.
	tr, node := progressTurn(t), askedNode(t)
	tr.ID, tr.dir, tr.asks = "test", t.TempDir(), make(chan struct{}, 1)
	tr.spec = turnSpec{App: "demo", driver: claude}
	reply := e.s.turns.askNode(t.Context(), tr, &graph.Origin{App: "demo", Turn: tr.ID}, node, map[string]any{"question": "Test"})
	if reply.IsError || textOf(reply) != "Claude" {
		t.Fatal("nested work changed drivers")
	}
	if got := waitFile(t, starts); got != "claude\ncodex\ncodex\ncodex\nclaude\nclaude\ncodex\nclaude\n" {
		t.Fatalf("drivers ran out of the person's order: %q", got)
	}
}

// The name of a session tells nothing of its driver, and goes on in it from the
// app and the folder it was given to alone. The driver's own ID, as an app kept
// it from before, still does.
func TestSessionNamesNoDriver(t *testing.T) {
	e := newShell(t)
	out := fakeDriver(t, e)
	turn := func(session string) string {
		t.Helper()
		for _, name := range []string{"args", "ready"} {
			_ = os.Remove(filepath.Join(out, name))
		}
		ch := e.startTurn(`{"app":"demo","prompt":"Test","folder":"work","session":"` + session + `"}`)
		told, _ := next(t, ch, "session").data["session"].(string)
		waitFile(t, filepath.Join(out, "ready"))
		if resumed := strings.Contains(waitFile(t, filepath.Join(out, "args")), "--resume\nsess-1\n"); resumed != (session != "") {
			t.Errorf("from %q, resumed: %v", session, resumed)
		}
		if err := os.WriteFile(filepath.Join(out, "go"), []byte("Done\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if done := next(t, ch, "done").data; done["ok"] != true || done["session"] != told {
			t.Errorf("%v, not in %q", done, told)
		}
		return told
	}
	name := turn("")
	if !sessionName.MatchString(name) {
		t.Fatalf("the session is %q", name)
	}
	if again := turn(name); again != name {
		t.Errorf("went on in %q as %q", name, again)
	}
	for _, body := range []string{
		`{"app":"demo","prompt":"Test","folder":"other","session":"` + name + `"}`,
		`{"app":"shell","prompt":"Test","folder":"work","session":"` + name + `"}`,
		`{"app":"demo","prompt":"Test","folder":"work","session":"` + strings.Repeat("0", 64) + `"}`,
	} {
		if res, _ := e.do("POST", "/shell/turns", body, nil); res.StatusCode != 400 {
			t.Errorf("%s: %d", body, res.StatusCode)
		}
	}
	// As a profile from before has it.
	if err := os.WriteFile(filepath.Join(e.data, "sessions", name), []byte("1"), 0o600); err != nil {
		t.Fatal(err)
	}
	if again := turn("sess-1"); again != name {
		t.Errorf("went on in the driver's own as %q", again)
	}
	turn("sess-1")
}

// What a driver's program says of itself as it fails is for the person, in a
// turn of their own. An app hears what failed, and Activity says no more.
func TestWhatAFailedProgramSaid(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake is a shell script")
	}
	const script = `#!/bin/sh
echo "error: unknown option '--fixture'" >&2
echo "Authorization: Bearer fixture-secret" >&2
exit 1
`
	program := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(program, []byte(script), 0o700); err != nil { //nolint:gosec // an executable test fixture
		t.Fatal(err)
	}
	e := newShell(t)
	e.drive(drivers.Driver{Kind: "claude-code", Program: program})
	for _, spec := range []string{`{"app":"shell","prompt":"Test","folder":"chat"}`, `{"app":"shell","prompt":"Test","make":"demo"}`, `{"app":"demo","prompt":"Test"}`} {
		why, _ := next(t, e.startTurn(spec), "done").data["error"].(string)
		if !strings.Contains(why, "too old") || strings.Contains(why, "fixture-secret") || strings.Contains(why, "--fixture") != strings.Contains(spec, `"shell"`) {
			t.Errorf("%s: %q", spec, why)
		}
	}
	if _, b := e.do("GET", "/shell/activity", "", nil); strings.Contains(b, "fixture") || !strings.Contains(b, "too old") {
		t.Errorf("in Activity: %s", b)
	}
}

// A turn writes nothing outside ytre's data folder (§10): its scratch folder,
// its sources' answers and the driver's own files of each run are in the
// data folder's runs, and gone when it ends.
func TestTurnWritesOnlyInTheDataFolder(t *testing.T) {
	d := newOpenData(t)
	e := newShell(t)
	e.addSource("Traffic", d.URL+"/api")
	out := fakeDriver(t, e)
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	for _, spec := range []string{ownerChat, `{"app":"demo","prompt":"Look","folder":"none"}`} {
		for _, name := range []string{"ready", "cwd"} {
			_ = os.Remove(filepath.Join(out, name))
		}
		ch := e.startTurn(spec)
		waitFile(t, filepath.Join(out, "ready"))
		cwd := strings.TrimSpace(waitFile(t, filepath.Join(out, "cwd")))
		runs, _ := os.ReadDir(e.s.runs())
		var names []string
		for _, r := range runs {
			names = append(names, strings.SplitN(r.Name(), "-", 2)[0])
		}
		slices.Sort(names)
		want := []string{"run", "sources"}
		if spec != ownerChat {
			want = []string{"run", "turn"}
			if filepath.Base(filepath.Dir(cwd)) != runsFolder {
				t.Errorf("the scratch folder is outside the data folder: %s", cwd)
			}
		}
		if !slices.Equal(names, want) {
			t.Errorf("%s: runs hold %v, want %v", spec, names, want)
		}
		if err := os.WriteFile(filepath.Join(out, "go"), []byte("Done\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if done := next(t, ch, "done").data; done["ok"] != true {
			t.Fatalf("%s: %v", spec, done)
		}
	}
	if left, _ := os.ReadDir(tmp); len(left) != 0 {
		t.Errorf("wrote to the temporary folder: %v", left)
	}
	if left, _ := os.ReadDir(e.s.runs()); len(left) != 0 {
		t.Errorf("left in runs: %v", left)
	}
}
