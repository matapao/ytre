package shell

// The history an app had before versions: a git repository whose git folder
// is revisions/<id>, made by an earlier release. It becomes versions once, the
// first time the app's history is read, and is left as it was: this release
// only reads it, and the next has no git.

import (
	"bytes"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/go-git/go-billy/v5/osfs"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/cache"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/storage/filesystem"
)

// maxCommits is the most of an old history that becomes versions.
const maxCommits = 100_000

// convertHistory makes the app's git history its versions, once. A history
// that can't be read starts again from the app as it is, and the repository
// stays. revMu is held.
func convertHistory(profile, data, id string) error {
	dir := revDir(data, id)
	if _, err := os.Lstat(filepath.Join(dir, "log")); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if _, err := os.Lstat(filepath.Join(dir, "HEAD")); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	lines, err := gitHistory(profile, dir)
	if err != nil {
		slog.Warn("versions: the history from before can't be read, and starts again", "app", id, "err", err)
		lines = nil
	}
	return writeLog(filepath.Join(dir, "log"), lines)
}

// gitHistory is the repository in dir as versions: each commit from the first
// to the newest, by first parents, with its message and time, its files kept
// as blobs in profile. Dot entries and links are left out, as a version has
// none, and a commit that changed only them is no version.
func gitHistory(profile, dir string) ([]logLine, error) {
	repo, err := git.Open(filesystem.NewStorage(osfs.New(dir), cache.NewObjectLRUDefault()), nil)
	if err != nil {
		return nil, err
	}
	ref, err := repo.Head()
	if errors.Is(err, plumbing.ErrReferenceNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	c, err := repo.CommitObject(ref.Hash())
	if err != nil {
		return nil, err
	}
	chain := []*object.Commit{c}
	for c.NumParents() > 0 && len(chain) < maxCommits {
		if c, err = c.Parent(0); err != nil {
			break // a history cut short starts where it can be read
		}
		chain = append(chain, c)
	}
	slices.Reverse(chain)
	kept := map[plumbing.Hash]entry{} // each git blob, once
	var lines []logLine
	var before []entry
	for _, c := range chain {
		files, err := c.Files()
		if err != nil {
			return nil, err
		}
		var entries []entry
		err = files.ForEach(func(f *object.File) error {
			if !fs.ValidPath(f.Name) || dotted(f.Name) || f.Mode != filemode.Regular && f.Mode != filemode.Executable && f.Mode != filemode.Deprecated {
				return nil
			}
			e, ok := kept[f.Hash]
			if !ok {
				r, err := f.Reader()
				if err != nil {
					return err
				}
				e.SHA256, e.Size, err = putBlob(profile, r)
				_ = r.Close()
				if err != nil {
					return err
				}
				kept[f.Hash] = e
			}
			e.Path = f.Name
			entries = append(entries, e)
			return nil
		})
		if err != nil {
			return nil, err
		}
		m, version := manifestOf(entries)
		if n := len(lines); n > 0 && lines[n-1].Version == version {
			continue
		}
		if _, _, err := putBlob(profile, bytes.NewReader(m)); err != nil {
			return nil, err
		}
		lines = append(lines, logLine{Version: version, Message: strings.TrimSpace(c.Message), At: c.Author.When.UTC(), Files: len(changesBetween(before, entries))})
		before = entries
	}
	return lines, nil
}
