package shell

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// WindowProfile is the folder in data where browser keeps the window's
// profile for account, made if it isn't there, or "" when it can't be one:
// a child of data alone, never a link or a shared folder. rest.go tells an
// open window by it.
func WindowProfile(data, account, browser string) string {
	abs, err := filepath.Abs(data)
	if err != nil || account == "" || strings.HasPrefix(abs, `\\`) {
		return ""
	}
	root, err := confinedRoot(abs)
	if err != nil {
		return ""
	}
	defer func() { _ = root.Close() }()
	key := sha256.Sum256([]byte(account))
	dir := fmt.Sprintf("%s%s-%x", windowPrefix, browser, key[:12])
	if err := root.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
		return ""
	}
	st, err := root.Lstat(dir)
	if err != nil || !st.IsDir() || runtime.GOOS != "windows" && st.Mode().Perm()&0077 != 0 {
		return ""
	}
	return filepath.Join(abs, dir)
}

// windowPrefix begins the name of every window's profile folder.
const windowPrefix = "window-"
