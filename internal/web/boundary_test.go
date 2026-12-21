package web

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Routing (graph), grants, approvals and the MCP server (gates), the
// envelopes of rooms, operations and state (rooms, operations, stream),
// resources and the drivers import nothing, at any depth, that serves a
// browser. Every file counts, whatever system it builds for.
func TestNoBrowserBelow(t *testing.T) {
	const module = "github.com/matapao/ytre/"
	browser := []string{"internal/web", "internal/pagehost", "internal/channel", "internal/pairpage"}
	root := filepath.Join("..", "..")
	imports := func(dir string) []string {
		entries, err := os.ReadDir(filepath.Join(root, dir))
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, e := range entries {
			name := e.Name()
			if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(root, dir, name), nil, parser.ImportsOnly)
			if err != nil {
				t.Fatal(err)
			}
			for _, spec := range f.Imports {
				p, _ := strconv.Unquote(spec.Path.Value)
				if rest, ok := strings.CutPrefix(p, module); ok {
					out = append(out, rest)
				}
			}
		}
		return out
	}
	for _, start := range []string{"internal/gates", "internal/graph", "internal/operations", "internal/resources",
		"internal/rooms", "internal/stream", "internal/drivers"} {
		seen := map[string]bool{}
		var walk func(dir string, via []string)
		walk = func(dir string, via []string) {
			if seen[dir] {
				return
			}
			seen[dir] = true
			if slices.Contains(browser, dir) {
				t.Errorf("%s reaches a browser: %s", start, strings.Join(append(via, dir), " → "))
				return
			}
			for _, p := range imports(dir) {
				walk(p, append(slices.Clone(via), dir))
			}
		}
		walk(start, nil)
	}
}
