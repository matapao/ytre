package shell

// The last of the disk. A full disk stops more than what filled it: no app
// saves, none can be deleted, and the shell doesn't start. So what is written
// with nobody asking for it (by an app's page, by an AI chat, or as a backup
// after a change) stops while some of the disk is free. What the person does,
// and what the shell itself needs, may use all of it.

import (
	"errors"
	"io"
	"net/http"
)

// lastOfDisk is how much of the disk they leave free, and lastFiles how many
// files on a disk that has a set number of them: as many as an app may have.
const (
	lastOfDisk = 256 << 20
	lastFiles  = maxAppEntries
)

var errNoRoom = errors.New("the computer's disk is nearly full")

// room says whether n more bytes may be written in dir with nobody asking
// for it. A backup may fill a disk of its own, so the disk with the data
// folder has to be short, too. A disk that doesn't say what is free has room.
func (s *shell) room(dir string, n uint64) error {
	for _, at := range []string{dir, s.data} {
		if free, files, known := freeSpace(at); !known || free >= s.reserve+n && files >= s.reserveFiles {
			return nil
		}
	}
	return errNoRoom
}

// roomFor is room in the data folder for what r writes: an app's page keeps
// to it, the person doesn't.
func (s *shell) roomFor(r *http.Request) func(n uint64) error {
	if callerOf(r) == "" {
		return func(uint64) error { return nil }
	}
	return func(n uint64) error { return s.room(s.data, n) }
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
