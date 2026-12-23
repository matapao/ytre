//go:build !windows

package drivers

import (
	"context"
	"os/exec"
	"syscall"
)

// prepareRuntime starts the runtime as a process group of its own, which a
// signal reaches as one: npm's codex is node starting the codex program.
// Stopping it asks the group to end, as Claude Code starts its commands in
// groups of their own and ends them only if it may. Once it has ended, WaitDelay
// later at most, endLeft ends the rest.
func prepareRuntime(_ context.Context, cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
}

// endLeft ends what an ended runtime left running: its group, whose id no
// other process takes while any of it lives.
func endLeft(cmd *exec.Cmd) { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }

// contain: the process group is the runtime's from its start.
func contain(*exec.Cmd) {}

// release: nothing is held for a run on Unix.
func release(*exec.Cmd) {}
