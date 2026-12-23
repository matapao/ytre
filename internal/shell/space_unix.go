//go:build !windows

package shell

import "syscall"

// freeSpace is how many bytes this account may still write on dir's disk, and
// false when the disk doesn't say.
func freeSpace(dir string) (uint64, bool) {
	var st syscall.Statfs_t
	if syscall.Statfs(dir, &st) != nil {
		return 0, false
	}
	return st.Bavail * uint64(max(st.Bsize, 0)), true
}
