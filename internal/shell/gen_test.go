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
// person's order (§10): the first that is on and has its program, or the one
// that issued the thread it goes on in. A caller names no driver, and a turn's
// nested asks stay on its driver. The stand-ins count every start.
func TestGenInThePersonsOrder(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("stand-ins are shell scripts")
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
		{[]drivers.Driver{claude, codex}, `{"app":"shell","prompt":"Test","runtime":"codex","folder":"chat"}`, "Claude"},
		{[]drivers.Driver{codex, claude}, `{"app":"shell","prompt":"Test","runtime":"claude-code","make":"demo"}`, "Codex"},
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
	// A turn's nested ask stays on the turn's driver, whatever the order is now.
	tr, node := progressTurn(t), askedNode(t)
	tr.ID, tr.dir, tr.asks = "test", t.TempDir(), make(chan struct{}, 1)
	tr.spec = turnSpec{App: "demo", driver: claude}
	reply := e.s.turns.askNode(t.Context(), tr, &graph.Origin{App: "demo", Turn: tr.ID}, node, map[string]any{"question": "Test"})
	if reply.IsError || textOf(reply) != "Claude" {
		t.Fatal("nested work changed drivers")
	}
	if got := waitFile(t, starts); got != "claude\ncodex\nclaude\ncodex\nclaude\n" {
		t.Fatalf("drivers ran out of the person's order: %q", got)
	}
}

// A turn writes nothing outside ytre's data folder (§10): its scratch folder,
// its sources' answers and the driver's own files of each run are in the
// data folder's runs, and gone when it ends.
func TestTurnWritesOnlyInTheDataFolder(t *testing.T) {
	d := newOpenData(t)
	e := newShell(t)
	e.addSource("Traffic", d.URL+"/api")
	out := standIn(t, e)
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
