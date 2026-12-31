package shell

// The files a service answers a turn's calls with, kept in the turn's folder.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"
)

var errNotAName = errors.New("that isn't a name a file here can have")

// saveInFolder writes file in dir by name, a path in it, and gives the path it
// got: a file that is there stays, and the new one gets a number.
func (s *shell) saveInFolder(dir, name string, file []byte) (string, error) {
	name = path.Clean(name)
	if name == "." || notServed(name) || strings.Contains(name, "\x00") || strings.Count(name, "/") >= maxAppDepth {
		return "", errNotAName
	}
	if err := s.room(s.data, uint64(len(file)), onePath); err != nil {
		return "", s.withoutPath(err)
	}
	root, err := confinedRoot(dir)
	if err != nil {
		return "", errors.New("the folder can't be opened")
	}
	defer func() { _ = root.Close() }()
	for up := path.Dir(name); up != "."; up = path.Dir(up) { // a link could lead to a hidden folder
		if fi, err := root.Lstat(up); err == nil && !fi.IsDir() {
			return "", errNotAName
		}
	}
	if err := root.MkdirAll(path.Dir(name), 0o700); err != nil {
		return "", s.withoutPath(err)
	}
	ext := path.Ext(name)
	stem, at := strings.TrimSuffix(name, ext), name
	for n := 2; ; n++ {
		f, err := root.OpenFile(at, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if errors.Is(err, fs.ErrExist) {
			at = fmt.Sprintf("%s (%d)%s", stem, n, ext)
			continue
		}
		if err != nil {
			return "", s.withoutPath(err)
		}
		_, err = f.Write(file)
		if err = errors.Join(err, f.Close()); err != nil {
			_ = root.Remove(at)
			return "", s.withoutPath(err)
		}
		return at, nil
	}
}
