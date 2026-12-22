package drivers

import (
	"cmp"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

// Look is the program of a driver of kind on this computer, or "": the first
// that is there in the folders its installers and the package managers use,
// then in those on PATH. It starts nothing. The shell asks when the person
// turns on a driver without a program at its path, and shows what it chose.
func Look(kind string) string {
	name := map[string]string{"claude-code": "claude", "codex": "codex"}[ProgramOf(kind)]
	home, err := os.UserHomeDir()
	if name == "" || err != nil {
		return ""
	}
	return lookIn(name, runtime.GOOS, append(installFolders(home, runtime.GOOS), filepath.SplitList(os.Getenv("PATH"))...))
}

// lookIn is the first program of that name in folders.
func lookIn(name, system string, folders []string) string {
	names := []string{name}
	if system == "windows" {
		names = []string{name + ".exe", name + ".cmd"} // npm's .cmd has a file without an extension beside it, for other shells
	}
	for _, folder := range folders {
		for _, n := range names {
			p := filepath.Join(folder, n)
			fi, err := os.Stat(p) //nolint:gosec // G703: the person's own PATH names the folders, as in their shell
			if err == nil && filepath.IsAbs(p) && fi.Mode().IsRegular() && (system == "windows" || fi.Mode().Perm()&0o111 != 0) {
				return p
			}
		}
	}
	return ""
}

// installFolders are where a person's programs are put, their own first.
func installFolders(home, system string) []string {
	in := func(parts ...string) string { return filepath.Join(append([]string{home}, parts...)...) }
	if system == "windows" {
		return []string{in(".local", "bin"), in("AppData", "Local", "Microsoft", "WinGet", "Links"), in("AppData", "Roaming", "npm")}
	}
	folders := []string{in(".local", "bin"), "/opt/homebrew/bin", "/usr/local/bin", "/home/linuxbrew/.linuxbrew/bin",
		in(".npm-global", "bin"), in(".volta", "bin"), in(".bun", "bin"), in("Library", "pnpm"), in(".local", "share", "pnpm")}
	// nvm keeps a folder for each Node, the newest first here.
	nodes, _ := filepath.Glob(in(".nvm", "versions", "node", "v*", "bin"))
	slices.SortFunc(nodes, func(a, b string) int {
		return cmp.Or(slices.Compare(nodeVersion(b), nodeVersion(a)), cmp.Compare(b, a))
	})
	return append(folders, nodes...)
}

// nodeVersion is the numbers in the name of the folder above bin: v26.13.1.
func nodeVersion(bin string) []int {
	var out []int
	for part := range strings.SplitSeq(strings.TrimPrefix(filepath.Base(filepath.Dir(bin)), "v"), ".") {
		n, _ := strconv.Atoi(part)
		out = append(out, n)
	}
	return out
}
