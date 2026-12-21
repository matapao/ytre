//go:build !unix

package device

import "os/exec"

// endTogether ends the browser, whose processes end with it.
func endTogether(cmd *exec.Cmd) {
	cmd.Cancel = func() error { return cmd.Process.Kill() }
}
