package shell

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// An update can replace the app alone or the app, document and folders.
// Only locally derived paths are used in recovery. The journal also covers
// the versions log's length, verification record and app settings. Blobs are
// immutable. An interrupted commit may leave blobs no version names, but it
// must not move the newest version. A journal from an earlier release has no
// Log, and History says if the history folder was there: if not, it goes.
type checkpoint struct {
	Had     []bool
	Meta    appMeta
	Seal    []byte
	History bool   `json:",omitempty"` // an earlier release's Folder
	Log     *int64 `json:",omitempty"` // -1 for none
	Folder  bool   `json:",omitempty"` // the history's folder was there
}

func transactionPaths(data, id string) []string {
	return append(targets(data, id), revDir(data, id))
}

func saveCheckpoint(data, id string, had []bool) (checkpoint, error) {
	settings, err := readMetaChecked(data)
	if err != nil {
		return checkpoint{}, err
	}
	cp := checkpoint{Had: had, Meta: settings[id]}
	cp.Seal, err = os.ReadFile(sealFile(data, id))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return cp, err
	}
	if len(had) == 4 {
		return cp, nil
	} // the complete old history moves aside
	if cp.Folder, err = existsForSwap(revDir(data, id)); err != nil {
		return cp, err
	}
	n, err := logLength(data, id)
	cp.Log = &n
	return cp, err
}

func (cp checkpoint) restore(data, id string) error {
	if len(cp.Had) != 4 {
		switch {
		case cp.Log == nil && cp.History:
		case cp.Log == nil || !cp.Folder:
			if err := removeTree(revDir(data, id)); err != nil {
				return err
			}
		default:
			if err := restoreLog(data, id, *cp.Log); err != nil {
				return err
			}
		}
	}
	if cp.Seal == nil {
		if err := unseal(data, id); err != nil {
			return err
		}
	} else if err := writeAtomic(sealFile(data, id), cp.Seal); err != nil {
		return err
	}
	return setMeta(data, id, func(m *appMeta) { *m = cp.Meta })
}

func targets(data, id string) []string {
	return []string{appDir(data, id), filepath.Join(data, "folders", id), filepath.Join(data, "state", id+".json")}
}
func journal(data, id string) string { return filepath.Join(data, "transactions", id+".json") }

// The transaction renames entries inside the profile. A redirected parent
// directory must not put someone else's files in the path of a deletion.
func checkDeletePaths(data, id string) error {
	for _, file := range append(transactionPaths(data, id), journal(data, id), sealFile(data, id)) {
		info, err := os.Lstat(filepath.Dir(file))
		if !errors.Is(err, fs.ErrNotExist) && (err != nil || !info.IsDir()) {
			return fs.ErrPermission
		}
	}
	return nil
}

// errDeleteCleanup: an app is deleted, and its files are not all gone. No app
// takes its id while they are in the way.
var errDeleteCleanup = errors.New("deleted app awaits file cleanup")

// A committed deletion can only move forward. Keep the journal until no copy is
// in the way, then retain only the fact that this id was previously used. left
// says that files stay on the disk until a later start.
func finishDeletion(data, id string) (left bool, err error) {
	err = checkDeletePaths(data, id)
	if err == nil {
		left, err = removePrevious(data, id)
	}
	if err == nil {
		file := journal(data, id)
		err = os.Rename(file, file+".deleted")
	}
	if err != nil {
		return true, fmt.Errorf("%w: %w", errDeleteCleanup, err)
	}
	return left, nil
}

// removePrevious removes what a committed change moved aside, as much of it as
// can be.
func removePrevious(data, id string) (left bool, err error) {
	for _, p := range transactionPaths(data, id) {
		stays, e := clearAway(data, p+".previous")
		left, err = left || stays, errors.Join(err, e)
	}
	return left, err
}

// clearAway removes p. What can't be removed, as with a file the person locked,
// goes whole where each start tries again (clearAside), and left says so.
func clearAway(data, p string) (left bool, err error) {
	if err = removeTree(p); err == nil {
		return false, nil
	}
	to, moved := aside(data)
	if moved == nil {
		moved = moveWhole(p, filepath.Join(to, "old"))
	}
	if moved != nil {
		return true, errors.Join(err, moved)
	}
	slog.Warn("files left for the next start", "err", err)
	return true, nil
}

// aside is an empty folder to put together what is to become an app in. The
// caller removes it, and a start those of a shell that stopped before it did.
func aside(data string) (string, error) {
	all := filepath.Join(data, "offers")
	if err := os.MkdirAll(all, 0o700); err != nil {
		return "", err
	}
	return os.MkdirTemp(all, "")
}

// clearAside removes what a shell that stopped had put together, in aside's
// folder and where earlier versions did it, and what it hadn't written whole
// among its own files. What can't be removed is left for the next start.
func clearAside(data string) {
	names := []string{"offers"}
	for _, old := range []string{".copy-*", ".deploying-*", ".new-*", ".restore-*", ".webview-*", "apps/.installing-*", "apps/.restoring-*"} {
		found, _ := fs.Glob(os.DirFS(data), old)
		names = append(names, found...)
	}
	for _, name := range names {
		if err := removeTree(filepath.Join(data, filepath.FromSlash(name))); err != nil {
			slog.Warn("could not remove what was left aside", "err", err)
		}
	}
	for _, dir := range []string{"", "remote/", "remote/root/", "revisions/*/", "seals/", "sessions/", "state/", "transactions/"} {
		found, _ := fs.Glob(os.DirFS(data), dir+".*-*")
		for _, name := range found {
			file, base := filepath.Join(data, filepath.FromSlash(name)), path.Base(name)
			if st, err := os.Lstat(file); err != nil || !st.Mode().IsRegular() || !begun.MatchString(base) && !begunOwn.MatchString(base) {
				continue
			}
			if err := os.Remove(file); err != nil {
				slog.Warn("could not remove what was half written", "err", err)
			}
		}
	}
}

// moveWhole renames what an app has at from. Windows moves no folder with an
// open file in it, and a page or a virus scanner may be reading one: there it
// is tried again for a little while.
func moveWhole(from, to string) error {
	err := os.Rename(from, to)
	for start := time.Now(); err != nil && runtime.GOOS == "windows" && time.Since(start) < 3*time.Second; err = os.Rename(from, to) {
		time.Sleep(100 * time.Millisecond)
	}
	return err
}

func existsForSwap(p string) (bool, error) {
	_, err := os.Lstat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// flushTree puts the file p, or each file in the folder p, on the disk, a few at
// once. A journal that says they took effect outlasts a power cut, so they have
// to as well. Files that were flushed before take next to no time.
func flushTree(p string) error {
	files, done := make(chan string), make(chan error, 8)
	for range cap(done) {
		go func() {
			var first error
			for file := range files {
				f, err := os.OpenFile(file, os.O_RDWR, 0) //nolint:gosec // a file the shell put in a folder of its own
				if err == nil {
					err = errors.Join(f.Sync(), f.Close())
				}
				first = cmp.Or(first, err)
			}
			done <- first
		}()
	}
	err := filepath.WalkDir(p, func(file string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			files <- file
		}
		return err
	})
	close(files)
	for range cap(done) {
		err = errors.Join(err, <-done)
	}
	return err
}

func replaceAll(data, id string, src []string, finish func() error) error {
	if !appID.MatchString(id) || len(src) != 1 && len(src) != 3 && len(src) != 4 {
		return fs.ErrInvalid
	}
	for _, source := range src {
		if source == "" {
			continue
		}
		if err := flushTree(source); err != nil {
			return err
		}
	}
	if err := recoverUpdate(data, id); err != nil {
		return err
	}
	dest := transactionPaths(data, id)[:len(src)]
	had := make([]bool, len(src))
	for i, p := range dest {
		ok, err := existsForSwap(p)
		if err != nil {
			return err
		}
		had[i] = ok
		if _, err := clearAway(data, p+".previous"); err != nil {
			return err
		}
	}
	file := journal(data, id)
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		return err
	}
	cp, err := saveCheckpoint(data, id, had)
	if err != nil {
		return err
	}
	b, err := json.Marshal(cp)
	if err != nil {
		return err
	}
	if err := writeAtomic(file, b); err != nil {
		return err
	}
	fail := func(err error) error { return errors.Join(err, recoverUpdate(data, id)) }
	for i, source := range src {
		p := dest[i]
		if had[i] {
			if err := moveWhole(p, p+".previous"); err != nil {
				return fail(err)
			}
		}
		if source != "" {
			if err := moveWhole(source, p); err != nil {
				return fail(err)
			}
		}
	}
	if err := finish(); err != nil {
		return fail(err)
	}
	if len(src) == 4 && src[0] == "" {
		if err := writeAtomic(file, []byte("deleted")); err != nil {
			return fail(err)
		}
		left, err := finishDeletion(data, id)
		forgetBlobs(data, had)
		if err == nil && left {
			err = errDeleteCleanup
		}
		return err
	}
	// Committed: the journal now says what is left to do, and recovery does it.
	// A new folder in place of the app's, with its history kept: what the old
	// one held that is no app's is set aside with that history.
	next := committed
	if len(src) < 4 && src[0] != "" && had[0] {
		next = committedAside
	}
	if err := writeAtomic(file, []byte(next)); err != nil {
		return fail(err)
	}
	if err := finishUpdate(data, id, next); err != nil {
		slog.Warn(errLeftToRemove.Error(), "app", id, "err", err)
	}
	forgetBlobs(data, had)
	return nil
}

// A committed update's journal: what is left is to remove the old files,
// after setting aside what the app's old folder held that is no app's.
const (
	committed      = "committed"
	committedAside = "committed, set aside"
)

// errLeftToRemove: an update took effect, and its old files are in the way. Its
// app works, and its next update waits until they are gone.
var errLeftToRemove = errors.New("an update took effect, and its old files are left to remove")

// finishUpdate finishes a committed update, and can be run again.
func finishUpdate(data, id, state string) error {
	err := checkDeletePaths(data, id)
	if err == nil && state == committedAside {
		apps, old := filepath.Split(appDir(data, id) + ".previous")
		writable(apps, old)
		if setAside(data, id, apps+old) != nil { // a file the person locked moves only with its folder
			err = moveAside(data, id, apps, []string{old})
		}
	}
	if err == nil {
		_, err = removePrevious(data, id)
	}
	if err == nil {
		err = os.Remove(journal(data, id))
	}
	if err != nil {
		return fmt.Errorf("%w: %w", errLeftToRemove, err)
	}
	return nil
}

// forgetBlobs removes what only a history that went, as a whole, named.
func forgetBlobs(data string, had []bool) {
	if len(had) == 4 && had[3] {
		tidyBlobs(data)
	}
}

// tidyBlobs is collectBlobs where a history it can't read must stop nothing
// else: every blob stays then, and why is logged.
func tidyBlobs(data string) {
	if err := collectBlobs(data); err != nil {
		slog.Warn("versions: blobs no version names stay", "err", err)
	}
}

func recoverUpdate(data, id string) error {
	file := journal(data, id)
	b, err := os.ReadFile(file) //nolint:gosec // fixed journal directory and validated app id
	if errors.Is(err, fs.ErrNotExist) {
		// Even losing apps.json between a deletion and a fresh install must
		// never revive the original browser origin or its credentials.
		if deleted, err := existsForSwap(file + ".deleted"); err != nil {
			return err
		} else if deleted && metaOf(data, id) == (appMeta{}) {
			return setMeta(data, id, func(m *appMeta) { m.Installation = randID() })
		}
		return nil
	}
	if err != nil {
		return err
	}
	switch string(b) {
	case "deleted":
		_, err := finishDeletion(data, id)
		return err
	case committed, committedAside:
		return finishUpdate(data, id, string(b))
	}
	var cp checkpoint
	legacy := len(b) > 0 && b[0] == '['
	if legacy {
		err = json.Unmarshal(b, &cp.Had)
	} else {
		err = json.Unmarshal(b, &cp)
	}
	had := cp.Had
	if err != nil || len(had) != 1 && len(had) != 3 && (legacy || len(had) != 4) {
		return fmt.Errorf("invalid recovery record for %s", id)
	}
	for i, p := range transactionPaths(data, id)[:len(had)] {
		previous := p + ".previous"
		ok, err := existsForSwap(previous)
		if err != nil {
			return err
		}
		if !ok && had[i] {
			continue
		}
		if _, err := clearAway(data, p); err != nil {
			return err
		}
		if ok {
			if err := moveWhole(previous, p); err != nil {
				return err
			}
		}
	}
	if !legacy {
		if err := cp.restore(data, id); err != nil {
			return err
		}
	}
	if err := os.Remove(file); err != nil {
		return err
	}
	return nil
}

func recoverUpdates(data string) error {
	entries, err := os.ReadDir(filepath.Join(data, "transactions"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		if id, ok := strings.CutSuffix(e.Name(), ".json"); ok && appID.MatchString(id) {
			if err := recoverUpdate(data, id); errors.Is(err, errLeftToRemove) || errors.Is(err, errDeleteCleanup) {
				slog.Warn("files left for the next start", "app", id, "err", err)
			} else if err != nil {
				return err
			}
		}
	}
	return nil
}
