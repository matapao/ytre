package drivers

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// fakeDriver is a driver of kind whose program is a shell script, at a path in
// a folder of the test's own.
func fakeDriver(t *testing.T, kind, script string) Driver {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script to stand in for the driver")
	}
	p := filepath.Join(t.TempDir(), "program")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil { //nolint:gosec // executable test driver
		t.Fatal(err)
	}
	return Driver{Kind: kind, Program: p}
}

// Each driver's official command, as §5 sets it: ytre's MCP server with the
// turn's token outside the arguments, its tools allowed and waited for as long
// as a turn lasts, nothing read as settings or instructions from the folder,
// the permission tool, instructions, model and session, and for the person's
// own turns Claude Code's partial messages; nothing else. No argument has
// quotes or many lines, so any launcher passes them on unchanged.
func TestHeadlessArguments(t *testing.T) {
	files := t.TempDir()
	h := Headless{Driver: Driver{Kind: "claude-code"}, Dir: "/work", Instructions: []string{"Be brief.", "Say done."},
		Session: "s-1", Model: "m-1", MCPURL: "http://127.0.0.1:1/mcp", Token: "turn-token", PermissionTool: "mcp__webapps__permission"}
	args, err := h.args(files)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"-p", "--output-format", "stream-json", "--verbose", "--setting-sources", "user", "--mcp-config", filepath.Join(files, "mcp.json"),
		"--allowedTools", "mcp__webapps", "--disallowedTools", "Artifact,mcp__claude-artifacts", "--permission-prompt-tool", "mcp__webapps__permission",
		"--append-system-prompt-file", filepath.Join(files, "instructions.md"), "--model", "m-1", "--resume", "s-1"}
	if !slices.Equal(args, want) {
		t.Fatalf("claude: %q", args)
	}
	cfg, _ := os.ReadFile(filepath.Join(files, "mcp.json")) //nolint:gosec // the test's own temporary folder
	if string(cfg) != `{"mcpServers":{"webapps":{"headers":{"Authorization":"Bearer turn-token"},"timeout":10800000,"type":"http","url":"http://127.0.0.1:1/mcp"}}}` {
		t.Fatalf("mcp config: %s", cfg)
	}
	if fi, err := os.Stat(filepath.Join(files, "mcp.json")); err != nil || runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Fatalf("mcp config mode: %v %v", fi, err)
	}
	if text, _ := os.ReadFile(filepath.Join(files, "instructions.md")); string(text) != "Be brief.\n\nSay done." { //nolint:gosec // the test's own temporary folder
		t.Fatalf("instructions: %q", text)
	}
	h.OnProgress = func(map[string]any) {}
	if args, _ = h.args(files); !slices.Equal(args, slices.Insert(slices.Clone(want), 14, "--include-partial-messages")) {
		t.Fatalf("claude, the person's own turn: %q", args)
	}
	h.OnProgress = nil
	h.Edits = true
	if args, _ = h.args(files); !slices.Equal(args, slices.Insert(slices.Clone(want), 10, "Edit(./**)")) {
		t.Fatalf("claude, writing in its folder: %q", args)
	}
	h.Edits = false

	h.Driver.Kind = "codex"
	want = []string{"exec", "--json", "--skip-git-repo-check",
		"-c", "mcp_servers.webapps.url=http://127.0.0.1:1/mcp",
		"-c", "mcp_servers.webapps.bearer_token_env_var=YTRE_TURN_TOKEN",
		"-c", "mcp_servers.webapps.default_tools_approval_mode=approve",
		"-c", "mcp_servers.webapps.tool_timeout_sec=10800",
		"-c", "project_doc_max_bytes=0"}
	for _, edits := range []bool{false, true} {
		want := slices.Clone(want)
		switch {
		case runtime.GOOS == "windows": // as the person's own config says
		case edits:
			want = append(want, "-s", "workspace-write")
		default:
			want = append(want, "-s", "read-only")
		}
		want = append(want, "-m", "m-1", "resume", "s-1", "-")
		h.Edits = edits
		if args, _ = h.args(files); !slices.Equal(args, want) {
			t.Fatalf("codex, writing in its folder %v: %q", edits, args)
		}
	}
	h.Driver.Kind = "codex-cloud"
	args, _ = h.args(files)
	want = []string{"exec", "--cloud", "--json", "--skip-git-repo-check", "-m", "m-1", "resume", "s-1", "-"}
	if !slices.Equal(args, want) {
		t.Fatalf("codex-cloud: %q", args)
	}
	for _, a := range args {
		if strings.ContainsAny(a, "\"\n") {
			t.Fatalf("an argument with quotes or lines: %q", a)
		}
	}
}

// The turn's token never appears in a driver's argument list (§10): Codex
// finds it in its environment, Claude Code in the run's MCP config file, in
// ytre's data folder, gone when the run ends, and not in its environment,
// which every command it runs has. The driver inherits ytre's own environment.
func TestTokenNeverInArguments(t *testing.T) {
	const token = "fixture-turn-token"
	t.Setenv("SHELL_OWN_VALUE", "mine")
	t.Setenv(TokenVariable, "stale")
	for _, kind := range Kinds() {
		if Saved(kind) {
			continue // savedtask_test.go
		}
		t.Run(kind, func(t *testing.T) {
			out, files := t.TempDir(), t.TempDir()
			d := fakeDriver(t, kind, `printf '%s\n' "$@" > "`+out+`/args"
printf '%s' "$`+TokenVariable+`" > "`+out+`/token"
printf '%s' "$SHELL_OWN_VALUE" > "`+out+`/own"
prev=""
for a in "$@"; do
	if [ "$prev" = --mcp-config ]; then cp "$a" "`+out+`/mcp.json"; fi
	prev="$a"
done
cat > /dev/null
echo '{"type":"turn.completed"}'
echo '{"type":"result","subtype":"success","result":"Done"}'`)
			h := Headless{Driver: d, Dir: t.TempDir(), Files: files, Prompt: "Hello", MCPURL: "http://127.0.0.1:1/mcp", Token: token,
				Instructions: []string{"Be brief."}}
			if r := h.Run(t.Context()); !r.OK {
				t.Fatalf("%+v", r)
			}
			args, _ := os.ReadFile(filepath.Join(out, "args")) //nolint:gosec // the test's own temporary folder
			env, _ := os.ReadFile(filepath.Join(out, "token")) //nolint:gosec // the test's own temporary folder
			own, _ := os.ReadFile(filepath.Join(out, "own"))   //nolint:gosec // the test's own temporary folder
			if len(args) == 0 || strings.Contains(string(args), token) {
				t.Fatalf("the token is in the arguments: %q", args)
			}
			want := ""
			if kind == "codex" {
				want = token
			}
			if string(env) != want || string(own) != "mine" {
				t.Fatalf("environment: token %q, own %q", env, own)
			}
			if kind == "claude-code" {
				if cfg, _ := os.ReadFile(filepath.Join(out, "mcp.json")); !strings.Contains(string(cfg), "Bearer "+token) { //nolint:gosec // the test's own temporary folder
					t.Fatalf("mcp config: %s", cfg)
				}
			}
			if left, _ := os.ReadDir(files); len(left) != 0 {
				t.Fatalf("the run's files are still there: %v", left)
			}
		})
	}
}

func TestHeadlessInput(t *testing.T) {
	for _, tc := range []struct{ kind, session, want string }{
		{"codex", "", "Build locally.\n\nInstall it.\n\nMake an app."},
		{"codex", "old", "Build locally.\n\nInstall it.\n\nMake an app."},
		{"claude-code", "", "Make an app."},
		{"claude-code", "old", "Make an app."},
	} {
		h := Headless{Driver: Driver{Kind: tc.kind}, Session: tc.session, Instructions: []string{"Build locally.", "Install it."}, Prompt: "Make an app."}
		if got := h.input(); got != tc.want {
			t.Errorf("%s session=%q: %q", tc.kind, tc.session, got)
		}
	}
}

// A model or session is a plain id: one a driver would read as a flag, or
// cmd.exe as a command, is refused; and so is any argument cmd.exe would read
// when the driver is a .cmd.
func TestPlainArguments(t *testing.T) {
	claude, codex := Driver{Kind: "claude-code"}, Driver{Kind: "codex"}
	for _, bad := range []string{"--dangerously-skip-permissions", `x" & calc & "`, "a b", "%PATH%"} {
		if _, err := (Headless{Driver: claude, Session: bad}).args(t.TempDir()); err == nil {
			t.Fatalf("session %q passed", bad)
		}
		if _, err := (Headless{Driver: codex, Model: bad}).args(""); err == nil {
			t.Fatalf("model %q passed", bad)
		}
	}
	for _, good := range []string{"claude-opus-5-5", "opus[1m]", "gpt-5.5", "0199a5c2-7f3e-7b1a-9c1d-2e3f4a5b6c7d"} {
		if _, err := (Headless{Driver: codex, Model: good, Session: good}).args(""); err != nil {
			t.Fatalf("%q refused: %v", good, err)
		}
	}
	if _, err := Command(t.Context(), `C:\work`, `C:\npm\codex.cmd`, "exec", `a & b`); err == nil {
		t.Fatal("a .cmd given what cmd.exe reads")
	}
	if _, err := Command(t.Context(), `\\server\profiles\work`, `C:\npm\codex.cmd`, "exec"); err == nil {
		t.Fatal("a .cmd in a network folder")
	}
	if _, err := Command(t.Context(), `C:\work`, `C:\npm\codex.cmd`, "exec", "-c", "mcp_servers.webapps.url=http://127.0.0.1:1/mcp", "-"); err != nil {
		t.Fatalf("ytre's own arguments: %v", err)
	}
}
