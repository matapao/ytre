package shell

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// fakePrograms plays the launcher: it starts no program, and keeps what it
// was asked to start and open.
type fakePrograms struct {
	opens         bool // whether a window opens
	windows, tabs []string
	home          string // the address given with the last window
	served        [][]string
	serve         func(args []string) error
}

func (f *fakePrograms) Server() string { return "" }

func (f *fakePrograms) Serve(args, _ []string, _ *os.File) error {
	f.served = append(f.served, args)
	if f.serve == nil {
		return errors.New("no shell is started in this test")
	}
	return f.serve(args)
}

func (f *fakePrograms) Window(_, page, home string) bool {
	f.home = home
	f.windows = append(f.windows, page)
	return f.opens
}

func (f *fakePrograms) Browse(page string) error {
	f.tabs = append(f.tabs, page)
	return nil
}

// Opening gives a window, or else the default browser, the open page and
// what it opens on, and never the token or a secret.
func TestOpenGivesTheOpenPage(t *testing.T) {
	e := newShell(t)
	file := filepath.Join(t.TempDir(), "sample.webapp")
	if err := os.WriteFile(file, zipOf(t, map[string]string{"app.json": `{"id":"sample"}`, "index.html": "sample"}), 0600); err != nil {
		t.Fatal(err)
	}
	const link = "webapps:example?query=test&fragment=#place"
	for _, tc := range []struct {
		window, opens bool
		app, what     string
	}{
		{true, true, "demo", ""},
		{true, false, "", ""},
		{false, false, "demo", link},
		{true, false, "", file},
	} {
		t.Setenv("WEBAPPS_SHELL_APPROVER_TOKEN", e.token)
		p := &fakePrograms{opens: tc.opens}
		if err := Open(t.Context(), e.s.addr, e.data, tc.app, tc.what, tc.window, p); err != nil {
			t.Fatal(err)
		}
		var raw string
		switch {
		case len(p.served) != 0:
			t.Fatal("started a shell beside the one that answers")
		case tc.window && tc.opens && len(p.windows) == 1 && len(p.tabs) == 0:
			raw = p.windows[0]
		case tc.window && !tc.opens && len(p.windows) == 1 && len(p.tabs) == 1 && p.tabs[0] == p.windows[0]:
			raw = p.tabs[0]
		case !tc.window && len(p.windows) == 0 && len(p.tabs) == 1:
			raw = p.tabs[0]
		default:
			t.Fatalf("windows %v, tabs %v", p.windows, p.tabs)
		}
		if want, err := OpenPage(e.data); err != nil || raw != want {
			t.Fatalf("expected the open page, got %q", raw)
		}
		// What it opens on is in the page, which the account alone reads.
		_, then := readOpening(t, e)
		params, err := url.ParseQuery(then)
		if err != nil || params.Get("app") != tc.app {
			t.Fatalf("bad parameters: %q", then)
		}
		switch tc.what {
		case link:
			if params.Get("add") != link {
				t.Fatalf("the link didn't go along: %q", then)
			}
		case file:
			if params.Get("offer") == "" {
				t.Fatal("no private package offer")
			}
		}
	}
	if err := Open(t.Context(), e.s.addr, e.data, "shell", "", true, &fakePrograms{}); err == nil {
		t.Fatal("opened on the shell's own id as an app")
	}
}

// The app installed from the window opens in its place while it can sign in,
// and nothing else is to be opened.
func TestOpenInstalled(t *testing.T) {
	e := newShell(t)
	home := func(app string) string {
		t.Helper()
		t.Setenv("WEBAPPS_SHELL_APPROVER_TOKEN", e.token)
		p := &fakePrograms{opens: true}
		if err := Open(t.Context(), e.s.addr, e.data, app, "", true, p); err != nil {
			t.Fatal(err)
		}
		return p.home
	}
	pair := func(window bool) {
		t.Helper()
		now := time.Now()
		_, got := e.s.browserReply(browserRequest{Op: "start"}, now)
		p, _ := got.(map[string]string)
		if status, _ := e.s.browserReply(browserRequest{Op: "approve", Code: p["code"], Window: window}, now); status != 200 {
			t.Fatal("not approved")
		}
		if status, _ := e.s.browserReply(browserRequest{Op: "poll", Pending: p["pending"]}, now); status != 200 {
			t.Fatal("not paired")
		}
	}
	pair(false)
	if got := home(""); got != "" {
		t.Fatalf("opened an app that can't sign in: %q", got)
	}
	pair(true)
	pair(true)
	if got := home(""); got != "http://"+e.s.addr+"/" {
		t.Fatalf("the installed app: %q", got)
	}
	if got := home("demo"); got != "" {
		t.Fatalf("what is to be opened was lost: %q", got)
	}
	if raw, _ := readProfileFile(filepath.Join(e.data, "browsers.json")); strings.Count(string(raw), `"digest"`) != 2 {
		t.Fatalf("each pairing of the window is kept: %s", raw)
	}
	if status, _ := e.s.browserReply(browserRequest{Op: "start"}, time.Now()); status != 200 || home("") == "" {
		t.Fatal("another browser's start ended the window's pairing")
	}
	if status, _ := e.s.browserReply(browserRequest{Op: "start", Window: true}, time.Now()); status != 200 || home("") != "" {
		t.Fatal("an app that lost its key is opened again")
	}
	pair(true)
	if windowSignsIn(e.data, e.token, time.Now().Add(91*24*time.Hour)) || windowSignsIn(e.data, randID(), time.Now()) {
		t.Fatal("signs in after its time, or with another token")
	}
}

// With no shell at the address, the launcher is asked to start one, and the
// page opens once it answers.
func TestOpenStartsTheShell(t *testing.T) {
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	data := filepath.Join(t.TempDir(), "data")
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil && !errors.Is(err, context.Canceled) {
			t.Error(err)
		}
	})
	p := &fakePrograms{serve: func(args []string) error {
		if !slices.Equal(args, []string{"serve", "-addr", addr, "-data", data}) {
			return fmt.Errorf("started with %v", args)
		}
		go func() { done <- Serve(ctx, Options{Addr: addr, Data: data}) }()
		return nil
	}}
	if err := Open(t.Context(), addr, data, "", "", false, p); err != nil {
		t.Fatal(err)
	}
	if len(p.served) != 1 || len(p.tabs) != 1 {
		t.Fatalf("served %v, tabs %v", p.served, p.tabs)
	}
	if b, err := os.ReadFile(filepath.Join(data, openPageFile)); err != nil || !strings.Contains(string(b), "#launch=") { //nolint:gosec // G304: the test's own data folder
		t.Fatalf("the started shell wrote no open page: %v", err)
	}
}

func TestWindowIsolation(t *testing.T) {
	data := filepath.Join(t.TempDir(), "My apps")
	if err := os.Mkdir(data, 0700); err != nil {
		t.Fatal(err)
	}
	dir := WindowProfile(data, "account-a", "chrome")
	if dir == "" || filepath.Dir(dir) != data || WindowProfile(data, "account-a", "chrome") != dir {
		t.Fatal("missing private persistent profile")
	}
	for _, other := range []string{WindowProfile(data, "account-b", "chrome"), WindowProfile(data, "account-a", "edge"), WindowProfile(t.TempDir(), "account-a", "chrome")} {
		if other == "" || other == dir {
			t.Fatal("reused another account, browser or shell's profile")
		}
	}
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), dir); err != nil {
		if runtime.GOOS == "windows" {
			t.Skip("symlink creation unavailable")
		}
		t.Fatal(err)
	}
	if WindowProfile(data, "account-a", "chrome") != "" {
		t.Fatal("followed a browser profile link")
	}
}
