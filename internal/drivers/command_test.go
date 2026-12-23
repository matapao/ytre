package drivers

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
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

// Stopping a runtime lets it end the commands it put in process groups of
// their own, also where it runs under another program that passes nothing on;
// one that doesn't end by itself is ended with its group.
func TestStopEndsWhatItStarted(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a Job Object holds them all there")
	}
	// Monitor mode puts each background command in a group of its own.
	const endsItsOwn = `set -m; tail -f /dev/null & echo $! > "$OUT/child.new"; trap 'kill $(cat "$OUT/child"); exit 143' TERM; mv "$OUT/child.new" "$OUT/child"; wait`
	for name, script := range map[string]string{
		"ends its own":  endsItsOwn,
		"under another": `trap : TERM; (` + endsItsOwn + `) & wait; wait`,
		"won't end":     `trap '' TERM; tail -f /dev/null & echo $! > "$OUT/child.new"; mv "$OUT/child.new" "$OUT/child"; while :; do wait; done`,
	} {
		t.Run(name, func(t *testing.T) {
			out := t.TempDir()
			t.Setenv("OUT", out)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			cmd, err := Command(ctx, "", fakeDriver(t, "claude-code", script).Program)
			if err != nil {
				t.Fatal(err)
			}
			if name == "won't end" { // the others have the time they need
				cmd.WaitDelay = 200 * time.Millisecond
			}
			ended := make(chan error, 1)
			go func() { ended <- Run(cmd) }()
			pid := 0
			for pid == 0 {
				select {
				case err := <-ended:
					t.Fatalf("ended before it was stopped: %v", err)
				case <-time.After(5 * time.Millisecond):
					b, _ := os.ReadFile(filepath.Join(out, "child")) //nolint:gosec // the test's own temporary folder
					pid, _ = strconv.Atoi(strings.TrimSpace(string(b)))
				}
			}
			ends := child(t, pid)
			cancel()
			if err := <-ended; err == nil {
				t.Fatal("stopped, and ended well")
			}
			ends()
		})
	}
}

// A command left in the background doesn't outlive a runtime that ended well.
func TestEndEndsWhatItLeft(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a Job Object holds them all there")
	}
	cmd, err := Command(t.Context(), "", fakeDriver(t, "claude-code", `tail -f /dev/null > /dev/null 2>&1 & echo $!`).Program)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	cmd.Stdout = &out
	if err := Run(cmd); err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(out.String()))
	if err != nil {
		t.Fatal(err)
	}
	child(t, pid)()
}

// child is a wait for a command a runtime started to end, which it does with
// the test in any case.
func child(t *testing.T, pid int) (ends func()) {
	t.Helper()
	p, err := os.FindProcess(pid)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Kill() })
	return func() {
		t.Helper()
		for deadline := time.Now().Add(10 * time.Second); p.Signal(syscall.Signal(0)) == nil; {
			if time.Now().After(deadline) {
				t.Fatal("a command it started goes on")
			}
			time.Sleep(5 * time.Millisecond)
		}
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
