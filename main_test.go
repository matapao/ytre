package main

import (
	"context"
	"errors"
	"flag"
	"strings"
	"testing"
	"time"

	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
)

func TestFlagOrder(t *testing.T) {
	for _, tc := range []struct {
		args    []string
		file    string
		browser bool
	}{
		{[]string{"folder", "-data", "profile"}, "folder", false},
		{[]string{"-data=profile", "--", "-folder"}, "-folder", false},
		{[]string{"-", "-data=profile"}, "-", false},
		{[]string{"-browser", "-data", "profile", "--", "-data=other"}, "-data=other", true},
		{[]string{"-data=profile", "-browser", "--", "webapps:example"}, "webapps:example", true},
		{[]string{"-browser", "-data", "profile", "--", "notes.webapp"}, "notes.webapp", true},
		{[]string{"webapps:example", "-data=profile", "-browser"}, "webapps:example", true},
	} {
		fs := flag.NewFlagSet("test", flag.ContinueOnError)
		data := fs.String("data", "", "")
		browser := fs.Bool("browser", false, "")
		if err := fs.Parse(reorder(tc.args)); err != nil || fs.NArg() != 1 || fs.Arg(0) != tc.file || *data != "profile" || *browser != tc.browser {
			t.Errorf("wrong flag order %v", tc.args)
		}
	}
}

func TestGatewayRejectsIncompleteZone(t *testing.T) {
	for _, extra := range [][]string{{"-zone", "example.org"}, {"-cert", "cert", "-key", "key"}, {"-key", "key"}, {"-cert", "cert"}, {"-zone", "example.org", "-key", "key"}, {"-zone", "example.org", "-cert", "cert"}, {"extra"}} {
		args := append([]string{"-hub", "invalid", "-creds", "missing", "-route", "name=host"}, extra...)
		if err := gateway(args); err == nil || !strings.Contains(err.Error(), "usage:") {
			t.Errorf("accepted %v: %v", extra, err)
		}
	}
}

// The gateway and the enrollment service end when their connection to the hub is closed for good.
func TestClosedHubEndsTheProgram(t *testing.T) {
	hub, err := server.NewServer(&server.Options{Host: "127.0.0.1", Port: -1, NoLog: true, NoSigs: true})
	if err != nil {
		t.Fatal(err)
	}
	go hub.Start()
	t.Cleanup(hub.Shutdown)
	if !hub.ReadyForConnections(5 * time.Second) {
		t.Fatal("the hub did not start")
	}
	err = atHub(hub.ClientURL(), "", nil, func(ctx context.Context, nc *nats.Conn) error {
		nc.Close()
		select {
		case <-ctx.Done():
		case <-time.After(5 * time.Second):
			t.Error("it goes on without a hub")
		}
		return nil
	})
	if !errors.Is(err, nats.ErrConnectionClosed) {
		t.Errorf("it ended with %v", err)
	}
}
