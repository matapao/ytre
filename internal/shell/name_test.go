package shell

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/matapao/ytre/internal/identity"
)

// A name is what a file's name may be on each system, on one line.
func TestCheckName(t *testing.T) {
	for in, want := range map[string]string{"  Kontoret på Sogn ": "Kontoret på Sogn", "Kontoret": "Kontoret", "Robot 2": "Robot 2"} {
		if got, err := checkName(in); err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	for _, in := range []string{"", "   ", "a/b", `a\b`, "a:b", "a\nb", ".hidden", "end.", "a|b", strings.Repeat("x", 61)} {
		if _, err := checkName(in); err == nil {
			t.Errorf("%q was taken", in)
		}
	}
}

// The macOS app is renamed beside where it is, never over another app.
func TestRenameApp(t *testing.T) {
	dir := t.TempDir()
	app := filepath.Join(dir, "Office.app")
	if err := os.MkdirAll(filepath.Join(app, "Contents", "Helpers"), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := appBundleOf(filepath.Join(app, "Contents", "Helpers", "program")); got != app {
		t.Fatalf("bundle: %q", got)
	}
	if got := appBundleOf(filepath.Join(dir, "program")); got != "" {
		t.Fatalf("a program in no app: %q", got)
	}
	to, err := renameApp(app, "Kontoret")
	if err != nil || to != filepath.Join(dir, "Kontoret.app") {
		t.Fatalf("renamed: %q %v", to, err)
	}
	if _, err := os.Stat(filepath.Join(to, "Contents", "Helpers")); err != nil {
		t.Fatal("the app didn't move with its name")
	}
	if err := os.Mkdir(filepath.Join(dir, "Taken.app"), 0o700); err != nil {
		t.Fatal(err)
	}
	if same, err := renameApp(to, "Taken"); err == nil || same != to {
		t.Fatalf("over another app: %q %v", same, err)
	}
	if same, err := renameApp(to, "Kontoret"); err != nil || same != to {
		t.Fatalf("the same name: %q %v", same, err)
	}
	to, err = renameApp(to, "KONTORET")
	if entries, _ := os.ReadDir(dir); err != nil || filepath.Base(to) != "KONTORET.app" || len(entries) != 2 || entries[0].Name() != "KONTORET.app" {
		t.Fatalf("the same name in capitals: %q %v, in %v", to, err, entries)
	}
}

// macApp makes a macOS app with that bundle id, as build.sh does, whose
// program says which version it is, and gives the program's path.
func macApp(t *testing.T, app, bundle, version string) string {
	t.Helper()
	program := filepath.Join(app, "Contents", "Helpers", identity.This.Program)
	backupWrite(t, program, version)
	info, err := os.ReadFile(filepath.Join("..", "..", "installers", "macos", "Info.plist"))
	if err != nil {
		t.Fatal(err)
	}
	filled := strings.ReplaceAll(string(info), "@BUNDLE@", bundle)
	if err := os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(filled), 0o600); err != nil { //nolint:gosec // an app the test makes in its own folder
		t.Fatal(err)
	}
	return program
}

// An update of the macOS app is in the folder by the distribution's name. As
// it opens it takes the place of the app the person named, and nothing but
// that one goes.
func TestTakePlace(t *testing.T) {
	const addr = "127.0.0.1:1" // nothing answers there
	data, dir := "", ""
	setup := func(t *testing.T, name string) (update string) {
		t.Helper()
		data, dir = t.TempDir(), t.TempDir()
		if name != "" {
			backupWrite(t, filepath.Join(data, "name"), name+"\n")
		}
		return macApp(t, filepath.Join(dir, identity.This.Name+".app"), identity.This.Bundle, "new")
	}
	in := func(name string) string { return filepath.Join(dir, name+".app") }
	// opens checks where the program that serves is once program's app was
	// opened, and what is in the folder then: each app, and its version.
	opens := func(t *testing.T, program, want string, apps map[string]string) {
		t.Helper()
		if got, err := TakePlace(t.Context(), addr, data, program); err != nil || got != want {
			t.Fatalf("goes on from %q %v, want %q", got, err, want)
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]string{}
		for _, e := range entries {
			b, _ := os.ReadFile(filepath.Join(dir, e.Name(), "Contents", "Helpers", identity.This.Program))
			got[strings.TrimSuffix(e.Name(), ".app")] = string(b)
		}
		if !maps.Equal(got, apps) {
			t.Fatalf("in the folder: %v, want %v", got, apps)
		}
	}
	t.Run("the app the person named", func(t *testing.T) {
		update := setup(t, "Kontoret")
		named := macApp(t, in("Kontoret"), identity.This.Bundle, "old")
		opens(t, named, named, map[string]string{"Kontoret": "old", identity.This.Name: "new"})
		opens(t, update, named, map[string]string{"Kontoret": "new"})
		opens(t, named, named, map[string]string{"Kontoret": "new"})
	})
	t.Run("nothing by the name", func(t *testing.T) {
		update := setup(t, "Kontoret")
		opens(t, update, update, map[string]string{identity.This.Name: "new"})
	})
	t.Run("not named", func(t *testing.T) {
		update := setup(t, "")
		macApp(t, in("Kontoret"), identity.This.Bundle, "old")
		opens(t, update, update, map[string]string{"Kontoret": "old", identity.This.Name: "new"})
	})
	t.Run("named by other letters' case", func(t *testing.T) {
		update := setup(t, strings.ToUpper(identity.This.Name))
		opens(t, update, update, map[string]string{identity.This.Name: "new"})
	})
	t.Run("a copy with a name of its own", func(t *testing.T) {
		setup(t, "Kontoret")
		macApp(t, in("Kontoret"), identity.This.Bundle, "old")
		copied := macApp(t, in("Copy"), identity.This.Bundle, "copied")
		opens(t, copied, copied, map[string]string{"Kontoret": "old", "Copy": "copied", identity.This.Name: "new"})
	})
	t.Run("another program's app", func(t *testing.T) {
		update := setup(t, "Kontoret")
		macApp(t, in("Kontoret"), identity.This.Bundle+".other", "another's")
		opens(t, update, update, map[string]string{"Kontoret": "another's", identity.This.Name: "new"})
	})
	t.Run("a link", func(t *testing.T) {
		update := setup(t, "Kontoret")
		elsewhere := filepath.Join(t.TempDir(), "Kontoret.app")
		macApp(t, elsewhere, identity.This.Bundle, "old")
		if err := os.Symlink(elsewhere, in("Kontoret")); err != nil {
			t.Skip("no links here:", err)
		}
		opens(t, update, update, map[string]string{"Kontoret": "old", identity.This.Name: "new"})
	})
	t.Run("a folder it may not change", func(t *testing.T) {
		update := setup(t, "Kontoret")
		macApp(t, in("Kontoret"), identity.This.Bundle, "old")
		readOnly(t, dir)
		opens(t, update, update, map[string]string{"Kontoret": "old", identity.This.Name: "new"})
	})
	t.Run("an app it may not remove", func(t *testing.T) {
		update := setup(t, "Kontoret")
		named := macApp(t, in("Kontoret"), identity.This.Bundle, "old")
		readOnly(t, filepath.Dir(named))
		if got, err := TakePlace(t.Context(), addr, data, update); err != nil || got != named {
			t.Fatalf("goes on from %q %v", got, err)
		}
		left, err := filepath.Glob(filepath.Join(dir, "Kontoret (replaced *)", "Contents", "Helpers"))
		if err != nil || len(left) != 1 {
			t.Fatalf("set aside: %v %v", left, err)
		}
		readOnly(t, left[0])                                                // so that the test's folder can be removed
		if b, err := os.ReadFile(named); err != nil || string(b) != "new" { //nolint:gosec // an app the test made
			t.Fatalf("the named app is the %s version: %v", b, err)
		}
	})
}

// readOnly makes dir a folder this account may not change, until the test ends.
func readOnly(t *testing.T, dir string) {
	t.Helper()
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("every folder may be changed here")
	}
	if err := os.Chmod(dir, 0o500); err != nil { //nolint:gosec // a folder nobody writes to
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) }) //nolint:gosec // so that it can be removed
}

// The shell that ran from the replaced app steps down for the update, also
// one that started before the app was named. One with work to finish stays.
func TestTakePlaceAsksTheRunningShell(t *testing.T) {
	e := newShell(t)
	e.s.token = strings.Repeat("0", 32)
	backupWrite(t, filepath.Join(e.data, "token"), e.s.token)
	backupWrite(t, filepath.Join(e.data, "name"), "Kontoret\n")
	held, err := lockProfile(e.data)
	if err != nil {
		t.Fatal(err)
	}
	e.s.stepDown = func() { _ = held.Close() }
	dir := t.TempDir()
	stepsDown := func() bool {
		t.Helper()
		macApp(t, filepath.Join(dir, "Kontoret.app"), identity.This.Bundle, "old")
		update := macApp(t, filepath.Join(dir, identity.This.Name+".app"), identity.This.Bundle, "new")
		e.s.exe, e.s.program = update, "the old version's"
		if got, err := TakePlace(t.Context(), e.s.addr, e.data, update); err != nil || got == update {
			t.Fatalf("goes on from %q %v", got, err)
		}
		f, err := lockProfile(e.data)
		if err == nil {
			_ = f.Close()
		}
		return err == nil
	}
	e.s.turns.mu.Lock()
	e.s.turns.byID["turn-working"] = &turn{ID: "turn-working"}
	e.s.turns.mu.Unlock()
	if stepsDown() {
		t.Fatal("the shell stepped down under a turn")
	}
	e.s.turns.mu.Lock()
	delete(e.s.turns.byID, "turn-working")
	e.s.turns.mu.Unlock()
	if !stepsDown() {
		t.Fatal("the old version goes on")
	}
}

// The Start menu entry the setup made is renamed, again after a setup makes
// it anew, and the uninstaller is told its name; a program no setup installed
// renames nothing.
func TestRenameShortcut(t *testing.T) {
	programs, dir := t.TempDir(), t.TempDir()
	write := func(p string) {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(programs, identity.This.Name+".lnk"))
	if err := renameShortcut(programs, dir, "Kontoret"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(programs, "Kontoret.lnk")); err == nil {
		t.Fatal("renamed without its setup")
	}
	write(filepath.Join(dir, "unins000.exe"))
	pin := fmt.Sprintf("%x", sha256.Sum256([]byte("x")))
	if err := os.WriteFile(filepath.Join(dir, "start-menu-sha256"), []byte(pin), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := renameShortcut(programs, dir, "Kontoret"); err != nil {
		t.Fatal(err)
	}
	only := func(want string) {
		t.Helper()
		entries, _ := os.ReadDir(programs)
		if len(entries) != 1 || entries[0].Name() != want {
			t.Fatalf("entries: %v, want only %s", entries, want)
		}
		if b, _ := os.ReadFile(filepath.Join(dir, nameFile)); strings.TrimSuffix(want, ".lnk") != string(b) { //nolint:gosec // the test's own folder
			t.Fatalf("the uninstaller is told %q", b)
		}
	}
	only("Kontoret.lnk")
	write(filepath.Join(programs, identity.This.Name+".lnk")) // a setup that updated it
	if err := renameShortcut(programs, dir, "Kontoret"); err != nil {
		t.Fatal(err)
	}
	only("Kontoret.lnk")
	if err := renameShortcut(programs, dir, "Robot"); err != nil {
		t.Fatal(err)
	}
	only("Robot.lnk")
	other := filepath.Join(programs, "Other.lnk")
	if err := os.WriteFile(other, []byte("another program"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := renameShortcut(programs, dir, "Other"); err == nil {
		t.Fatal("accepted an unrelated shortcut")
	}
	if b, _ := os.ReadFile(other); string(b) != "another program" { //nolint:gosec // test fixture
		t.Fatalf("changed another shortcut: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, nameFile)); string(b) != "Robot" { //nolint:gosec // test fixture
		t.Fatalf("recorded a name we do not own: %q", b)
	}
	if err := os.WriteFile(filepath.Join(dir, nameFile), []byte("Other"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := renameShortcut(programs, dir, "New"); err != nil || exists(filepath.Join(programs, "New.lnk")) {
		t.Fatal("trusted the recorded name without checking the shortcut")
	}
}

// The menu entry's Name is the name, when the entry runs this program.
func TestRenameMenuEntry(t *testing.T) {
	file := filepath.Join(t.TempDir(), identity.This.Program+".desktop")
	entry := "[Desktop Entry]\nType=Application\nName=Office\nComment=Office, in your browser\nExec=\"/home/p/.local/opt/office/office\" open\n"
	if err := os.WriteFile(file, []byte(entry), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := renameMenuEntry(file, "/elsewhere/office", "Kontoret"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(file); string(b) != entry { //nolint:gosec // the test's own folder
		t.Fatal("another program's entry renamed")
	}
	if err := renameMenuEntry(file, "/home/p/.local/opt/office/office", "Kontoret"); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(entry, "Name=Office", "Name=Kontoret", 1)
	if b, _ := os.ReadFile(file); string(b) != want { //nolint:gosec // the test's own folder
		t.Fatalf("entry: %s", b)
	}
}

// On Linux the installer's menu entry runs the launcher beside the program,
// and takes the name; one that runs the program itself doesn't.
func TestNameTheMenuEntry(t *testing.T) {
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		t.Skip("the menu entry is Linux's")
	}
	share := t.TempDir()
	t.Setenv("XDG_DATA_HOME", share)
	dir := filepath.Join(share, "applications")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, identity.This.Program+".desktop")
	n := &namer{data: t.TempDir(), exe: "/home/p/.local/opt/office/" + identity.This.Program}
	for _, runs := range []string{identity.This.Program, identity.This.Window} {
		entry := "[Desktop Entry]\nType=Application\nName=Office\nExec=\"/home/p/.local/opt/office/" + runs + "\" open %u\n"
		if err := os.WriteFile(file, []byte(entry), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := n.give("Kontoret"); err != nil {
			t.Fatal(err)
		}
		want := entry
		if runs == identity.This.Window {
			want = strings.Replace(entry, "Name=Office", "Name=Kontoret", 1)
		}
		if b, _ := os.ReadFile(file); string(b) != want { //nolint:gosec // the test's own folder
			t.Fatalf("an entry that runs %s: %s", runs, b)
		}
	}
}

// The person names the shell; an app can't, nor read its name.
func TestShellName(t *testing.T) {
	e := newShell(t)
	e.s.namer.exe, e.s.namer.app = "", "" // the test's program is installed nowhere
	if res, b := e.do("GET", "/shell/name", "", nil); res.StatusCode != 200 || b != `{"name":"`+identity.This.Name+`","named":false}`+"\n" {
		t.Fatalf("name: %d %q", res.StatusCode, b)
	}
	if res, b := e.do("PUT", "/shell/name", `{"name":"a/b"}`, nil); res.StatusCode != 422 || !strings.Contains(b, "can't have") {
		t.Fatalf("a name with a slash: %d %s", res.StatusCode, b)
	}
	if res, b := e.do("PUT", "/shell/name", `{"name":" Kontoret "}`, nil); res.StatusCode != 200 || !strings.Contains(b, `"Kontoret"`) {
		t.Fatalf("named: %d %s", res.StatusCode, b)
	}
	if e.s.namer.Name() != "Kontoret" || !e.s.namer.Named() {
		t.Fatal("the name isn't kept")
	}
	app := map[string]string{"Authorization": "Bearer " + e.s.appToken("demo"), "Host": strings.TrimPrefix(e.s.appOrigin("demo"), "http://")}
	for _, m := range []string{"GET", "PUT"} {
		if res, _ := e.do(m, "/shell/name", `{"name":"Mine"}`, app); res.StatusCode != 404 {
			t.Fatalf("an app's %s: %d", m, res.StatusCode)
		}
	}
	if e.s.namer.Name() != "Kontoret" {
		t.Fatal("an app named it")
	}
	if runtime.GOOS != "windows" { // where it is installed, something else has the name, or is the menu entry
		dir := t.TempDir()
		t.Setenv("XDG_DATA_HOME", dir)
		e.s.namer.exe, e.s.namer.app = filepath.Join(dir, "x"), filepath.Join(dir, "x.app")
		for _, taken := range []string{"Stua.app", filepath.Join("applications", identity.This.Program+".desktop")} {
			if err := os.MkdirAll(filepath.Join(dir, taken), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		if res, b := e.do("PUT", "/shell/name", `{"name":"Stua"}`, nil); res.StatusCode != 200 || !strings.Contains(b, `"error"`) || e.s.namer.Name() != "Stua" {
			t.Fatalf("a name the icon doesn't take: %d %s", res.StatusCode, b)
		}
	}
	file := filepath.Join(e.data, "name")
	if err := errors.Join(os.Remove(file), os.Mkdir(file, 0o700)); err != nil {
		t.Fatal(err)
	}
	if res, b := e.do("PUT", "/shell/name", `{"name":"Boden"}`, nil); res.StatusCode != 500 || !strings.Contains(b, `"error"`) {
		t.Fatalf("a name that can't be kept: %d %s", res.StatusCode, b)
	}
}

// An app's folder is one plain name, never a path.
func TestFolderNames(t *testing.T) {
	s := &shell{data: t.TempDir()}
	for _, name := range []string{"goal-1", "Mappe på Sogn", "a.b"} {
		if _, err := s.folder("demo", name, true); err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}
	for _, name := range []string{"", ".", "..", "a/b", `a\b`, "a\x00b", strings.Repeat("x", 129)} {
		if _, err := s.folder("demo", name, false); err == nil {
			t.Errorf("%q was taken", name)
		}
	}
	if _, err := s.folder("../x", "goal-1", false); err == nil {
		t.Error("an app that isn't one")
	}
}

func TestMenuEntryOwnership(t *testing.T) {
	dir := t.TempDir()
	exe := "/opt/apps 100%/$x/y\\z/\"quote/office-apps"
	line := `Exec="/opt/apps 100%%/\\$x/y\\\\z/\\"quote/office-apps" open %u`
	const header = "[Desktop Entry]\nName=Office\nName[nb]=Office\n"
	const actions = "\n[Desktop Action Open]\nName=Office\nExec=another\n"
	for _, test := range []struct {
		entry string
		owned bool
	}{
		{header + line + actions, true},
		{header + strings.Replace(line, "office-apps", "office-apps-other", 1), false},
		{header + "Exec=other " + line, false},
		{header + line + "\nExec=other", false},
		{header + line + "\n[Desktop Entry]\nName=another", false},
		{header + "Exec=other\n[Desktop Action Open]\n" + line, false},
	} {
		file := filepath.Join(dir, identity.This.Program+".desktop")
		if err := os.WriteFile(file, []byte(test.entry), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := renameMenuEntry(file, exe, "New"); err != nil {
			t.Fatal(err)
		}
		want := test.entry
		if test.owned {
			want = strings.Replace(want, "Name=Office", "Name=New", 1)
		}
		if b, err := os.ReadFile(file); err != nil || string(b) != want { //nolint:gosec // desktop entry in this test’s temporary directory
			t.Fatalf("desktop changed unexpectedly: %q %v", b, err)
		}
	}
	target, linked := filepath.Join(dir, "source.desktop"), filepath.Join(dir, "link.desktop")
	if err := os.WriteFile(target, []byte(header+line), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, linked); err != nil {
		t.Skip("cannot create a symlink here")
	}
	if err := renameMenuEntry(linked, exe, "New"); err == nil {
		t.Fatal("accepted linked launcher")
	}
	if b, err := os.ReadFile(target); err != nil || string(b) != header+line { //nolint:gosec // target in this test's temporary directory
		t.Fatalf("renamed link target: %v", err)
	}
}
