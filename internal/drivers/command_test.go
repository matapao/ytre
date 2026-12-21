package drivers

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// A runtime starts what is beside it by its name, as one npm installed
// starts node, though this program's PATH has nothing of the person's.
func TestRuntimeFindsWhatIsBesideIt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a script that names its interpreter is a Unix runtime")
	}
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o700); err != nil { //nolint:gosec // G306: a script this test runs
			t.Fatal(err)
		}
	}
	write("fixture-node", "#!/bin/sh\necho beside\n")
	write("fixture-runtime", "#!/usr/bin/env fixture-node\n")
	t.Setenv("PATH", t.TempDir())
	cmd, err := Command(t.Context(), "", filepath.Join(dir, "fixture-runtime"))
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	cmd.Stdout = &out
	if err := Run(cmd); err != nil || out.String() != "beside\n" {
		t.Fatalf("%v %q", err, out.String())
	}
}

// The program's folder comes first on PATH, whatever PATH was, and once.
func TestOnPath(t *testing.T) {
	sep := string(os.PathListSeparator)
	for _, c := range []struct {
		env  []string
		want string
	}{
		{[]string{"HOME=/h", "PATH=/a" + sep + "/b"}, "PATH=/p" + sep + "/a" + sep + "/b"},
		{[]string{"HOME=/h"}, "PATH=/p"},
		{[]string{"PATH=", "HOME=/h"}, "PATH=/p"},
	} {
		got := onPath(c.env, "/p")
		if !slices.Contains(got, "HOME=/h") || got[len(got)-1] != c.want ||
			slices.ContainsFunc(got[:len(got)-1], func(l string) bool { return strings.HasPrefix(l, "PATH=") }) {
			t.Errorf("%q: %q", c.env, got)
		}
	}
}
