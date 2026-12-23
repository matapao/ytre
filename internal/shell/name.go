package shell

// The shell's name, as the person calls it on their computer: the
// distribution's until they name it in its settings. The name is kept in the
// data folder and given to what the person finds the shell by, where its installer put
// it: the macOS app (its folder's name, which Finder, Spotlight and Launchpad
// show), the Windows Start menu entry and the Linux menu entry. Whatever it is
// called, an installer finds the shell by what never changes: its AppId on
// Windows, its link and its menu entry's file on Linux. As an installer puts
// back its own entry, by its own name, each start gives it the person's again.
// On a Mac an update is an app of its own beside the one the person named, and
// takes its place as it opens (TakePlace).

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/matapao/ytre/internal/identity"
)

// fileName is what a file's name may be on every system the shell runs on.
var fileName = regexp.MustCompile(`^[^/\\:*?"<>|\p{Cc}]+$`)

// DefaultName is the shell's name until the person names it.
var DefaultName = identity.This.Name

// nameFile is the file in the program's folder, beside the program, that
// tells the Windows uninstaller the Start menu entry's name.
const nameFile = "start-menu-name"

// namer gives the shell's name to where it is installed. Its places are found
// once, from the program's path as it started; the macOS app's moves with it.
type namer struct {
	mu   sync.Mutex
	data string
	exe  string // the program, as it started
	app  string // macOS: the .app it is in, or ""
}

func newNamer(data string) *namer {
	n := &namer{data: data}
	if exe, err := os.Executable(); err == nil {
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
		n.exe = exe
		n.app = appBundleOf(exe)
	}
	return n
}

// whereNow is where exe, the program as it started, is now: the macOS app it is
// in has moved if the person named it since.
func (n *namer) whereNow(exe string) string {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.app == "" {
		return exe
	}
	return filepath.Join(n.app, "Contents", "Helpers", filepath.Base(exe))
}

// appBundleOf is the .app a program in its Contents/Helpers is, or "".
func appBundleOf(exe string) string {
	helpers := filepath.Dir(exe)
	contents := filepath.Dir(helpers)
	app := filepath.Dir(contents)
	if filepath.Base(helpers) != "Helpers" || filepath.Base(contents) != "Contents" || !strings.HasSuffix(app, ".app") {
		return ""
	}
	return app
}

// checkName is the name as it is kept, or why it can't be one: what a file
// name may be on each system, a line of its own, at most 60 characters.
func checkName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("the name is empty")
	}
	if utf8.RuneCountInString(name) > 60 {
		return "", errors.New("the name is longer than 60 characters")
	}
	if strings.HasPrefix(name, ".") || strings.HasSuffix(name, ".") {
		return "", errors.New("the name starts or ends with a dot")
	}
	if !fileName.MatchString(name) {
		return "", errors.New(`the name has / \ : * ? " < > | or a control character, which a file's name can't have`)
	}
	return name, nil
}

// Name is the shell's name, as the person named it.
func (n *namer) Name() string {
	b, err := os.ReadFile(filepath.Join(n.data, "name"))
	if err != nil {
		return DefaultName
	}
	if name, err := checkName(string(b)); err == nil {
		return name
	}
	return DefaultName
}

// Named says whether the person has named it, even as it was.
func (n *namer) Named() bool {
	return exists(filepath.Join(n.data, "name"))
}

// Set keeps a name checkName took, then gives it to where the shell is
// installed: whether it is kept, and why it isn't, or why that didn't take it.
func (n *namer) Set(name string) (kept bool, err error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if err := writeAtomic(filepath.Join(n.data, "name"), []byte(name+"\n")); err != nil {
		return false, err
	}
	return true, n.give(name)
}

// Apply gives the kept name to where the shell is installed, as it starts:
// none until the person names it.
func (n *namer) Apply() error {
	if !n.Named() {
		return nil
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.give(n.Name())
}

// give names what the person finds the shell by, on this system.
func (n *namer) give(name string) error {
	switch runtime.GOOS {
	case "darwin":
		if n.app == "" {
			return nil
		}
		app, err := renameApp(n.app, name)
		if err == nil {
			n.app = app
		}
		return err
	case "windows":
		programs := os.Getenv("APPDATA")
		if n.exe == "" || programs == "" {
			return nil
		}
		return renameShortcut(filepath.Join(programs, "Microsoft", "Windows", "Start Menu", "Programs"), filepath.Dir(n.exe), name)
	default:
		if n.exe == "" {
			return nil
		}
		apps := os.Getenv("XDG_DATA_HOME")
		if apps == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return err
			}
			apps = filepath.Join(home, ".local", "share")
		}
		// The menu entry runs the launcher beside the program.
		launcher := filepath.Join(filepath.Dir(n.exe), identity.This.Window)
		return renameMenuEntry(filepath.Join(apps, "applications", identity.This.Program+".desktop"), launcher, name)
	}
}

// renameApp moves the macOS app to <name>.app beside it, and is where it is
// now. An app installed for every user is in /Applications, which only an
// administrator changes: the person renames it in Finder.
func renameApp(app, name string) (string, error) {
	to := filepath.Join(filepath.Dir(app), name+".app")
	if to == app {
		return app, nil
	}
	// A Mac's folder finds the app itself by a name in other letters' case.
	if _, err := os.Lstat(to); err == nil && !same(app, to) {
		return app, fmt.Errorf("%s is already there: name it otherwise", to)
	}
	if err := os.Rename(app, to); err != nil {
		if errors.Is(err, fs.ErrPermission) {
			return app, fmt.Errorf("%s is installed for every user, so only an administrator renames it: rename it in Finder", app)
		}
		return app, err
	}
	return to, nil
}

// TakePlace puts an update of the macOS app where the app the person named
// is. An installer leaves it beside that one, by the distribution's own name,
// and the old version would stay. program is the one that serves, in the app
// that was opened, and the result is where it is from then on. The shell that
// runs steps down for it, unless it has work to finish.
func TakePlace(ctx context.Context, addr, data, program string) (string, error) {
	update := appBundleOf(program)
	named := filepath.Join(filepath.Dir(update), (&namer{data: data}).Name()+".app")
	if filepath.Base(update) != DefaultName+".app" || same(update, named) || !ownApp(named) {
		return program, nil
	}
	if err := replaceApp(named, update); err != nil {
		slog.Warn("the update isn't put in the app's place", "app", named, "err", err)
		return program, nil
	}
	return filepath.Join(named, "Contents", "Helpers", filepath.Base(program)), askToStepDown(ctx, addr, data)
}

// bundleID is a macOS app's id in its Info.plist, as an installer's build
// writes it.
var bundleID = regexp.MustCompile(`<key>CFBundleIdentifier</key>\s*<string>([^<]*)</string>`)

// ownApp says whether app is a macOS app of this distribution: the folder
// itself, never a link to one, with the distribution's bundle id.
func ownApp(app string) bool {
	if st, err := os.Lstat(app); err != nil || !st.IsDir() {
		return false
	}
	info, err := os.ReadFile(filepath.Join(app, "Contents", "Info.plist")) //nolint:gosec // an app beside this one, read for its id alone
	id := bundleID.FindSubmatch(info)
	return err == nil && id != nil && string(id[1]) == identity.This.Bundle
}

// replaceApp puts the macOS app update where app is. The old one is set aside
// by a name that is no app's, comes back when the update can't take its place,
// and is removed once it has. An app that only an administrator removes is
// left there, where it opens nothing.
func replaceApp(app, update string) error {
	aside := fmt.Sprintf("%s (replaced %s)", strings.TrimSuffix(app, ".app"), time.Now().Format("2006-01-02 15.04.05"))
	if err := os.Rename(app, aside); err != nil {
		return err
	}
	if err := os.Rename(update, app); err != nil {
		return errors.Join(err, os.Rename(aside, app))
	}
	if err := os.RemoveAll(aside); err != nil {
		slog.Warn("the replaced app is left", "folder", aside, "err", err)
	}
	return nil
}

// renameShortcut names the Start menu entry the installer made (DefaultName.lnk)
// or the one named before, in the person's own Start menu, and tells the
// uninstaller its name, in the program's folder (dir).
func renameShortcut(programs, dir, name string) error {
	if !exists(filepath.Join(dir, "unins000.exe")) {
		return nil // not installed by its setup: no entry of its own
	}
	// Setup checks the target and arguments and records the shortcut's exact bytes.
	// A changed or replaced link is no longer ours to move or remove.
	pin, err := os.ReadFile(filepath.Join(dir, "start-menu-sha256")) //nolint:gosec // fixed setup receipt beside the program
	if err != nil {
		return err
	}
	name, err = checkName(name)
	if err != nil {
		return err
	}
	menu, err := os.OpenRoot(programs)
	if err != nil {
		return err
	}
	defer func() { _ = menu.Close() }()
	to := name + ".lnk"
	ours := func(path string) bool {
		st, e := menu.Lstat(path)
		if e != nil || !st.Mode().IsRegular() || st.Size() > 1<<20 {
			return false
		}
		data, e := menu.ReadFile(path)
		return e == nil && strings.EqualFold(string(pin), fmt.Sprintf("%x", sha256.Sum256(data)))
	}
	if _, err := menu.Lstat(to); err == nil && !ours(to) {
		return fmt.Errorf("%s already belongs to another program", to)
	}
	from := []string{DefaultName + ".lnk"}
	if b, err := os.ReadFile(filepath.Join(dir, nameFile)); err == nil { //nolint:gosec // fixed name beside the installed executable
		if before, err := checkName(string(b)); err == nil && before != DefaultName {
			from = append(from, before+".lnk")
		}
	}
	for _, f := range from {
		if strings.EqualFold(f, to) || !ours(f) {
			continue
		}
		if !ours(to) {
			// Link fails atomically if anything else claimed the name after our check.
			if err := menu.Link(f, to); err != nil {
				return err
			}
		}
		if err := menu.Remove(f); err != nil {
			return err
		}
	}
	if !ours(to) {
		return nil // no verified shortcut to rename
	}
	return os.WriteFile(filepath.Join(dir, nameFile), []byte(name), 0o600)
}

// desktopExec matches desktop_quote in the Linux installer. Backslashes
// escape once in the desktop entry and once in the quoted argument.
func desktopExec(exe string) string {
	escape := strings.NewReplacer(`\`, `\\\\`, `"`, `\\"`, "`", "\\\\`", "$", `\\$`, "%", "%%")
	return `Exec="` + escape.Replace(exe) + `" open`
}

// renameMenuEntry names the entry when its single main section runs exe.
// Action entries, translated names and entries for other programs are left
// alone.
func renameMenuEntry(file, exe, name string) error {
	root, err := confinedRoot(filepath.Dir(file))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	entry := filepath.Base(file)
	fi, err := root.Lstat(entry)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() || fi.Size() > 1<<20 {
		return errors.New("unexpected desktop entry")
	}
	b, err := root.ReadFile(entry)
	if err != nil {
		return err
	}
	lines := strings.Split(string(b), "\n")
	want := desktopExec(exe)
	inMain, found, ours := false, false, false
	index := -1
	for i, line := range lines {
		l := strings.TrimSpace(line)
		if strings.HasPrefix(l, "[") {
			inMain = l == "[Desktop Entry]"
			if inMain && found {
				return nil
			}
			found = found || inMain
			continue
		}
		if !inMain {
			continue
		}
		key, _, ok := strings.Cut(l, "=")
		if !ok {
			continue
		}
		switch strings.TrimSpace(key) {
		case "Exec":
			// The original launcher had no %u.
			if ours || (l != want && l != want+" %u") {
				return nil
			}
			ours = true
		case "Name":
			if index >= 0 {
				return nil
			}
			index = i
		}
	}
	if !ours || index < 0 || lines[index] == "Name="+name {
		return nil
	}
	lines[index] = "Name=" + name
	if current, err := root.Lstat(entry); err != nil || !os.SameFile(fi, current) {
		return errors.New("the launcher changed")
	}
	return atomicUpload(root, entry, strings.NewReader(strings.Join(lines, "\n")))
}

// nameRoutes: the person's alone, never an app's.
func (s *shell) nameRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /shell/name", s.personal(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"name": s.namer.Name(), "named": s.namer.Named()})
	}))
	mux.HandleFunc("PUT /shell/name", s.personal(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name string `json:"name"`
		}
		if !readObject(w, r, 4<<10, &body) {
			return
		}
		name, err := checkName(body.Name)
		if err != nil {
			writeJSON(w, 422, map[string]any{"error": err.Error()})
			return
		}
		kept, err := s.namer.Set(name)
		if !kept {
			writeJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		// The name is kept even when its icon on the computer can't take it (an app only an administrator
		// renames): the person is told why.
		answer := map[string]any{"name": name}
		if err != nil {
			answer["error"] = err.Error()
		}
		writeJSON(w, 200, answer)
	}))
}
