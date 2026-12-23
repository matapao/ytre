package shell

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"github.com/matapao/ytre/internal/web"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Keep all opens relative to the directory handle. A public file may not
// name a hidden entry or a symlink, even one pointing inside the app.
func confinedRoot(dir string) (*os.Root, error) {
	st, err := os.Lstat(dir) //nolint:gosec // inspect the directory itself before opening a root and verifying its identity
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return nil, fs.ErrPermission
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	now, err := root.Stat(".")
	if err != nil || !os.SameFile(st, now) {
		_ = root.Close()
		return nil, fs.ErrPermission
	}
	return root, nil
}

func appFile(root *os.Root, rel string) (*os.File, error) {
	if notServed(rel) {
		return nil, fs.ErrPermission
	}
	return treeFile(root, rel)
}

// treePath says whether treeFile opens anything by rel: a path this system may
// have, and no other reads as a longer one.
func treePath(rel string) bool {
	return fs.ValidPath(rel) && filepath.IsLocal(filepath.FromSlash(rel)) && !strings.Contains(rel, "\\")
}

// notServed says whether no address serves rel, or what it holds: an app has
// the same files on each system, and Windows has no name with a colon.
func notServed(rel string) bool { return dotted(rel) || !treePath(rel) || strings.Contains(rel, ":") }

// walkFiles calls do with each folder and plain file under root, by its slash
// path, a folder before what it holds. Links are left out, wherever they
// lead, and so is anything else that isn't a plain file, and what a name that
// leftOut says holds: notServed for an app's own files.
func walkFiles(root *os.Root, leftOut func(name string) bool, do func(rel string, d fs.DirEntry) error) error {
	return fs.WalkDir(root.FS(), ".", func(rel string, d fs.DirEntry, err error) error {
		switch {
		case err != nil || rel == ".":
			return err
		case d.IsDir() && leftOut(d.Name()):
			return fs.SkipDir
		case !d.IsDir() && (!d.Type().IsRegular() || leftOut(d.Name())):
			return nil
		}
		return do(rel, d)
	})
}

// treeFile opens rel, a plain file under root. Each folder on the way is
// opened once, from the one above it, and is no link.
func treeFile(root *os.Root, rel string) (*os.File, error) {
	if !treePath(rel) {
		return nil, fs.ErrPermission
	}
	dir := root
	defer func() {
		if dir != root {
			_ = dir.Close()
		}
	}()
	for {
		part, rest, more := strings.Cut(rel, "/")
		st, err := dir.Lstat(part)
		if err != nil {
			return nil, err
		}
		if !more {
			if !st.Mode().IsRegular() {
				return nil, fs.ErrPermission
			}
			f, err := dir.Open(part)
			if err != nil {
				return nil, err
			}
			now, err := f.Stat()
			if err != nil || !os.SameFile(st, now) {
				_ = f.Close()
				return nil, fs.ErrPermission
			}
			return f, nil
		}
		if !st.IsDir() {
			return nil, fs.ErrPermission
		}
		next, err := dir.OpenRoot(part)
		if err != nil {
			return nil, err
		}
		if dir != root {
			_ = dir.Close()
		}
		dir, rel = next, rest
		if now, err := dir.Stat("."); err != nil || !os.SameFile(st, now) {
			return nil, fs.ErrPermission
		}
	}
}

// The user may choose the profile directory. Its credentials and grants
// must be regular files there, including when recovering a failed save.
func readProfileFile(file string) ([]byte, error) {
	root, err := os.OpenRoot(filepath.Dir(file))
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	return readRegular(root, filepath.Base(file), -1)
}

func readAppFile(dir, rel string) ([]byte, error) {
	if notServed(rel) {
		return nil, fs.ErrPermission
	}
	return readConfined(dir, rel, -1)
}

// Stored app data, session markers and device grants may not use a
// symlink for either the directory itself or an entry inside it.
var errFileTooLarge = errors.New("file is too large")

// readLimit reads r to its end, or fails if it holds more than limit bytes.
func readLimit(r io.Reader, limit int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if int64(len(b)) > limit {
		return nil, errFileTooLarge
	}
	return b, err
}

func readStored(file string, limit int64) ([]byte, error) {
	return readConfined(filepath.Dir(file), filepath.Base(file), limit)
}

func readConfined(dir, rel string, limit int64) ([]byte, error) {
	root, err := confinedRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	return readRegular(root, rel, limit)
}

func readRegular(root *os.Root, rel string, limit int64) ([]byte, error) {
	f, err := treeFile(root, rel)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	if limit < 0 {
		return io.ReadAll(f)
	}
	return readLimit(f, limit)
}

func writeStored(file string, b []byte) error {
	root, err := confinedRoot(filepath.Dir(file))
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	return atomicUpload(root, filepath.Base(file), bytes.NewReader(b))
}

// Locked bytes are checked in memory. Never reopen a checked file by path.
func (s *shell) serveAppFile(w http.ResponseWriter, r *http.Request, id string) {
	if app, known := s.origin(r); !known || app != id {
		http.NotFound(w, r)
		return
	}
	// A staged revision may still roll back. Hold the publication
	// barrier until the validated bytes or open file are pinned, never
	// while streaming the response to a slow reader.
	revMu.RLock()
	release := sync.OnceFunc(revMu.RUnlock)
	defer release()
	rel := servedPath(r.URL.Path, id)
	dir := appDir(s.data, id)
	if rel == "" || strings.HasSuffix(rel, "/") {
		rel += "index.html"
	}
	root, err := confinedRoot(dir)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer func() { _ = root.Close() }()
	if !dotted(rel) && fs.ValidPath(rel) {
		if st, err := root.Lstat(rel); err == nil && st.IsDir() {
			w.Header().Set("Location", "./"+url.PathEscape(filepath.Base(rel))+"/")
			w.WriteHeader(http.StatusMovedPermanently)
			return
		}
	}
	f, err := appFile(root, rel)
	if err != nil {
		if readSums(s.data, id)[rel] != "" {
			refuseChanged(w, r)
		} else {
			http.NotFound(w, r)
		}
		return
	}
	defer func() { _ = f.Close() }()
	app, ok := s.verifiedApp(id)
	if !ok {
		refuseChanged(w, r)
		return
	}
	if sandboxed(root, app, rel) {
		var framers []string
		if home, _ := r.Context().Value(framerKey{}).(string); home != "" {
			framers = append(framers, home)
		}
		web.SandboxedFile(w.Header(), framers...)
	}
	s.appPolicy(w.Header(), r, id)
	web.NoSniff(w.Header())
	var content io.ReadSeeker = f
	if metaOf(s.data, id).Locked {
		b, err := io.ReadAll(f)
		sum := sha256.Sum256(b)
		if err != nil || hex.EncodeToString(sum[:]) != readSums(s.data, id)[rel] {
			refuseChanged(w, r)
			return
		}
		content = bytes.NewReader(b)
	}
	release()
	http.ServeContent(w, r, rel, time.Time{}, content)
}

// atomicUpload writes one of the shell's own files, as writeAtomic does.
func atomicUpload(root *os.Root, p string, r io.Reader) error {
	return uploadIf(root, p, r, nil)
}

var errUploadRevoked = errors.New("upload permission changed")

// writing begins the name of each file this run of the program hasn't written
// whole yet (uploadIf, writeAtomic). begun is such a name, of any run or of a
// released version's upload. begunOwn is what released versions' other writers,
// and internal/gates, name theirs: it goes for the shell's own folders alone, as
// a file in an app's can have such a name.
var (
	writing  = ".writing-" + randID()[:8] + "-"
	begun    = regexp.MustCompile(`^\.writing-([0-9a-f]{32}|[0-9a-f]{8}-.+)$`)
	begunOwn = regexp.MustCompile(`^\.(log|reach-v1|rules|token|webapps-installation|[a-z0-9.-]+\.(creds|json|pem|revoked))-[0-9]+$`)
)

// withoutPath is err as an app's page or an AI chat is told it: what went wrong
// with a file, not where the data folder is, which the log has.
func (s *shell) withoutPath(err error) error {
	told := strings.ReplaceAll(err.Error(), filepath.Clean(s.data)+string(filepath.Separator), "")
	if told == err.Error() {
		return err
	}
	slog.Warn("a page or a chat was refused", "err", err)
	return errors.New(told)
}

// clearUploads removes what earlier runs hadn't written whole in the folders of
// the apps. They can hold any number of files, so it runs while the shell
// serves. What can't be read is left.
func clearUploads(ctx context.Context, data string) {
	for _, dir := range []string{"apps", "folders"} {
		root, err := confinedRoot(filepath.Join(data, dir))
		if err != nil {
			continue
		}
		_ = fs.WalkDir(root.FS(), ".", func(rel string, d fs.DirEntry, err error) error {
			name := path.Base(rel)
			switch {
			case err != nil || rel == ".":
			case d.IsDir() && dotted(name):
				return fs.SkipDir
			case d.Type().IsRegular() && begun.MatchString(name) && !strings.HasPrefix(name, writing):
				if err := root.Remove(filepath.FromSlash(rel)); err != nil {
					slog.Warn("could not remove what was half written", "err", err)
				}
			}
			return ctx.Err()
		})
		_ = root.Close()
	}
}

func uploadIf(root *os.Root, p string, r io.Reader, allowed func() bool) error {
	if err := root.MkdirAll(filepath.Dir(p), 0700); err != nil {
		return err
	}
	tmp := filepath.Join(filepath.Dir(p), writing+randID())
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	// A page can add many files to a folder, and a power cut takes only those
	// it just added. What replaces a file could take that one with it.
	if _, before := root.Lstat(p); err == nil && (allowed == nil || !errors.Is(before, fs.ErrNotExist)) {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err == nil && allowed != nil && !allowed() {
		err = errUploadRevoked
	}
	if err == nil {
		err = root.Rename(tmp, p)
	}
	if err != nil {
		_ = root.Remove(tmp)
	}
	return err
}

// Require the same readable entry page the server would open before
// replacing the files of an existing app.
func entryPage(dir string) error {
	root, err := confinedRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	f, err := appFile(root, "index.html")
	if err != nil {
		return errors.New("the app needs a readable index.html")
	}
	return f.Close()
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
