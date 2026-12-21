package drivers

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
)

// Server is an MCP server a driver reaches, as the person's own config for
// it keeps it.
type Server struct {
	Kind  string // the driver's
	Name  string // as the driver names it
	Where string // the folder it is for, when not for every folder
	URL   string // none for a program the driver starts
	Why   string // why the shell can't call it: command (a program the driver starts) or sse; none when it may
	// Headers: what the driver sends it, keys too.
	Headers map[string]string
}

// Servers is what the driver d reaches, read from its config without
// starting anything but the driver's own list command: none when it isn't
// there, can't say, or is of no kind ytre knows.
func Servers(ctx context.Context, d Driver) []Server { return setup.servers(ctx, d) }

// SettingNames are the files and folders a driver reads in the folder it
// works in.
func SettingNames() []string { return []string{".claude", ".codex", ".agents", ".mcp.json"} }

// setups is where the drivers keep their MCP servers.
type setups struct {
	claudeFile func() string                                             // Claude Code's settings file
	codexList  func(ctx context.Context, program string) ([]byte, error) // `codex mcp list --json`, run from its path in Settings
}

var setup = setups{
	claudeFile: func() string {
		if dir := os.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
			return filepath.Join(dir, ".claude.json")
		}
		home, _ := os.UserHomeDir()
		return filepath.Join(home, ".claude.json")
	},
	codexList: func(ctx context.Context, program string) ([]byte, error) {
		if err := Usable(program); err != nil {
			return nil, err
		}
		out, err := runQuiet(ctx, program, "mcp", "list", "--json")
		return []byte(out), err
	},
}

// claudeServer is one of Claude Code's MCP servers, as its settings keep it.
type claudeServer struct {
	Type    string            `json:"type"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers"`
	Command string            `json:"command"`
}

// codexServer is one of Codex's MCP servers, as it lists them.
type codexServer struct {
	Name      string `json:"name"`
	Transport struct {
		Type       string            `json:"type"`
		URL        string            `json:"url"`
		Headers    map[string]string `json:"http_headers"`
		BearerEnv  string            `json:"bearer_token_env_var"`
		EnvHeaders map[string]string `json:"env_http_headers"`
		Command    string            `json:"command"`
	} `json:"transport"`
}

func (st setups) servers(ctx context.Context, d Driver) []Server {
	var out []Server
	switch d.Kind {
	case "claude-code":
		b, err := os.ReadFile(st.claudeFile())
		var cfg struct {
			MCPServers map[string]claudeServer `json:"mcpServers"`
			Projects   map[string]struct {
				MCPServers map[string]claudeServer `json:"mcpServers"`
			} `json:"projects"`
		}
		if err != nil || json.Unmarshal(b, &cfg) != nil {
			return nil
		}
		add := func(where string, servers map[string]claudeServer) {
			for name, c := range servers {
				f := Server{Kind: d.Kind, Name: name, Where: where, URL: c.URL, Headers: c.Headers}
				switch {
				case c.Command != "" || c.Type == "stdio":
					f.URL, f.Why = "", "command"
				case c.Type == "sse":
					f.Why = "sse"
				}
				out = append(out, f)
			}
		}
		add("", cfg.MCPServers)
		for where, p := range cfg.Projects {
			add(where, p.MCPServers)
		}
	case "codex":
		var list []codexServer
		b, err := st.codexList(ctx, d.Program)
		if err != nil || json.Unmarshal(b, &list) != nil {
			return nil
		}
		for _, c := range list {
			t := c.Transport
			f := Server{Kind: d.Kind, Name: c.Name, URL: t.URL, Headers: map[string]string{}}
			maps.Copy(f.Headers, t.Headers)
			for k, env := range t.EnvHeaders {
				if v := os.Getenv(env); v != "" {
					f.Headers[k] = v
				}
			}
			if v := os.Getenv(t.BearerEnv); t.BearerEnv != "" && v != "" {
				f.Headers["Authorization"] = "Bearer " + v
			}
			if t.Command != "" || t.Type == "stdio" {
				f.URL, f.Why = "", "command"
			}
			out = append(out, f)
		}
	}
	return out
}
