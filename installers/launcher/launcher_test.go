package main

import (
	"cmp"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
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

// A browser from the snap store reads nothing in the hidden folders of the
// home folder. As the default browser it gets the page in the home folder,
// where it stays only until the page was used, or for as long as it may take.
func TestBrowseWithSnaps(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fakes are shell scripts")
	}
	const secret, opener = "the open page", `#!/bin/sh
file=${1#file://}
case "$file" in "$HOME"/.*) exit 4 ;; esac
cp -p "$file" "$HOME/.tab"
[ -e "$HOME/.unused" ] || echo "a new one" >"$HOME/.config/ytre/open.html"
[ ! -e "$HOME/.fails" ] || exit 3
`
	for _, tc := range []struct {
		name, browser, state string
		works                bool
	}{
		{"used", "firefox_firefox.desktop", "", true},
		{"never used", "firefox_firefox.desktop", ".unused", true},
		{"no browser opens", "firefox_firefox.desktop", ".fails", false},
		{"another browser", "org.mozilla.firefox.desktop", "", false}, // the fake opener takes no hidden folder
	} {
		t.Run(tc.name, func(t *testing.T) {
			home, bin, page := t.TempDir(), t.TempDir(), filepath.Join(".config", "ytre", "open.html")
			for name, text := range map[string]string{
				filepath.Join(bin, "xdg-open"):                          opener,
				filepath.Join(bin, "xdg-mime"):                          "#!/bin/sh\n[ \"$*\" = \"query default text/html\" ] && echo " + tc.browser,
				filepath.Join(home, page):                               secret,
				filepath.Join(home, "snaps", "firefox_firefox.desktop"): "",
				filepath.Join(home, cmp.Or(tc.state, ".works")):         "",
			} {
				if err := errors.Join(os.MkdirAll(filepath.Dir(name), 0o700), os.WriteFile(name, []byte(text), 0o700)); err != nil { //nolint:gosec // G306: fakes that run
					t.Fatal(err)
				}
			}
			t.Setenv("HOME", home)
			t.Setenv("PATH", bin+":/usr/bin:/bin")
			entries, wait := snapEntries, snapWait
			t.Cleanup(func() { snapEntries, snapWait = entries, wait })
			snapEntries = filepath.Join(home, "snaps")
			if tc.state == ".unused" {
				snapWait = time.Millisecond
			}
			err := (programs{ctx: t.Context()}).browse("linux", "file://"+filepath.Join(home, page))
			if (err == nil) != tc.works {
				t.Fatal(err)
			}
			if tc.browser == "firefox_firefox.desktop" {
				tab := filepath.Join(home, ".tab")
				st, err := os.Stat(tab)
				if b, e := os.ReadFile(tab); err != nil || e != nil || string(b) != secret || st.Mode().Perm() != 0o600 { //nolint:gosec // G304: the test's own folder
					t.Fatalf("the browser got %q, %v %v", b, err, e)
				}
			}
			if left, _ := filepath.Glob(filepath.Join(home, "*.html")); len(left) != 0 {
				t.Fatalf("left in the home folder: %v", left)
			}
		})
	}
}

// Nor can its window have a profile in the data folder, so what only starts
// one opens no window.
func TestNoWindowOfASnap(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{
		"chromium":         "#!/bin/sh\nexec /usr/lib/chromium/chromium \"$@\"\n",
		"chromium-browser": "#!/bin/sh\n\nif ! [ -x /snap/bin/chromium ]; then exit 1; fi\nexec /snap/bin/chromium \"$@\"\n",
		"snap":             "\x7fELF",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(dir, "snap"), filepath.Join(dir, "brave")); err != nil {
		t.Skip("no links here:", err)
	}
	for name, want := range map[string]bool{"chromium": false, "chromium-browser": true, "brave": true, "missing": false} {
		if got := startsSnap(filepath.Join(dir, name)); got != want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// Why it didn't open is said on the desktop, by the first program there is
// for that, in a sentence and without credentials. A person who closes it
// gets no second one.
func TestMessage(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fakes are shell scripts")
	}
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("DISPLAY", ":5")
	t.Setenv("OPENAI_API_KEY", "not-for-a-message")
	for _, name := range []string{"second", "third"} {
		fake := "#!/bin/sh\necho \"$DISPLAY$OPENAI_API_KEY ${0##*/} $*\" >>\"$HOME/shown\"\nexit 1\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(fake), 0o700); err != nil { //nolint:gosec // G306: a fake that runs
			t.Fatal(err)
		}
	}
	before := messengers
	t.Cleanup(func() { messengers = before })
	messengers = [][]string{{filepath.Join(dir, "first")}, {filepath.Join(dir, "second"), "--error"}, {filepath.Join(dir, "third")}}
	message(t.Context(), errors.New("the address is in use"))
	if b, err := os.ReadFile(filepath.Join(dir, "shown")); err != nil || string(b) != ":5 second --error the address is in use.\n" { //nolint:gosec // G304: the test's own folder
		t.Fatalf("shown: %q %v", b, err)
	}
}

// A terminal has the error already. What a menu entry's program writes goes elsewhere.
func TestTerminal(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a link names another path here, and only Linux asks")
	}
	link := filepath.Join(t.TempDir(), "2")
	for to, want := range map[string]bool{"/dev/pts/3": true, "/dev/tty2": true, "/dev/null": false, "socket:[4711]": false, "/home/person/.xsession-errors": false} {
		if err := os.Symlink(to, link); err != nil {
			t.Skip("no links here:", err)
		}
		if got := isTerminal(link); got != want {
			t.Errorf("%s: %v", to, got)
		}
		if err := os.Remove(link); err != nil {
			t.Fatal(err)
		}
	}
}

// What the installers write opens, and what can't be opened is said.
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
