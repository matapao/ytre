package main

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// Fake starts only: even on machines with browsers installed no window opens.
func TestWindowSelection(t *testing.T) {
	const page = "file:///home/person/.config/ytre/open.html"
	for _, platform := range []string{"windows", "darwin", "linux"} {
		t.Run(platform, func(t *testing.T) {
			want := []string{"chrome", "edge", "chromium", "brave", "vivaldi"}
			if platform == "windows" {
				want[0], want[1] = want[1], want[0]
			}
			var attempts []string
			if tryWindow(platform, page, func(b windowBrowser, got string) bool {
				if got != page {
					t.Fatalf("unexpected target %s", got)
				}
				switch platform {
				case "windows":
					if !strings.HasPrefix(b.path, `C:\Program Files\`) && !strings.HasPrefix(b.path, `C:\Program Files (x86)\`) {
						t.Fatal("outside Program Files")
					}
				case "darwin":
					if !strings.HasPrefix(b.path, "/Applications/") || !strings.Contains(b.path, ".app/Contents/MacOS/") {
						t.Fatal("outside Applications")
					}
				case "linux":
					if !strings.HasPrefix(b.path, "/usr/bin/") {
						t.Fatal("outside /usr/bin")
					}
				}
				attempts = append(attempts, b.name)
				return false
			}) || !slices.Equal(slices.Compact(attempts), want) {
				t.Fatalf("no browser starts, expected fallback after %v, attempted %v", want, attempts)
			}
			var winner string
			if !tryWindow(platform, page, func(b windowBrowser, got string) bool {
				if winner != "" || got != page {
					t.Fatal("unexpected retry or target")
				}
				if b.name == "brave" {
					winner = b.name
					return true
				}
				return false
			}) || winner != "brave" {
				t.Fatal("did not select the first working browser")
			}
		})
	}
	for _, bad := range []string{"http://127.0.0.1:37621/", "--flag", "file://host/share/open.html", "file:///a b/open.html",
		"file:///a\"/open.html", "file:///a/open.html\n--flag", "file:///a/open.html#launch=x"} {
		if tryWindow("darwin", bad, func(windowBrowser, string) bool {
			t.Fatal("attempted an app window for an invalid target")
			return true
		}) {
			t.Fatal("expected default browser")
		}
	}
}

// The window gets the page and its own profile, with the desktop's settings
// and none of the shell's, connectors' or agent runtimes' credentials.
// On Linux with no display, no window is tried: the opener gives the page to
// the default browser.
func TestNoDisplayNoWindow(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("only Linux asks for a display")
	}
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "")
	if (programs{}).Window(t.TempDir(), "http://127.0.0.1:1/open", "") {
		t.Fatal("a window without a display")
	}
}

func TestWindowCommand(t *testing.T) {
	browser := windowBrowser{"chrome", filepath.Join(t.TempDir(), "chrome")}
	dir := t.TempDir()
	const page = "file:///home/person/.config/ytre/open.html"
	cmd := windowCommand(t.Context(), browser, dir, page, "", []string{"WEBAPPS_SHELL_APPROVER_TOKEN=not-for-browser", "ANTHROPIC_API_KEY=not-for-browser",
		"CODEX_HOME=not-for-browser", "PATH=not-for-browser", "LD_PRELOAD=not-for-browser", "DISPLAY=:5"})
	if cmd.Path != browser.path || !slices.Equal(cmd.Args[1:], []string{"--no-first-run", "--no-default-browser-check", "--user-data-dir=" + dir, "--app=" + page}) {
		t.Fatalf("unexpected window arguments %v", cmd.Args)
	}
	if !slices.Contains(cmd.Env, "DISPLAY=:5") || strings.Contains(strings.Join(cmd.Env, "\n"), "not-for-browser") || windowEnv(nil) == nil {
		t.Fatal("window inherited credentials or lost desktop settings")
	}
}

// The app installed from the window's profile opens by the id Chromium gave it.
func TestInstalledApp(t *testing.T) {
	const home, id = "http://127.0.0.1:8099/", "eomiochfalbolgnipgadonbmcdkefndj"
	dir := t.TempDir()
	if got := installedApp(dir, home); got != "" {
		t.Fatalf("not installed: %q", got)
	}
	if err := os.MkdirAll(filepath.Join(dir, "Default", "Web Applications", "Manifest Resources", id), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := installedApp(dir, home); got != id {
		t.Fatalf("got %q", got)
	}
	if installedApp(dir, "") != "" || installedApp(dir, "http://127.0.0.1:8098/") != "" {
		t.Fatal("another address has it")
	}
	cmd := windowCommand(t.Context(), windowBrowser{"chrome", "/chrome"}, dir, "file:///open.html", id, nil)
	if got := cmd.Args[len(cmd.Args)-1]; got != "--app-id="+id {
		t.Fatalf("opens %q", got)
	}
}

// The system's opener gets the page, with the person's PATH and the settings
// it finds the desktop and the default browser by, and no credentials.
func TestBrowse(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake system opener is a shell script")
	}
	dir := t.TempDir()
	name := "xdg-open"
	if runtime.GOOS == "darwin" {
		name = "open"
	}
	const opener = `#!/bin/sh
test "$HOME" = "$PATH" && test "$DISPLAY" = ":5" &&
test "$KDE_FULL_SESSION$KDE_SESSION_VERSION$DESKTOP_SESSION" = true6plasma &&
test "$XDG_CONFIG_HOME$XDG_DATA_HOME$XDG_CONFIG_DIRS" = /config/data/etc/xdg &&
test -z "$WEBAPPS_SHELL_APPROVER_TOKEN$OPENAI_API_KEY$CODEX_HOME" &&
printf '%s' "$1" > "$HOME/tab"
`
	if err := os.WriteFile(filepath.Join(dir, name), []byte(opener), 0700); err != nil { //nolint:gosec // an executable fake of the system's opener
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("HOME", dir)
	for key, value := range map[string]string{"DISPLAY": ":5", "KDE_FULL_SESSION": "true", "KDE_SESSION_VERSION": "6", "DESKTOP_SESSION": "plasma",
		"XDG_CONFIG_HOME": "/config", "XDG_DATA_HOME": "/data", "XDG_CONFIG_DIRS": "/etc/xdg"} {
		t.Setenv(key, value)
	}
	for _, key := range []string{"WEBAPPS_SHELL_APPROVER_TOKEN", "OPENAI_API_KEY", "CODEX_HOME"} {
		t.Setenv(key, "not-for-browser")
	}
	const page = "file:///home/person/.config/ytre/open.html"
	if err := (programs{ctx: t.Context()}).Browse(page); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "tab")); err != nil || string(b) != page { //nolint:gosec // G304: the test's own folder
		t.Fatalf("the opener got %q, %v", b, err)
	}
}

// What links of earlier versions say still opens, and what can't be opened is said.
func TestArguments(t *testing.T) {
	for _, args := range [][]string{{"open", "a.webapp", "b.webapp"}, {"-unknown"}, {"open", "-app"}} {
		if err := open(t.Context(), args); err == nil {
			t.Fatalf("opened %v", args)
		}
	}
	// The test's own folder has no program that serves beside it.
	if err := open(t.Context(), []string{"open", "-browser", "-data", t.TempDir(), "webapps:example"}); err == nil || !strings.Contains(err.Error(), "install it again") {
		t.Fatalf("expected an incomplete installation, got %v", err)
	}
}
