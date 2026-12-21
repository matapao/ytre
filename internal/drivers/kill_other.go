//go:build !windows

package drivers

import (
	"context"
	"os/exec"
	"syscall"
)

// NoConsole is only needed on Windows.
func NoConsole(*exec.Cmd) {}

// prepareRuntime starts the runtime as a process group of its own, so killTree
// reaches what it starts: npm's codex is node starting the codex program.
// Stopping it signals the group.
func prepareRuntime(_ context.Context, cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return killTree(cmd) }
}

// killTree ends the runtime's process group.
func killTree(cmd *exec.Cmd) error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }

// endLeft ends what an ended runtime left running: its group, whose id no
// other process takes while any of it lives.
func endLeft(cmd *exec.Cmd) { _ = killTree(cmd) }

// contain: the process group is the runtime's from its start.
func contain(*exec.Cmd) {}

// release: nothing is held for a run on Unix.
func release(*exec.Cmd) {}
