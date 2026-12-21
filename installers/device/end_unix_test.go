//go:build unix

package device

import (
	"os/exec"
	"syscall"
)

// endTogether makes the browser and the processes it starts one group, and
// ends the group with SIGTERM, as the service manager ends the unit, so none
// of them still holds the profile when the browser starts again.
func endTogether(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
}
