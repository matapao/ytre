// Command launcher opens a profile of ytre for the person at the computer. It
// starts the program that serves, which is beside it, when no shell answers,
// and opens the profile's open page in a window of its own, or else in the
// default browser.
//
//	launcher [-browser] [-app ID] [-addr A] [-data D] [file or link]
//
// A file or a link (a .webapp, a link of the distribution's scheme) opens on
// what it offers, to install at the person's word. A distribution builds it
// as its window program, under the name in its identity (internal/identity).
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"

	"github.com/matapao/ytre/internal/identity"
	"github.com/matapao/ytre/internal/shell"
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))
	if err := open(context.Background(), os.Args[1:]); err != nil {
		slog.Error("open failed", "err", err) // on a Mac, the droplet shows it
		shell.ShowError(err)
		showError(context.Background(), err)
		os.Exit(1)
	}
}

func open(ctx context.Context, args []string) error {
	if len(args) > 0 && args[0] == "open" {
		args = args[1:] // the installers write it in every icon, file type and link
	}
	fs := flag.NewFlagSet(identity.This.Window, flag.ContinueOnError)
	addr := fs.String("addr", identity.This.Address, "the shell's address")
	data := fs.String("data", shell.DefaultData(), "the shell's data folder")
	app := fs.String("app", "", "the id of an installed app to open, in place of the shell's first page")
	browser := fs.Bool("browser", false, "use the default browser instead of a window of its own")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 1 {
		return errors.New(identity.Say("open one file or link at a time"))
	}
	server, err := beside(identity.This.Program)
	if err != nil {
		return err
	}
	if server, err = shell.TakePlace(ctx, *addr, *data, server); err != nil {
		return err
	}
	return shell.Open(ctx, *addr, *data, *app, fs.Arg(0), !*browser, programs{ctx: ctx, server: server})
}

// beside is the program of that name in this one's folder.
func beside(name string) (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	p := filepath.Join(filepath.Dir(exe), name)
	if st, err := os.Stat(p); err != nil || !st.Mode().IsRegular() {
		return "", errors.New(identity.Say("{product} is incomplete: install it again"))
	}
	return p, nil
}
