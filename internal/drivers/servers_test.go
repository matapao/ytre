package drivers

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// What a driver reaches, read from its own config: an address with what it
// sends, a program it starts or an SSE server marked as such, and nothing
// when its config is missing, unreadable or of no kind ytre knows.
func TestServers(t *testing.T) {
	file := filepath.Join(t.TempDir(), "settings.json")
	b, _ := json.Marshal(map[string]any{
		"mcpServers": map[string]any{
			"fake":  map[string]any{"type": "http", "url": "https://fake.example.test/mcp", "headers": map[string]string{"X-Key": "fixture"}},
			"local": map[string]any{"type": "stdio", "command": "some-server"},
			"old":   map[string]any{"type": "sse", "url": "https://old.example.test/sse"},
		},
		"projects": map[string]any{"/work/site": map[string]any{"mcpServers": map[string]any{
			"plain": map[string]any{"type": "http", "url": "https://plain.example.test/mcp"},
		}}},
	})
	if err := os.WriteFile(file, b, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FIXTURE_TOKEN", "fixture-token")
	t.Setenv("FIXTURE_HEADER", "fixture-header")
	list, _ := json.Marshal([]map[string]any{
		{"name": "books", "transport": map[string]any{"type": "streamable_http", "url": "https://books.example.test/mcp",
			"http_headers": map[string]string{"X-Key": "fixture"}, "env_http_headers": map[string]string{"X-Env": "FIXTURE_HEADER", "X-Unset": "FIXTURE_UNSET"},
			"bearer_token_env_var": "FIXTURE_TOKEN"}},
		{"name": "files", "transport": map[string]any{"type": "stdio", "command": "files-server"}},
	})
	var program string
	st := setups{
		claudeFile: func() string { return file },
		codexList: func(_ context.Context, p string) ([]byte, error) {
			program = p
			return list, nil
		},
	}
	got := map[string]Server{}
	for _, kind := range Kinds() {
		for _, f := range st.servers(t.Context(), Driver{Kind: kind, Program: "/fixture/" + kind}) {
			if f.Kind != kind {
				t.Fatalf("%+v", f)
			}
			got[kind+"/"+f.Name] = f
		}
	}
	want := map[string]Server{
		"claude-code/fake":  {URL: "https://fake.example.test/mcp", Headers: map[string]string{"X-Key": "fixture"}},
		"claude-code/local": {Why: "command"},
		"claude-code/old":   {URL: "https://old.example.test/sse", Why: "sse"},
		"claude-code/plain": {URL: "https://plain.example.test/mcp", Where: "/work/site"},
		"codex/books": {URL: "https://books.example.test/mcp", Headers: map[string]string{
			"X-Key": "fixture", "X-Env": "fixture-header", "Authorization": "Bearer fixture-token"}},
		"codex/files": {Why: "command"},
	}
	if len(got) != len(want) || program != "/fixture/codex" {
		t.Fatalf("%d servers, from %q", len(got), program)
	}
	for k, w := range want {
		g := got[k]
		if g.URL != w.URL || g.Why != w.Why || g.Where != w.Where || len(g.Headers) != len(w.Headers) {
			t.Fatalf("%s: %+v", k, g)
		}
		for h, v := range w.Headers {
			if g.Headers[h] != v {
				t.Fatalf("%s: %+v", k, g)
			}
		}
	}

	none := setups{
		claudeFile: func() string { return filepath.Join(t.TempDir(), "missing.json") },
		codexList:  func(context.Context, string) ([]byte, error) { return nil, errors.New("fixture") },
	}
	broken := setups{
		claudeFile: func() string { return file + ".broken" },
		codexList:  func(context.Context, string) ([]byte, error) { return []byte("not json"), nil },
	}
	if err := os.WriteFile(file+".broken", []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, s := range []setups{none, broken} {
		for _, kind := range append(Kinds(), "other") {
			if got := s.servers(t.Context(), Driver{Kind: kind}); got != nil {
				t.Fatalf("%s: %+v", kind, got)
			}
		}
	}
	if got := st.servers(t.Context(), Driver{Kind: "other"}); got != nil {
		t.Fatalf("a kind ytre doesn't know: %+v", got)
	}
}
