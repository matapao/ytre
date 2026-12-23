package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/matapao/ytre/internal/identity"
)

// A browser from the snap store, the default one on some Linux systems, reads
// and writes nothing in the hidden folders of the home folder. The data folder
// is in one, with the open page and the window's profile.

var (
	// snapEntries has the menu entries of snaps, and no others.
	snapEntries = "/var/lib/snapd/desktop/applications"
	// snapWait is how long a browser may take to use the page once it was
	// asked to open it.
	snapWait = 2 * time.Minute
)

// startsSnap says whether the program at path is a snap, or a script that
// starts one.
func startsSnap(path string) bool {
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return false
	}
	if filepath.Base(real) == "snap" {
		return true
	}
	f, err := os.Open(real)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	head, _ := io.ReadAll(io.LimitReader(f, 4<<10))
	return bytes.HasPrefix(head, []byte("#!")) && bytes.Contains(head, []byte("/snap/bin/"))
}

// snapIsDefault says whether the system's opener gives a page to a snap.
func snapIsDefault(ctx context.Context, env []string) bool {
	if _, err := os.Stat(snapEntries); err != nil {
		return false
	}
	cmd := exec.CommandContext(ctx, "xdg-mime", "query", "default", "text/html")
	cmd.Env = env
	out, err := cmd.Output()
	entry := strings.TrimSpace(string(out))
	if err != nil || entry == "" || filepath.Base(entry) != entry {
		return false
	}
	_, err = os.Stat(filepath.Join(snapEntries, entry))
	return err == nil
}

// lend copies the open page into the home folder itself, for the account
// alone, and says where. The copy goes once the page was used, as the shell
// then writes a new one. opened, called with what opening gave, waits for that
// as long as snapWait, or takes the copy away at once when nothing opened.
func lend(ctx context.Context, page string) (copied string, opened func(error), err error) {
	u, err := url.Parse(page)
	if err != nil {
		return "", nil, err
	}
	b, err := os.ReadFile(u.Path)
	if err != nil {
		return "", nil, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", nil, err
	}
	f, err := os.CreateTemp(home, identity.This.Program+"-*.html")
	if err != nil {
		return "", nil, err
	}
	_, err = f.Write(b)
	if err = errors.Join(err, f.Close()); err != nil {
		return "", nil, errors.Join(err, os.Remove(f.Name()))
	}
	ctx, stop := context.WithCancel(ctx)
	gone := make(chan struct{})
	go func() {
		defer close(gone)
		defer func() { _ = os.Remove(f.Name()) }()
		look := time.NewTicker(200 * time.Millisecond)
		defer look.Stop()
		for {
			if now, err := os.ReadFile(u.Path); err != nil || !bytes.Equal(now, b) {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-look.C:
			}
		}
	}()
	return (&url.URL{Scheme: "file", Path: f.Name()}).String(), func(err error) {
		if err == nil {
			select {
			case <-gone:
			case <-time.After(snapWait):
			}
		}
		stop()
		<-gone
	}, nil
}
