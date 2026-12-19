package agentruntimes

import (
	"fmt"
	"strings"

	"github.com/matapao/ytre/internal/textutil"
)

// Started is what a runtime reports of itself as it starts. Codex reports only
// its session.
type Started struct {
	Version string
	Mode    string // its permission mode
	Servers []string
	Tools   []string
}

// start reads one event for Claude Code's report of how it started, tells
// OnStart, and says how an app's turn differs from what was asked for, or "".
// Its report comes before the model's first answer, so before any tool runs.
func (h Headless) start(ev map[string]any, begun *bool) string {
	if h.Runtime == "codex" {
		return ""
	}
	if str(ev, "type") != "system" || str(ev, "subtype") != "init" {
		answers := str(ev, "type") == "assistant" && ev["error"] == nil || str(ev, "type") == "result" && ev["is_error"] != true
		if !h.Own && !*begun && answers {
			return "it gave no report"
		}
		return ""
	}
	*begun = true
	st := Started{Version: str(ev, "claude_code_version"), Mode: str(ev, "permissionMode")}
	differs := ""
	not := func(format string, args ...any) {
		if differs == "" {
			differs = fmt.Sprintf(format, args...)
		}
	}
	if st.Mode != "default" {
		not("its permission mode is %s", reported(st.Mode))
	}
	reached := false
	servers, _ := ev["mcp_servers"].([]any)
	for _, s := range servers {
		server, _ := s.(map[string]any)
		name, status := str(server, "name"), str(server, "status")
		st.Servers = append(st.Servers, name)
		if name != "webapps" {
			not("it has the MCP server %s", reported(name))
		}
		reached = reached || name == "webapps" && (status == "connected" || status == "pending")
	}
	if !reached {
		not("it has no connection to the shell's tools")
	}
	tools, _ := ev["tools"].([]any)
	for _, t := range tools {
		tool, _ := t.(string)
		st.Tools = append(st.Tools, tool)
		if !strings.HasPrefix(tool, "mcp__webapps__") && (h.DataOnly || strings.HasPrefix(tool, "mcp__")) {
			not("it has the tool %s", reported(tool))
		}
	}
	if h.Own {
		differs = "" // the person's own setup
	}
	if differs == "" && h.OnStart != nil {
		h.OnStart(st)
	}
	return differs
}

// reported is a name from a runtime's report, as an error may say it.
func reported(name string) string {
	return fmt.Sprintf("%q", textutil.Clip(textutil.FirstLine(name), 60))
}
