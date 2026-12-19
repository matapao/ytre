package agentruntimes

import (
	"encoding/json"
	"strings"
	"testing"
)

// An app's turn goes on only when Claude Code reports that it started as asked:
// its own permission checks on, the shell's MCP server alone and reached, and,
// without built-in tools, the shell's tools alone.
func TestStartedAsAsked(t *testing.T) {
	const asked = `{"type":"system","subtype":"init","claude_code_version":"2.1.353","permissionMode":"default",` +
		`"mcp_servers":[{"name":"webapps","status":"connected"}],"tools":["Bash","Read","mcp__webapps__hello"]}`
	event := func(line string) map[string]any {
		t.Helper()
		var ev map[string]any
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			t.Fatal(err)
		}
		return ev
	}
	for _, tc := range []struct {
		what     string
		h        Headless
		old, new string
		want     string // in how it differs, or "" when it goes on
	}{
		{"as asked", Headless{}, "", "", ""},
		{"still connecting", Headless{}, `"connected"`, `"pending"`, ""},
		{"the person's mode", Headless{}, `"default"`, `"bypassPermissions"`, `"bypassPermissions"`},
		{"no mode", Headless{}, `"permissionMode":"default",`, ``, "permission mode"},
		{"another server", Headless{}, `[{"name"`, `[{"name":"mail","status":"connected"},{"name"`, `MCP server "mail"`},
		{"another server's tool", Headless{}, `["Bash"`, `["mcp__mail__send"`, `"mcp__mail__send"`},
		{"no shell's tools", Headless{}, `"connected"`, `"failed"`, "no connection"},
		{"a built-in tool", Headless{DataOnly: true}, "", "", `"Bash"`},
		{"the shell's tools alone", Headless{DataOnly: true}, `"Bash","Read",`, ``, ""},
		{"the person's own setup", Headless{Own: true}, `"default"`, `"acceptEdits"`, ""},
	} {
		line := strings.Replace(asked, tc.old, tc.new, 1)
		if tc.old != "" && line == asked {
			t.Fatalf("%s: nothing changed", tc.what)
		}
		var begun bool
		var told Started
		tc.h.Runtime, tc.h.OnStart = "claude-code", func(s Started) { told = s }
		got := tc.h.start(event(line), &begun)
		if tc.want == "" && got != "" || !strings.Contains(got, tc.want) {
			t.Errorf("%s: %q", tc.what, got)
		}
		if !begun || (told.Version == "2.1.353") != (got == "") {
			t.Errorf("%s: begun %v, told %+v", tc.what, begun, told)
		}
	}
	// An answer without a report first is refused; an error before it is the runtime's own.
	for line, want := range map[string]string{
		`{"type":"assistant","message":{"content":[]}}`: "it gave no report",
		`{"type":"result","subtype":"success"}`:         "it gave no report",
		`{"type":"assistant","error":"bad"}`:            "",
		`{"type":"result","is_error":true}`:             "",
		`{"type":"system","subtype":"status"}`:          "",
	} {
		var begun bool
		if got := (Headless{Runtime: "claude-code"}).start(event(line), &begun); got != want {
			t.Errorf("%s: %q", line, got)
		}
		if got := (Headless{Runtime: "claude-code", Own: true}).start(event(line), &begun); got != "" {
			t.Errorf("own %s: %q", line, got)
		}
	}
}
