package shell

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/matapao/ytre/internal/drivers"
)

// A new profile starts with no part, and stays as the person chose. One that
// was opened before there was a choice keeps every part. A choice that can't
// be read turns no agent on.
func TestPartsByDefault(t *testing.T) {
	none := func(string) string { return "" }
	data := t.TempDir()
	if err := startParts(data, none); err != nil {
		t.Fatal(err)
	}
	if p := readParts(data); p.Creator || len(p.Agents) != 0 {
		t.Fatalf("a new profile: %+v", p)
	}
	if err := writeParts(data, parts{Creator: true, Agents: []string{"codex"}}); err != nil {
		t.Fatal(err)
	}
	if err := startParts(data, none); err != nil {
		t.Fatal(err)
	}
	if p := readParts(data); !p.Creator || len(p.Agents) != 1 {
		t.Fatalf("the next opening changed the choice: %+v", p)
	}
	for _, name := range []string{"token", "log.jsonl"} {
		old := appFolder(t, map[string]string{name: "kept"})
		if err := startParts(old, none); err != nil {
			t.Fatal(err)
		}
		if p := readParts(old); !p.Creator || len(p.Agents) != 2 {
			t.Fatalf("an earlier profile with its %s: %+v", name, p)
		}
	}
	// It keeps the drivers it ran, with their programs.
	found := appFolder(t, map[string]string{"token": "kept"})
	at := fullPath(t, "codex")
	if err := startParts(found, func(kind string) string {
		if kind == "codex" {
			return at
		}
		return ""
	}); err != nil {
		t.Fatal(err)
	}
	if p := readParts(found); !p.Creator || strings.Join(p.Agents, " ") != "codex" || p.Paths["codex"] != at {
		t.Fatalf("an earlier profile with a program found: %+v", p)
	}
	// The person's order stays; a driver named twice, or one ytre doesn't know, doesn't; nor does a path that isn't a full one.
	codex, other := fullPath(t, "codex"), fullPath(t, "other")
	if err := os.WriteFile(filepath.Join(data, partsFile), []byte(`{"agents":["codex","other","claude-code","codex"],"paths":{"codex":`+quoted(codex)+`,"claude-code":"claude","other":`+quoted(other)+`}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if p := readParts(data); strings.Join(p.Agents, " ") != "codex claude-code" || len(p.Paths) != 1 || p.Paths["codex"] != codex {
		t.Fatalf("kept: %+v", p)
	}
	for _, kept := range []string{"", "{", `{"creator":true,"agents":"codex"}`, `{"creator":false,"agents":["other"]}`} {
		if err := os.WriteFile(filepath.Join(data, partsFile), []byte(kept), 0o600); err != nil {
			t.Fatal(err)
		}
		if p := readParts(data); p.Creator || len(p.Agents) != 0 {
			t.Errorf("%q turned on %+v", kept, p)
		}
	}
}

// The person turns a part on and off, gives each driver's program, and puts
// one first. An app can't, and learns of no driver: only whether work can
// run.
func TestChooseParts(t *testing.T) {
	e := newShell(t)
	app := func() map[string]string { return e.as("demo", nil) }
	runtimes := func(headers map[string]string) string {
		_, b := e.do("GET", "/shell/runtimes", "", headers)
		return b
	}
	if _, b := e.do("GET", "/shell/apps", "", nil); !strings.Contains(b, `"parts":{"creator":true,"agents":["claude-code","codex"]}`) {
		t.Fatalf("the page isn't told: %s", b)
	}
	if _, b := e.do("GET", "/shell/apps", "", app()); strings.Contains(b, `"creator"`) || strings.Contains(b, `"agents"`) {
		t.Fatalf("an app is told: %s", b)
	}
	if res, _ := e.do("PUT", "/shell/parts", `{"creator":false}`, app()); res.StatusCode != 404 || !readParts(e.data).Creator {
		t.Fatalf("an app chose: %d", res.StatusCode)
	}
	if res, _ := e.do("GET", "/shell/runtimes", "", app()); res.StatusCode != 404 {
		t.Fatalf("an app read the drivers: %d", res.StatusCode)
	}
	codex := quoted(fullPath(t, "codex"))
	claude := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(claude, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{`{"agents":{"other":true}}`, `{"agents":["codex"]}`, `[]`, `{"paths":{"codex":"codex"}}`,
		`{"paths":{"other":` + quoted(fullPath(t, "other")) + `}}`, `{"paths":{"codex":` + quoted(fullPath(t, "co\ndex")) + `}}`, `{"first":"other"}`} {
		if res, _ := e.do("PUT", "/shell/parts", bad, nil); res.StatusCode != 400 {
			t.Errorf("%s: %d", bad, res.StatusCode)
		}
	}
	// Turned on without a program at its path, a driver gets the one found here, or stays off.
	if res, b := e.do("PUT", "/shell/parts", `{"agents":{"codex-cloud":true}}`, nil); res.StatusCode != 404 || !strings.Contains(b, "Codex wasn't found") || len(readParts(e.data).Agents) != 2 {
		t.Fatalf("no program: %d %s", res.StatusCode, b)
	}
	e.s.look = func(kind string) string {
		if kind == "claude-code" {
			return claude
		}
		return ""
	}
	// Each change leaves the rest as it was.
	for _, step := range []struct{ change, want string }{
		{`{"creator":false}`, `{"creator":false,"agents":["claude-code","codex"]}`},
		{`{"first":"codex"}`, `{"creator":false,"agents":["codex","claude-code"]}`},
		{`{"paths":{"codex":` + quoted(" "+fullPath(t, "codex")+" ") + `}}`, `{"creator":false,"agents":["codex","claude-code"],"paths":{"codex":` + codex + `}}`},
		{`{"agents":{"claude-code":false}}`, `{"creator":false,"agents":["codex"],"paths":{"codex":` + codex + `}}`},
		{`{"agents":{"claude-code":true}}`, `{"creator":false,"agents":["codex","claude-code"],"paths":{"claude-code":` + quoted(claude) + `,"codex":` + codex + `}}`},
		{`{"paths":{"codex":"","claude-code":""}}`, `{"creator":false,"agents":["codex","claude-code"]}`},
		{`{"agents":{"codex":false,"claude-code":false}}`, `{"creator":false,"agents":[]}`},
		{`{"first":"codex"}`, ``},
		{`{}`, `{"creator":false,"agents":[]}`},
	} {
		if step.want == "" {
			if res, _ := e.do("PUT", "/shell/parts", step.change, nil); res.StatusCode != 400 {
				t.Fatalf("%s: %d", step.change, res.StatusCode)
			}
			continue
		}
		if res, b := e.do("PUT", "/shell/parts", step.change, nil); res.StatusCode != 200 || strings.TrimSpace(b) != step.want {
			t.Fatalf("%s: %d %s", step.change, res.StatusCode, b)
		}
	}
	if b := runtimes(nil); strings.Count(b, `"runtime"`) != 4 || strings.Count(b, `"on":false`) != 4 || !strings.Contains(b, `"available":false`) {
		t.Fatalf("Settings doesn't show those that are off: %s", b)
	}
	if _, b := e.do("GET", "/shell/work", "", app()); strings.TrimSpace(b) != `{"available":false}` {
		t.Fatalf("work without a driver: %s", b)
	}
	program := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(program, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if res, b := e.do("PUT", "/shell/parts", `{"agents":{"claude-code":true},"paths":{"claude-code":`+quoted(program)+`}}`, nil); res.StatusCode != 200 {
		t.Fatalf("on again: %d %s", res.StatusCode, b)
	}
	if _, b := e.do("GET", "/shell/work", "", app()); strings.TrimSpace(b) != `{"available":true}` {
		t.Fatalf("work with a driver: %s", b)
	}
	if b := runtimes(nil); strings.Count(b, `"on":true`) != 1 || strings.Count(b, `"found":true`) != 1 || !strings.Contains(b, `"available":true`) {
		t.Fatalf("Settings: %s", b)
	}
}

// No agent is looked for, nor started, before the person turns one on.
func TestAgentsOff(t *testing.T) {
	e := newShell(t)
	if err := writeParts(e.data, parts{}); err != nil {
		t.Fatal(err)
	}
	// Even if a refusal regresses, this test must never start a real runtime.
	if err := os.WriteFile(filepath.Join(fakeDriver(t, e), "go"), []byte("unexpected\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e.s.driverServers = func(context.Context, drivers.Driver) []drivers.Server { t.Error("a driver was asked"); return nil }
	e.drive()
	app := e.as("demo", nil)
	if res, _ := e.do("POST", "/shell/work", `{"description":"test"}`, app); res.StatusCode != 503 {
		t.Fatalf("work: %d", res.StatusCode)
	}
	if _, b := e.do("GET", "/shell/connectors/found", "", nil); strings.TrimSpace(b) != `{"found":[]}` {
		t.Fatalf("found: %s", b)
	}
	for _, who := range []struct {
		app     string
		headers map[string]string
	}{{"demo", app}, {"shell", nil}} {
		for _, runtime := range drivers.Kinds() {
			res, b := e.do("POST", "/shell/turns", `{"app":"`+who.app+`","runtime":"`+runtime+`","prompt":"test"}`, who.headers)
			if res.StatusCode != 400 || !strings.Contains(b, drivers.ErrNoDriver.Error()) {
				t.Errorf("%s started %s: %d %s", who.app, runtime, res.StatusCode, b)
			}
		}
	}
	if len(e.s.turns.byID) != 0 {
		t.Fatal("a turn was kept")
	}
}

// An agent that works is let finish or stopped first: its work never goes on unseen.
func TestAgentOffWhileItWorks(t *testing.T) {
	e := newShell(t)
	working := &turn{ID: "turn-working", spec: turnSpec{App: "demo", driver: drivers.Driver{Kind: "codex"}}}
	e.s.turns.mu.Lock()
	e.s.turns.byID[working.ID] = working
	e.s.turns.mu.Unlock()
	if res, b := e.do("PUT", "/shell/parts", `{"creator":false,"agents":{"codex":false}}`, nil); res.StatusCode != 409 || !strings.Contains(b, "Codex is working") {
		t.Fatalf("off while it works: %d %s", res.StatusCode, b)
	}
	if p := readParts(e.data); !p.Creator || len(p.Agents) != 2 {
		t.Fatalf("a refused change was kept: %+v", p)
	}
	if res, _ := e.do("PUT", "/shell/parts", `{"agents":{"claude-code":false}}`, nil); res.StatusCode != 200 {
		t.Fatal("the other one can't be turned off")
	}
	e.s.turns.mu.Lock()
	working.mu.Lock()
	working.Ended = time.Now()
	working.mu.Unlock()
	e.s.turns.mu.Unlock()
	if res, _ := e.do("PUT", "/shell/parts", `{"agents":{"codex":false}}`, nil); res.StatusCode != 200 || len(readParts(e.data).Agents) != 0 {
		t.Fatal("it stays on after its work")
	}
}

// fullPath is a full path to a program on the system the test runs on: one
// on Unix isn't full on Windows, which needs a drive.
func fullPath(t *testing.T, name string) string {
	t.Helper()
	full, err := filepath.Abs(filepath.Join(string(filepath.Separator), "bin", name))
	if err != nil {
		t.Fatal(err)
	}
	return full
}

// quoted is s as a JSON string, as a Windows path needs its \ escaped.
func quoted(s string) string {
	b, _ := json.Marshal(s) // a string always marshals
	return string(b)
}
