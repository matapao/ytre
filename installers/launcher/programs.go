package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/matapao/ytre/internal/shell"
)

// programs starts what shell.Open asks for.
type programs struct {
	ctx    context.Context
	server string
}

func (p programs) Server() string { return p.server }

// Serve starts the program that serves, in a session of its own, so that it
// outlives the launcher.
func (p programs) Serve(args, env []string, log *os.File) error {
	// The program beside this one, with the shell's own arguments.
	// nosemgrep: go.lang.security.audit.dangerous-exec-command.dangerous-exec-command
	cmd := exec.CommandContext(context.WithoutCancel(p.ctx), p.server, args...) //nolint:gosec // G204: a fixed program with separate arguments
	cmd.Env = append(os.Environ(), env...)
	if log != nil {
		cmd.Stdout, cmd.Stderr = log, log
	}
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// Browse opens page with the system's own opener of addresses.
func (p programs) Browse(page string) error { return p.browse(runtime.GOOS, page) }

func (p programs) browse(platform, page string) error {
	// System openers may need to find the person's preferred browser.
	env := windowEnv(os.Environ())
	if path, ok := os.LookupEnv("PATH"); ok {
		env = append(env, "PATH="+path)
	}
	opened := func(error) {}
	var cmd *exec.Cmd
	switch platform {
	case "darwin":
		cmd = exec.CommandContext(p.ctx, "open", page) //nolint:gosec // the profile's open page, in the person's browser
	case "windows":
		cmd = exec.CommandContext(p.ctx, "rundll32", "url.dll,FileProtocolHandler", page) //nolint:gosec // as above
	default:
		if browser := os.Getenv("BROWSER"); browser != "" {
			env = append(env, "BROWSER="+browser)
		}
		if snapIsDefault(p.ctx, env) {
			var err error
			if page, opened, err = lend(p.ctx, page); err != nil {
				return err
			}
		}
		cmd = exec.CommandContext(p.ctx, "xdg-open", page) //nolint:gosec // as above
	}
	cmd.Env = env
	err := cmd.Run()
	opened(err)
	if err != nil {
		return fmt.Errorf("no browser opened: %w", err)
	}
	return nil
}

type windowBrowser struct{ name, path string }

// Only system installations. Never interpret a registry command, look up a
// browser on PATH, or use a browser's everyday personal profile.
var windowBrowsers = map[string][]windowBrowser{
	"darwin": {
		{"chrome", "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"},
		{"edge", "/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge"},
		{"chromium", "/Applications/Chromium.app/Contents/MacOS/Chromium"},
		{"brave", "/Applications/Brave Browser.app/Contents/MacOS/Brave Browser"},
		{"vivaldi", "/Applications/Vivaldi.app/Contents/MacOS/Vivaldi"},
	},
	"windows": {
		{"edge", `C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`},
		{"edge", `C:\Program Files\Microsoft\Edge\Application\msedge.exe`},
		{"chrome", `C:\Program Files\Google\Chrome\Application\chrome.exe`},
		{"chrome", `C:\Program Files (x86)\Google\Chrome\Application\chrome.exe`},
		{"chromium", `C:\Program Files\Chromium\Application\chrome.exe`},
		{"brave", `C:\Program Files\BraveSoftware\Brave-Browser\Application\brave.exe`},
		{"vivaldi", `C:\Program Files\Vivaldi\Application\vivaldi.exe`},
	},
	"linux": {
		{"chrome", "/usr/bin/google-chrome-stable"}, {"chrome", "/usr/bin/google-chrome"},
		{"edge", "/usr/bin/microsoft-edge-stable"}, {"edge", "/usr/bin/microsoft-edge"},
		{"chromium", "/usr/bin/chromium"}, {"chromium", "/usr/bin/chromium-browser"},
		{"brave", "/usr/bin/brave-browser"}, {"brave", "/usr/bin/brave-browser-stable"},
		{"vivaldi", "/usr/bin/vivaldi-stable"}, {"vivaldi", "/usr/bin/vivaldi"},
	},
}

// Window opens page, the profile's open page, in an app window of the first
// browser that starts one. The page's address, and never a secret, is in the
// browser's arguments. On a Mac the window is the browser's own app and has
// its icon, but for the app installed from home, which that opens instead.
func (p programs) Window(data, page, home string) bool {
	if runtime.GOOS == "linux" && !hasDisplay() {
		return false
	}
	return tryWindow(runtime.GOOS, page, func(browser windowBrowser, page string) bool {
		st, err := os.Stat(browser.path)
		if err != nil || !st.Mode().IsRegular() || runtime.GOOS != "windows" && st.Mode().Perm()&0111 == 0 ||
			runtime.GOOS == "linux" && startsSnap(browser.path) {
			return false
		}
		u, err := user.Current()
		if err != nil {
			return false
		}
		dir := shell.WindowProfile(data, u.Uid, browser.name)
		if dir == "" {
			return false
		}
		app := ""
		if runtime.GOOS == "darwin" {
			app = installedApp(dir, home)
		}
		return startWindow(windowCommand(p.ctx, browser, dir, page, app, os.Environ()))
	})
}

// hasDisplay says whether a Linux desktop is there to show something on.
func hasDisplay() bool { return os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != "" }

func tryWindow(platform, page string, start func(windowBrowser, string) bool) bool {
	if !strings.HasPrefix(page, "file:///") || strings.ContainsAny(page, " \"#\r\n") {
		return false
	}
	for _, browser := range windowBrowsers[platform] {
		if start(browser, page) {
			return true
		}
	}
	return false
}

// Pass desktop session settings, never the shell's, connectors' or agent runtimes' credentials.
func windowEnv(env []string) []string {
	out := make([]string, 0, 16)
	for _, entry := range env {
		key, _, _ := strings.Cut(entry, "=")
		switch strings.ToUpper(key) {
		case "HOME", "USER", "LOGNAME", "LANG", "LC_ALL", "LC_CTYPE", "TMP", "TMPDIR", "TEMP", "TZ",
			"SYSTEMROOT", "WINDIR", "SYSTEMDRIVE", "PROGRAMFILES", "PROGRAMFILES(X86)", "PROGRAMDATA", "APPDATA", "LOCALAPPDATA", "USERPROFILE", "USERNAME", "HOMEDRIVE", "HOMEPATH",
			"DISPLAY", "WAYLAND_DISPLAY", "XAUTHORITY", "XDG_RUNTIME_DIR", "XDG_SESSION_TYPE", "DBUS_SESSION_BUS_ADDRESS",
			// By these, xdg-open finds the desktop, its own opener and the default browser.
			"XDG_CURRENT_DESKTOP", "DESKTOP_SESSION", "KDE_FULL_SESSION", "KDE_SESSION_VERSION",
			"XDG_CONFIG_HOME", "XDG_CONFIG_DIRS", "XDG_DATA_HOME", "XDG_DATA_DIRS":
			out = append(out, entry)
		}
	}
	if runtime.GOOS != "windows" {
		out = append(out, "PATH=/usr/bin:/bin:/usr/sbin:/sbin")
	}
	return out
}

// installedApp is the id Chromium gives the app at home, when the profile in
// dir has it installed, or "". The id is the hash of the hash of the app's
// own, which is its start address, in the letters a to p.
func installedApp(dir, home string) string {
	if home == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(home))
	sum = sha256.Sum256(sum[:])
	id := []byte(hex.EncodeToString(sum[:16]))
	for i, c := range id {
		if c <= '9' {
			id[i] = c - '0' + 'a'
		} else {
			id[i] = c + 10
		}
	}
	if st, err := os.Stat(filepath.Join(dir, "Default", "Web Applications", "Manifest Resources", string(id))); err != nil || !st.IsDir() {
		return ""
	}
	return string(id)
}

func windowCommand(ctx context.Context, browser windowBrowser, dir, page, app string, env []string) *exec.Cmd {
	open := "--app=" + page
	if app != "" {
		open = "--app-id=" + app
	}
	//nolint:gosec // G204: the executable is from the fixed system paths above, with separate arguments.
	// nosemgrep: go.lang.security.audit.dangerous-exec-command.dangerous-exec-command
	cmd := exec.CommandContext(context.WithoutCancel(ctx), browser.path, "--no-first-run", "--no-default-browser-check", "--user-data-dir="+dir, open)
	cmd.Dir, cmd.Env = filepath.Dir(browser.path), windowEnv(env)
	if runtime.GOOS != "windows" {
		detach(cmd)
	}
	return cmd
}

// A browser can start and then reject the profile or fail to open a display.
// A clean exit can mean it handed the window to an existing browser process.
func startWindow(cmd *exec.Cmd) bool {
	if cmd.Start() != nil {
		return false
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return err == nil
	case <-time.After(500 * time.Millisecond):
		return true
	}
}
