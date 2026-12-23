//go:build !windows

package shell

import (
	"math"
	"syscall"
)

// freeSpace is how many bytes this account may still write on dir's disk, and
// how many files it may still make there: the most there is where a disk has no
// set number of them. It is false when the disk doesn't say.
func freeSpace(dir string) (n, files uint64, known bool) {
	var st syscall.Statfs_t
	if syscall.Statfs(dir, &st) != nil {
		return 0, 0, false
	}
	files = math.MaxUint64
	if st.Files > lastFiles { // one without says 0, or as an exFAT disk on a Mac 1, with none free
		files = st.Ffree
	}
	return st.Bavail * uint64(max(st.Bsize, 0)), files, true
}
