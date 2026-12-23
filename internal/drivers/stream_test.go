package drivers

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestPrivateRuntimeDiagnostics(t *testing.T) {
	probe := fakeDriver(t, "codex", "echo fixture-out\necho fixture-err >&2\nexit 1")
	if out, err := runQuiet(t.Context(), probe.Program); out != "" || err == nil || strings.Contains(err.Error(), "fixture-") {
		t.Fatal("failed probe exposed diagnostics")
	}
	for _, tc := range []struct{ kind, script, said string }{
		{"codex", `echo fixture-stderr >&2; exit 1`, "fixture-stderr"},
		{"claude-code", `head -c 9000 /dev/zero | tr '\0' x >&2; echo; echo ' fixture-stderr' >&2`, "x fixture-stderr"},
		{"codex", `echo '{"type":"item.started","item":{"type":"command_execution","command":"fixture-command"}}'
echo '{"type":"turn.failed","error":{"message":"fixture-error"}}'`, ""},
		{"codex", `echo '{"type":"error","message":"fixture-error"}'`, ""},
		{"claude-code", `echo '{"type":"result","is_error":true,"result":"fixture-error"}'`, ""},
		{"claude-code", `echo '{"type":"assistant","error":"bad","message":{"content":[{"type":"text","text":"fixture-error"}]}}'`, ""},
	} {
		var activity string
		h := Headless{Driver: fakeDriver(t, tc.kind, tc.script), Dir: t.TempDir(), Files: t.TempDir(), OnActivity: func(s string) { activity += s }}
		r := h.Run(t.Context())
		if r.OK || r.Err == "" || strings.Contains(activity+r.Text+r.Err, "fixture-") {
			t.Fatalf("driver diagnostic escaped: %q, %+v", activity, r)
		}
		if !strings.HasSuffix(r.Said, tc.said) || tc.said == "" && r.Said != "" || len(r.Said) > 4096 {
			t.Fatalf("for the person alone: %+v", r)
		}
	}
	// Why one can't start may tell which one it is.
	gone := Headless{Driver: Driver{Kind: "codex", Program: filepath.Join(t.TempDir(), "codex")}, Dir: t.TempDir(), Files: t.TempDir()}
	if r := gone.Run(t.Context()); r.OK || !r.Private || !strings.HasPrefix(r.Err, "The driver can't start: ") {
		t.Fatalf("for the person alone: %+v", r)
	}
}

func TestSetupExplainsAuthentication(t *testing.T) {
	for _, rt := range runtimes {
		got := rt.mcpSetup("http://127.0.0.1:4721/mcp?token=fixture-value")
		if !strings.Contains(got, "http://127.0.0.1:4721/mcp") || !strings.Contains(got, "Bearer") ||
			!strings.Contains(got, "mcp-tokens") || strings.Contains(got, "fixture-value") {
			t.Fatal(got)
		}
	}
}

// A run ends well only on its completion event and a good exit. An app
// never learns which driver answered: no ending names it.
func TestRuntimeCompletion(t *testing.T) {
	const success = `echo '{"type":"turn.completed"}'`
	for _, test := range []struct{ name, script, wantErr string }{
		{"complete", success, ""},
		{"empty", "exit 0", "without completing"},
		{"incomplete", `echo '{"type":"turn.com'`, "invalid event"},
		{"interrupted", success + "\necho '{'", "invalid event"},
		{"oversized", `while :; do printf '0123456789'; done`, "incomplete"},
		{"failed", success + "\nexit 2", "exit status 2"},
		{"too old", `echo "error: unknown option '--setting-sources'" >&2; exit 1`, "too old"},
		{"too old too", `echo "error: unexpected argument '--skip-git-repo-check' found" >&2; exit 2`, "too old"},
		{"conflict", success + "\n" + `echo '{"type":"turn.failed"}'`, "turn failed"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := (Headless{Driver: fakeDriver(t, "codex", test.script), Dir: t.TempDir(), Files: t.TempDir()}).run(t.Context(), 128)
			if got.OK != (test.wantErr == "") || !strings.Contains(got.Err, test.wantErr) || strings.Contains(got.Err, "Codex") {
				t.Fatalf("%+v", got)
			}
		})
	}
	if got := (Headless{Driver: Driver{Kind: "codex", Program: "codex"}, Files: t.TempDir()}).Run(t.Context()); got.OK || !strings.Contains(got.Err, "full path") {
		t.Fatalf("ran a program by name: %+v", got)
	}
}

// An app hears which of its turn's own tools is used, and of others the same
// from every driver, never the name of a server the person connected there.
func TestActivityNamesTools(t *testing.T) {
	claude := func(tool string) map[string]any {
		return map[string]any{"type": "assistant", "message": map[string]any{"content": []any{
			map[string]any{"type": "tool_use", "id": "t", "name": tool, "input": map[string]any{}}}}}
	}
	codex := func(item map[string]any) map[string]any {
		return map[string]any{"type": "item.started", "item": item}
	}
	for _, tc := range []struct {
		kind, want string
		ev         map[string]any
	}{
		{"claude-code", "Using note_added", claude("mcp__webapps__note_added")},
		{"codex", "Using note_added", codex(map[string]any{"type": "mcp_tool_call", "server": "webapps", "tool": "note_added"})},
		{"claude-code", "Running a command", claude("Bash")},
		{"codex", "Running a command", codex(map[string]any{"type": "command_execution", "command": "ls"})},
		{"claude-code", "Using a tool", claude("mcp__example_mail__send")},
		{"codex", "Using a tool", codex(map[string]any{"type": "mcp_tool_call", "server": "example_mail", "tool": "send"})},
		{"claude-code", "Using a tool", claude("Read")},
	} {
		var said []string
		h := Headless{Driver: Driver{Kind: tc.kind}, OnActivity: func(s string) { said = append(said, s) }}
		var end Result
		var last string
		h.readEvent(tc.ev, &end, &last)
		if len(said) != 1 || said[0] != tc.want {
			t.Errorf("%s: activity %q, not %q", tc.kind, said, tc.want)
		}
	}
}

func TestCodexDirectivesLeftOut(t *testing.T) {
	for said, want := range map[string]string{
		"::browser-complete{title=\"Checked\"}":                  "",
		"Ready.\n::browser-complete{title=\"Checked\"}\nUse it.": "Ready.\nUse it.",
		"Use std::vector{1}.":                                    "Use std::vector{1}.",
		"```\n::video{src=\"a.mp4\"}\n```":                       "```\n::video{src=\"a.mp4\"}\n```",
		"a::b{c}":                                                "a::b{c}",
	} {
		if got := withoutDirectives(said); got != want {
			t.Errorf("%q: %q, want %q", said, got, want)
		}
	}
}
