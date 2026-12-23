package main

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"

	"github.com/matapao/ytre/internal/identity"
)

// messengers show a message on a Linux desktop, given what comes before the
// text. Only system installations, as for the browsers.
var messengers = [][]string{
	{"/usr/bin/zenity", "--error", "--no-markup", "--title", identity.This.Name, "--text"},
	{"/usr/bin/kdialog", "--title", identity.This.Name, "--error"},
	{"/usr/bin/notify-send", identity.This.Name},
}

// showError tells the person at a Linux desktop why it didn't open. What a
// menu entry, a file or a link starts there has no terminal to say it in. A
// Mac's droplet and shell.ShowError on Windows show it by themselves.
func showError(ctx context.Context, err error) {
	if runtime.GOOS == "linux" && hasDisplay() && !isTerminal("/proc/self/fd/2") {
		message(ctx, err)
	}
}

// isTerminal says whether link, one of a process's open files, is a terminal.
func isTerminal(link string) bool {
	to, err := os.Readlink(link)
	return err == nil && (strings.HasPrefix(to, "/dev/pts/") || strings.HasPrefix(to, "/dev/tty"))
}

// message shows err until the person has read it, in the first of messengers
// that is there.
func message(ctx context.Context, err error) {
	for _, m := range messengers {
		// The program is one of messengers, and err is an argument of its own.
		// nosemgrep: go.lang.security.audit.dangerous-exec-command.dangerous-exec-command
		cmd := exec.CommandContext(ctx, m[0], slices.Concat(m[1:], []string{err.Error() + "."})...) //nolint:gosec // G204: a fixed program with separate arguments
		cmd.Env = windowEnv(os.Environ())
		if cmd.Start() == nil {
			_ = cmd.Wait() // closing the message is no failure
			return
		}
	}
}
