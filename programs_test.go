package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"strings"
	"testing"
)

// The programs ytre starts are few, and each is in one place: a driver's
// turn, at one call site of internal/drivers; on a computer that runs the
// shell and nothing else, NetworkManager and systemd as its setup page asks
// (internal/network, internal/shell/place.go); and the launcher in
// installers, which starts the shell, its window and the default browser.
func TestStartsFewPrograms(t *testing.T) {
	allowed := func(file string) bool {
		return strings.HasPrefix(file, "internal/drivers/") || strings.HasPrefix(file, "internal/network/") ||
			file == "internal/shell/place.go" || strings.HasPrefix(file, "installers/")
	}
	starts := map[string][]string{"os": {"StartProcess"}, "syscall": {"Exec", "ForkExec", "StartProcess"}, "golang.org/x/sys/unix": {"Exec", "Fork"}}
	commands := 0 // in internal/drivers
	eachFile(t, func(repo fs.FS, file string) {
		if !strings.HasSuffix(file, ".go") || strings.HasSuffix(file, "_test.go") {
			return
		}
		src, err := fs.ReadFile(repo, file)
		if err != nil {
			t.Fatal(err)
		}
		set := token.NewFileSet()
		tree, err := parser.ParseFile(set, file, src, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		from := map[string]string{}
		for _, i := range tree.Imports {
			p := strings.Trim(i.Path.Value, `"`)
			name := path.Base(p)
			if i.Name != nil {
				name = i.Name.Name
			}
			from[name] = p
			if p == "os/exec" && !allowed(file) {
				t.Errorf("%s imports os/exec", file)
			}
		}
		ast.Inspect(tree, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg, ok := sel.X.(*ast.Ident)
			if !ok {
				return true
			}
			for _, name := range starts[from[pkg.Name]] {
				if sel.Sel.Name == name && !strings.HasPrefix(file, "installers/") {
					t.Errorf("%s: %s.%s starts a program", set.Position(sel.Pos()), pkg.Name, name)
				}
			}
			if from[pkg.Name] == "os/exec" && strings.HasPrefix(sel.Sel.Name, "Command") && strings.HasPrefix(file, "internal/drivers/") {
				commands++
			}
			return true
		})
	})
	if commands != 1 {
		t.Errorf("internal/drivers starts a program at %d places, not one", commands)
	}
}
