package device

import (
	"bufio"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// unit is a systemd unit's settings, each key's values in order.
func unit(t *testing.T, file string) map[string][]string {
	t.Helper()
	f, err := os.Open(file) //nolint:gosec // G304: a file of this folder's
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	settings := map[string][]string{}
	lines := bufio.NewScanner(f)
	for lines.Scan() {
		line := strings.TrimSpace(lines.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "[") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			t.Fatalf("%s: %q", file, line)
		}
		settings[k] = append(settings[k], v)
	}
	if err := lines.Err(); err != nil {
		t.Fatal(err)
	}
	return settings
}

// The device unit names an absolute browser path, runs as its own user with
// its folder its own, and never turns the sandbox off. Nothing on a command
// line comes from the ticket or the environment: the browser opens the page
// ytre-device-open wrote, which the service manager starts again when it
// ends, on a schedule, and above a memory ceiling.
func TestDeviceUnit(t *testing.T) {
	u := unit(t, "linux/ytre-device.service")
	one := func(key string) string {
		t.Helper()
		if len(u[key]) != 1 {
			t.Fatalf("%s: %q", key, u[key])
		}
		return u[key][0]
	}
	start := strings.Fields(one("ExecStart"))
	if start[0] != "/usr/bin/chromium-headless-shell" || !path.IsAbs(start[0]) {
		t.Fatalf("the browser: %q", start[0])
	}
	if user := one("User"); user == "" || user == "root" || user == "0" || one("Group") == "root" || u["DynamicUser"] != nil {
		t.Fatalf("its user: %q", u["User"])
	}
	if one("StateDirectory") != "ytre-device" || one("StateDirectoryMode") != "0700" || one("UMask") != "0077" {
		t.Fatalf("its folder: %q %q %q", u["StateDirectory"], u["StateDirectoryMode"], u["UMask"])
	}
	if !slices.Contains(start, "--user-data-dir=/var/lib/ytre-device/profile") || start[len(start)-1] != "file:///var/lib/ytre-device/open.html" {
		t.Fatalf("its profile and page: %q", start)
	}
	if pre := strings.Fields(one("ExecStartPre")); !slices.Equal(pre, []string{"/usr/libexec/ytre-device-open", "/var/lib/ytre-device"}) {
		t.Fatalf("before it starts: %q", pre)
	}
	for key, values := range u {
		for _, v := range values {
			if strings.ContainsAny(v, "$%") && strings.HasPrefix(key, "Exec") {
				t.Fatalf("%s takes something from outside: %q", key, v)
			}
		}
	}
	if one("Restart") != "always" || u["RuntimeMaxSec"] == nil || u["MemoryMax"] == nil {
		t.Fatalf("its restarts: %q %q %q", u["Restart"], u["RuntimeMaxSec"], u["MemoryMax"])
	}
	for _, file := range []string{"linux/ytre-device.service", "linux/ytre-device-open", "linux/ytre-device.conf", "README.md"} {
		b, err := fs.ReadFile(os.DirFS("."), file)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "no-sandbox") {
			t.Fatalf("%s turns the sandbox off", file)
		}
	}
}

// ytre-device-open forwards to the pre-approved link from the ticket while
// that may still pair, so a start that failed is tried again, removes the
// ticket an hour after it was put there, and forwards to the device's home
// from then on, only ever to https addresses, from a page only the device's
// user reads.
func TestDeviceOpenPage(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a Linux device's script")
	}
	script, err := filepath.Abs("linux/ytre-device-open")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	run := func() (string, bool) {
		t.Helper()
		out, err := exec.CommandContext(t.Context(), "/bin/sh", script, dir).CombinedOutput() //nolint:gosec // G204: this folder's script
		page, _ := fs.ReadFile(os.DirFS(dir), "open.html")
		if err != nil {
			t.Logf("%s", out)
		}
		return string(page), err == nil
	}
	gone := func(name string) bool {
		_, err := os.Stat(filepath.Join(dir, name))
		return os.IsNotExist(err)
	}

	if _, ok := run(); ok || !gone("open.html") {
		t.Fatal("a page with no ticket and no home")
	}
	write("ticket", "http://home.example/.webapps/pair?code=ABCDEFGH\nhttps://home.example/\n")
	if _, ok := run(); ok || gone("ticket") || !gone("open.html") {
		t.Fatal("a plain http link")
	}
	write("ticket", "https://home.example/.webapps/pair?code=ABCDEFGH\n")
	if _, ok := run(); ok || gone("ticket") {
		t.Fatal("a ticket with no home")
	}
	write("ticket", "https://home.example/.webapps/pair?code=ABCDEFGH&x=<\"a\">\nhttps://home.example/")
	link := `content="0;url=https://home.example/.webapps/pair?code=ABCDEFGH&amp;x=&lt;&quot;a&quot;&gt;"`
	for _, start := range []string{"the first start", "a start again soon after"} {
		if page, ok := run(); !ok || !strings.Contains(page, link) || gone("ticket") {
			t.Fatalf("%s: %v %s", start, ok, page)
		}
	}
	if info, err := os.Stat(filepath.Join(dir, "open.html")); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("the page is the device user's alone: %v %v", info.Mode(), err)
	}
	hourAgo := time.Now().Add(-61 * time.Minute)
	if err := os.Chtimes(filepath.Join(dir, "ticket"), hourAgo, hourAgo); err != nil {
		t.Fatal(err)
	}
	page, ok := run()
	if !ok || !strings.Contains(page, `content="0;url=https://home.example/"`) || strings.Contains(page, "code=") || !gone("ticket") {
		t.Fatalf("an hour on: %v %s", ok, page)
	}
	page, ok = run()
	if !ok || !strings.Contains(page, `content="0;url=https://home.example/"`) || strings.Contains(page, "code=") {
		t.Fatalf("a later start: %v %s", ok, page)
	}
}
