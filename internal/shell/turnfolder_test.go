package shell

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The folder's tools reach that folder's plain files, and the turn's own answers.
func TestFolderTools(t *testing.T) {
	dir, answers, outside := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "secret")
	for p, text := range map[string]string{filepath.Join(dir, "a.txt"): "æ" + strings.Repeat("b", maxFolderText), filepath.Join(dir, ".hidden"): "no",
		filepath.Join(dir, "p.png"): "\x89PNG\r\n\x1a\n\xff", filepath.Join(dir, "b.bin"): "\xff\xfe\x00", filepath.Join(answers, "x.json"): "{}", outside: "no"} {
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	linked := os.Symlink(outside, filepath.Join(dir, "link")) == nil
	if err := os.Mkdir(filepath.Join(dir, ".claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	_ = os.Symlink(".claude", filepath.Join(dir, "notes"))
	srv := mcp.NewServer(&mcp.Implementation{Name: "test"}, nil)
	addFolderTools(srv, &turn{dir: dir, answers: answers})
	here, there := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(t.Context(), there, nil); err != nil {
		t.Fatal(err)
	}
	c, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(t.Context(), here, nil)
	if err != nil {
		t.Fatal(err)
	}
	call := func(name string, args map[string]any) *mcp.CallToolResult {
		res, err := c.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	if list := textOf(call("folder_list", map[string]any{})); strings.Contains(list, "hidden") || strings.Contains(list, "link") || strings.Count(list, "\n") != 2 {
		t.Errorf("the list: %s", list)
	}
	bad := []string{"", ".", "../secret", outside, ".hidden", "none", "b.bin", filepath.Join(answers, "none")}
	if linked {
		bad = append(bad, "link")
	}
	for _, p := range bad {
		if res := call("folder_read", map[string]any{"path": p}); !res.IsError {
			t.Errorf("read %q: %s", p, textOf(res))
		}
	}
	unwritable := []string{"", ".", "../out", outside, ".claude/x", "a/.b", `a\b`, "c:x", "link/x", filepath.Join(answers, "x.json")}
	if linked {
		unwritable = append(unwritable, "notes/x", "notes/deep/x")
	}
	for _, p := range unwritable {
		if res := call("folder_write", map[string]any{"path": p, "text": "x"}); !res.IsError {
			t.Errorf("wrote %q", p)
		}
	}
	long := textOf(call("folder_read", map[string]any{"path": "a.txt"}))
	if !strings.HasPrefix(long, "æbb") || !strings.HasSuffix(long, fmt.Sprintf("Read on from offset %d.]", maxFolderText)) {
		t.Errorf("a long file: %s", long[len(long)-80:])
	}
	if rest := textOf(call("folder_read", map[string]any{"path": "a.txt", "offset": maxFolderText})); rest != "bb" {
		t.Errorf("the rest: %d bytes", len(rest))
	}
	if _, ok := call("folder_read", map[string]any{"path": "p.png"}).Content[0].(*mcp.ImageContent); !ok {
		t.Error("a picture isn't shown")
	}
	if got := textOf(call("folder_read", map[string]any{"path": filepath.Join(answers, "x.json")})); got != "{}" {
		t.Errorf("an answer: %s", got)
	}
	if res := call("folder_write", map[string]any{"path": "b.bin", "base64": "/w=="}); res.IsError {
		t.Errorf("binary: %s", textOf(res))
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "b.bin")); string(b) != "\xff" { //nolint:gosec // the test's own folder
		t.Errorf("binary: %q", b)
	}
}
