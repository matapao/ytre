package drivers

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// A program is found where its installer or a package manager puts it, the
// newest Node's first, and nothing that isn't a program is taken for one.
func TestLook(t *testing.T) {
	home := t.TempDir()
	put := func(mode os.FileMode, parts ...string) string {
		t.Helper()
		p := filepath.Join(append([]string{home}, parts...)...)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, mode); err != nil {
			t.Fatal(err)
		}
		return p
	}
	expect := func(name, system, want string) {
		t.Helper()
		var own []string // the fixed folders of this computer are left out
		for _, f := range installFolders(home, system) {
			if rel, err := filepath.Rel(home, f); err == nil && filepath.IsLocal(rel) {
				own = append(own, f)
			}
		}
		if got := lookIn(name, system, own); got != want {
			t.Fatalf("%s on %s: %q, want %q", name, system, got, want)
		}
	}
	expect("codex", runtime.GOOS, "")
	if runtime.GOOS != "windows" {
		put(0o700, ".nvm", "versions", "node", "v9.1.0", "bin", "codex")
		newest := put(0o700, ".nvm", "versions", "node", "v26.13.1", "bin", "codex")
		expect("codex", "linux", newest)
		put(0o600, ".local", "bin", "codex") // not a program
		if err := os.MkdirAll(filepath.Join(home, ".volta", "bin", "codex"), 0o700); err != nil {
			t.Fatal(err)
		}
		expect("codex", "darwin", newest)
		expect("claude", "darwin", "")
		expect("claude", "darwin", put(0o700, ".local", "bin", "claude"))
	}
	put(0o600, "AppData", "Roaming", "npm", "codex") // npm's, for other shells
	expect("codex", "windows", put(0o600, "AppData", "Roaming", "npm", "codex.cmd"))
	if Look("other") != "" {
		t.Fatal("found a driver ytre doesn't know")
	}
}
