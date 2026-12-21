package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"regexp"
	"strings"
	"testing"
)

// No kinds: no Go package outside internal/drivers names a driver by its
// kind or its maker in code, and no Go code reads a user agent: an AI chat's
// client is the name it gives itself in MCP, display text alone. In the
// pages, only systemHere and phoneScreen read one, to show what fits the
// screen. The stand-ins for a driver in the Windows package test name what
// they stand in for.
func TestNoKinds(t *testing.T) {
	driver := regexp.MustCompile(`(?i)claude|codex|anthropic|openai`)
	eachFile(t, func(repo fs.FS, file string) {
		src, err := fs.ReadFile(repo, file)
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case strings.HasSuffix(file, ".ts") && strings.HasPrefix(file, "ui/") && !strings.HasPrefix(file, "ui/tests/"):
			readers := strings.Count(string(src), "userAgent")
			if want := map[string]int{"ui/shell.ts": 2}[file]; readers != want ||
				file == "ui/shell.ts" && !regexp.MustCompile(`function systemHere\(\): string \{\n  const ua = navigator\.userAgent;`).Match(src) {
				t.Errorf("%s reads a user agent %d times", file, readers)
			}
			if file == "ui/shell.ts" && !strings.Contains(string(src), "const phoneScreen = /iPhone|iPod|Android.*Mobile/.test(navigator.userAgent)") {
				t.Errorf("%s reads a user agent outside systemHere and phoneScreen", file)
			}
		case path.Ext(file) != ".go" || strings.HasSuffix(file, "_test.go"):
		default:
			set := token.NewFileSet()
			tree, err := parser.ParseFile(set, file, src, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			named := !strings.HasPrefix(file, "internal/drivers/") && !strings.HasPrefix(file, "installers/msix/")
			ast.Inspect(tree, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.BasicLit:
					if n.Kind == token.STRING && named && driver.MatchString(n.Value) {
						t.Errorf("%s names a driver: %s", set.Position(n.Pos()), n.Value)
					}
				case *ast.Ident:
					if named && driver.MatchString(n.Name) {
						t.Errorf("%s names a driver: %s", set.Position(n.Pos()), n.Name)
					}
				case *ast.CallExpr:
					sel, ok := n.Fun.(*ast.SelectorExpr)
					if !ok {
						break
					}
					arg := ""
					if len(n.Args) > 0 {
						if lit, ok := n.Args[0].(*ast.BasicLit); ok {
							arg = strings.ToLower(strings.Trim(lit.Value, "\"`"))
						}
					}
					if sel.Sel.Name == "UserAgent" || (sel.Sel.Name == "Get" || sel.Sel.Name == "Values") && arg == "user-agent" {
						t.Errorf("%s reads a user agent", set.Position(n.Pos()))
					}
				}
				return true
			})
		}
	})
}
