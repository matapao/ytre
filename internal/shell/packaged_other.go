//go:build !windows

package shell

func packaged() bool { return false }

// ShowError does nothing where a terminal has the error, or the launcher
// (installers/launcher) shows it.
func ShowError(error) {}
