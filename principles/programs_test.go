package principles_test

import (
	"go/ast"
	"slices"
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
	eachSource(t, func(s source) {
		for _, i := range s.tree.Imports {
			if i.Path.Value == `"os/exec"` && !allowed(s.file) {
				t.Errorf("%s imports os/exec", s.file)
			}
		}
		ast.Inspect(s.tree, func(n ast.Node) bool {
			pkg, name := s.of(n)
			if slices.Contains(starts[pkg], name) && !strings.HasPrefix(s.file, "installers/") {
				t.Errorf("%s: %s.%s starts a program", s.at(n), pkg, name)
			}
			if pkg == "os/exec" && strings.HasPrefix(name, "Command") && strings.HasPrefix(s.file, "internal/drivers/") {
				commands++
			}
			return true
		})
	})
	if commands != 1 {
		t.Errorf("internal/drivers starts a program at %d places, not one", commands)
	}
}
