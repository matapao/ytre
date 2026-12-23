package shell

// The last of the disk. A full disk stops more than what filled it: no app
// saves, none can be deleted, and the shell doesn't start. So what is written
// with nobody asking for it (by an app's page, by an AI chat, or as a backup
// after a change) stops while some of the disk is free. What the person does,
// and what the shell itself needs, may use all of it.

import (
	"errors"
	"io"
	"io/fs"
	"net/http"
	"strings"
)

// lastOfDisk is how much of the disk they leave free, and lastFiles how many
// files on a disk that has a set number of them: as many as an app may have.
const (
	lastOfDisk = 256 << 20
	lastFiles  = maxAppEntries
)

var errNoRoom = errors.New("the computer's disk is nearly full")

// onePath is how many files and folders writing one file makes at most: it and
// the folders on its path.
const onePath = 2 * maxAppDepth

// room says whether n more bytes, in so many more files and folders, may be
// written in dir with nobody asking for it. A backup may fill a disk of its own,
// so the disk with the data folder has to be short, too. A disk that doesn't say
// what is free has room.
func (s *shell) room(dir string, n, files uint64) error {
	for _, at := range []string{dir, s.data} {
		if free, freeFiles, known := s.free(at); !known || free >= lastOfDisk+n && freeFiles >= lastFiles+files {
			return nil
		}
	}
	return errNoRoom
}

// roomForChange is room for what an AI chat's change to app id writes before it
// takes the app's place: a copy of the app, and the new files there and among its
// versions'. An app of an earlier release has no version yet, and gets one of all
// it has first.
func (s *shell) roomForChange(id string, made bool, files []deployFile) error {
	var n, many uint64
	if !made {
		n, many = sizeOf(appDir(s.data, id))
		if head(s.data, id) == "" {
			n, many = 2*n, 2*many
		}
	}
	for _, f := range files {
		n += 2 * uint64(len(f.Text))
		many += 2 + uint64(strings.Count(f.Path, "/")) //nolint:gosec // G115: a count is no less than 0
	}
	return s.room(s.data, n, many)
}

// sizeOf is how many bytes the app in dir has, and how many files and folders,
// as far as it can be read.
func sizeOf(dir string) (n, files uint64) {
	root, err := confinedRoot(dir)
	if err != nil {
		return 0, 0
	}
	defer func() { _ = root.Close() }()
	_ = walkFiles(root, notServed, func(_ string, d fs.DirEntry) error {
		files++
		if info, err := d.Info(); err == nil && !d.IsDir() {
			n += uint64(max(info.Size(), 0))
		}
		return nil
	})
	return n, files
}

// roomFor is room in the data folder for what r writes: an app's page keeps
// to it, the person doesn't.
func (s *shell) roomFor(r *http.Request) func(n uint64) error {
	if callerOf(r) == "" {
		return func(uint64) error { return nil }
	}
	return func(n uint64) error { return s.room(s.data, n, onePath) }
}

// whileRoom reads for as long as there is room for more.
type whileRoom struct {
	io.Reader
	room func(n uint64) error
}

func (w whileRoom) Read(b []byte) (int, error) {
	if err := w.room(uint64(len(b))); err != nil {
		return 0, err
	}
	return w.Reader.Read(b)
}
