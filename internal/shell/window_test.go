package shell

import (
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Fake starts only: even on machines with browsers installed no UI is opened.
func TestWindowSelection(t *testing.T) {
	const page = "file:///home/person/.config/ytre/open.html"
	for _, platform := range []string{"windows", "darwin", "linux"} {
		t.Run(platform, func(t *testing.T) {
			want := []string{"chrome", "edge", "chromium", "brave", "vivaldi"}
			if platform == "windows" {
				want[0], want[1] = want[1], want[0]
			}
			var attempts []string
			if tryWindow(platform, page+"#app=notes-2", func(b windowBrowser, got string) bool {
				if got != page+"#app=notes-2" {
					t.Fatalf("unexpected app target %s", got)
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
					t.Fatal("unexpected retry or home target")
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
		"file:///a\"/open.html", "file:///a/open.html\n--flag"} {
		if tryWindow("darwin", bad, func(windowBrowser, string) bool {
			t.Fatal("attempted an app window for an invalid target")
			return true
		}) {
			t.Fatal("expected default browser")
		}
	}
}

func TestWindowBrowserFallback(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake system opener is a shell script")
	}
	e := newShell(t)
	dir := t.TempDir()
	t.Chdir(dir)
	name := "xdg-open"
	if runtime.GOOS == "darwin" {
		name = "open"
	}
	const opener = `#!/bin/sh
test "$HOME" = "$PATH" && test "$DISPLAY" = ":5" &&
test -z "$WEBAPPS_SHELL_APPROVER_TOKEN$OPENAI_API_KEY$CODEX_HOME" &&
printf '%s' "$1" > "$HOME/tab"
`
	// Make Start fail synchronously. A script that exits 1 can still be
	// running when startWindow decides it handed off to a running browser.
	const failed = "#!/dev/null\n"
	for file, script := range map[string]string{name: opener, "browser": failed} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(script), 0700); err != nil { //nolint:gosec // executable fakes for the browser and system opener
			t.Fatal(err)
		}
	}
	previous := windowBrowsers[runtime.GOOS]
	t.Cleanup(func() { windowBrowsers[runtime.GOOS] = previous })
	t.Setenv("PATH", dir)
	t.Setenv("HOME", dir)
	t.Setenv("DISPLAY", ":5")
	for _, key := range []string{"OPENAI_API_KEY", "CODEX_HOME"} {
		t.Setenv(key, "not-for-browser")
	}
	file := filepath.Join(dir, "sample.webapp")
	if err := os.WriteFile(file, zipOf(t, map[string]string{"app.json": `{"id":"sample"}`, "index.html": "sample"}), 0600); err != nil {
		t.Fatal(err)
	}
	const link = "webapps:example?query=test&fragment=#place"
	for i, tc := range []struct {
		useBrowser bool
		app, what  string
	}{
		{false, "demo", ""},
		{true, "", ""},
		{false, "demo", link},
		{false, "", file},
	} {
		// Each attempted browser leaves a distinct profile, even on failed start.
		windowBrowsers[runtime.GOOS] = []windowBrowser{{"test" + strconv.Itoa(i), filepath.Join(dir, "browser")}}
		t.Setenv("WEBAPPS_SHELL_APPROVER_TOKEN", e.token)
		launch := Open
		if tc.useBrowser {
			launch = OpenBrowser
		}
		if err := launch(t.Context(), e.s.addr, e.data, tc.app, tc.what); err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile("tab")
		if err != nil {
			t.Fatal(err)
		}
		// The browser is given the open page, which holds the secret: the address holds none.
		page, err := url.Parse(string(raw))
		if err != nil || page.Scheme != "file" || filepath.Base(page.Path) != openPageFile || strings.Contains(string(raw), e.token) {
			t.Fatalf("expected the open page, got %q", raw)
		}
		params, err := url.ParseQuery(page.EscapedFragment())
		if err != nil || params.Has("launch") || params.Get("app") != tc.app {
			t.Fatalf("bad parameters: %q", raw)
		}
		switch tc.what {
		case link:
			if params.Get("add") != link {
				t.Fatalf("the link didn't go along: %q", raw)
			}
		case file:
			if params.Get("offer") == "" {
				t.Fatal("no private package offer")
			}
		}
	}
	profiles, err := filepath.Glob(filepath.Join(e.data, "window-test*-*"))
	if err != nil || len(profiles) != 3 || slices.ContainsFunc(profiles, func(p string) bool { return strings.HasPrefix(filepath.Base(p), "window-test1-") }) {
		t.Fatalf("every opening but the default browser's should try a window: %v", profiles)
	}
}

func TestWindowIsolation(t *testing.T) {
	data := filepath.Join(t.TempDir(), "My apps")
	if err := os.Mkdir(data, 0700); err != nil {
		t.Fatal(err)
	}
	dir := windowProfile(data, "account-a", "chrome")
	if dir == "" || filepath.Dir(dir) != data || windowProfile(data, "account-a", "chrome") != dir {
		t.Fatal("missing private persistent profile")
	}
	for _, other := range []string{windowProfile(data, "account-b", "chrome"), windowProfile(data, "account-a", "edge"), windowProfile(t.TempDir(), "account-a", "chrome")} {
		if other == "" || other == dir {
			t.Fatal("reused another account, browser or shell's profile")
		}
	}
	browser := windowBrowsers[runtime.GOOS]
	if len(browser) != 0 {
		page := "http://127.0.0.1:33027/"
		cmd := windowCommand(t.Context(), browser[0], dir, page, []string{"WEBAPPS_SHELL_APPROVER_TOKEN=not-for-browser", "ANTHROPIC_API_KEY=not-for-browser", "CODEX_HOME=not-for-browser", "PATH=not-for-browser", "LD_PRELOAD=not-for-browser", "DISPLAY=:5"})
		if cmd.Path != browser[0].path || !slices.Equal(cmd.Args[1:], []string{"--no-first-run", "--no-default-browser-check", "--user-data-dir=" + dir, "--app=" + page}) {
			t.Fatal("unexpected window arguments")
		}
		if !slices.Contains(cmd.Env, "DISPLAY=:5") || strings.Contains(strings.Join(cmd.Env, "\n"), "not-for-browser") || windowEnv(nil) == nil {
			t.Fatal("window inherited credentials or lost desktop settings")
		}
	}
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), dir); err != nil {
		if runtime.GOOS == "windows" {
			t.Skip("symlink creation unavailable")
		}
		t.Fatal(err)
	}
	if windowProfile(data, "account-a", "chrome") != "" {
		t.Fatal("followed a browser profile link")
	}
}
