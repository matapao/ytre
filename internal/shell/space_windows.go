package shell

import (
	"math"
	"syscall"
	"unsafe"
)

var diskFreeSpace = syscall.NewLazyDLL("kernel32.dll").NewProc("GetDiskFreeSpaceExW")

// freeSpace is how many bytes this account may still write on dir's disk, and
// false when the disk doesn't say. No disk here has a set number of files.
func freeSpace(dir string) (n, files uint64, known bool) {
	path, err := syscall.UTF16PtrFromString(dir)
	if err != nil {
		return 0, 0, false
	}
	var free uint64
	ok, _, _ := diskFreeSpace.Call(uintptr(unsafe.Pointer(path)), uintptr(unsafe.Pointer(&free)), 0, 0) //nolint:gosec // G103: a NUL-ended string and the number the API writes, both kept until the call returns.
	return free, math.MaxUint64, ok != 0
}
