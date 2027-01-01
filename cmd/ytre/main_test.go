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
		args []string
		from string
	}{
		{[]string{"folder", "-data", "profile"}, "folder"},
		{[]string{"-data", "profile", "folder"}, "folder"},
		{[]string{"-id", "notes", "https://apps.example", "-data=profile"}, "https://apps.example"},
		{[]string{"-data=profile", "--", "-folder"}, "-folder"},
		{[]string{"-data", "profile", "--", "-data=other"}, "-data=other"},
		{[]string{"-", "-data=profile"}, "-"},
	} {
		fs := flag.NewFlagSet("test", flag.ContinueOnError)
		data := fs.String("data", "", "")
		_ = fs.String("id", "", "")
		if err := fs.Parse(reorder(tc.args)); err != nil || fs.NArg() != 1 || fs.Arg(0) != tc.from || *data != "profile" {
			t.Errorf("wrong flag order %v", tc.args)
		}
	}
}

// Settings that don't go together are refused before the gateway reaches for the hub or a file.
func TestGatewayRejectsIncompleteSettings(t *testing.T) {
	tls := []string{"-cert", "cert", "-key", "key"}
	control := append([]string{"-control", "-connector-zone", "c.example.org"}, tls...)
	for _, given := range [][]string{
		{},
		tls,
		{"-route", "name=host", "extra"},
		{"-route", "name=host", "-hub-cert", "cert"},
		append([]string{"-route", "name=host"}, tls...),
		append([]string{"-zone", "example.org"}, tls...),
		{"-pair", "pair.example.org"},
		{"-pair", "pair.example.org", "-key", "key"},
		{"-pair", "pair.example.org", "-cert", "cert"},
		append([]string{"-connector-zone", "c.example.org"}, tls...),
		append([]string{"-control"}, tls...),
		append([]string{"-route", "name=host"}, control...),
		append([]string{"-client-cert", "cert"}, control...),
		append([]string{"-zone", "example.org", "-client-cert", "cert", "-client-key", "key"}, tls...),
	} {
		if err := gateway(append([]string{"-hub", "invalid", "-creds", "missing"}, given...)); err == nil || !strings.Contains(err.Error(), "usage:") {
			t.Errorf("accepted %v: %v", given, err)
		}
	}
	// These go on to what they name, which isn't there.
	for _, given := range [][]string{{"-zone", "example.org"}, append([]string{"-zone", "example.org", "-pair", "pair.example.org"}, tls...), control} {
		if err := gateway(append([]string{"-hub", "invalid", "-creds", "missing"}, given...)); err == nil || strings.Contains(err.Error(), "usage:") {
			t.Errorf("refused %v: %v", given, err)
		}
	}
}

// The gateway and the enrollment service end, with the reason, when their connection to the hub is closed for good, as
// it is once the hub has refused their sign-in twice.
func TestClosedHubEndsTheProgram(t *testing.T) {
	hub, err := server.NewServer(&server.Options{Host: "127.0.0.1", Port: -1, NoLog: true, NoSigs: true, Username: "gateway", Password: "gateway"})
	if err != nil {
		t.Fatal(err)
	}
	go hub.Start()
	t.Cleanup(hub.Shutdown)
	if !hub.ReadyForConnections(5 * time.Second) {
		t.Fatal("the hub did not start")
	}
	for password, c := range map[string]struct {
		serve func(*nats.Conn)
		why   error
	}{
		"gateway": {(*nats.Conn).Close, nats.ErrConnectionClosed},
		"another": {func(*nats.Conn) {}, nats.ErrAuthorization},
	} {
		opts := []nats.Option{nats.UserInfo("gateway", password), nats.ReconnectWait(time.Millisecond), nats.ReconnectJitter(0, 0)}
		err = atHub(hub.ClientURL(), "", opts, func(ctx context.Context, nc *nats.Conn) error {
			c.serve(nc)
			select {
			case <-ctx.Done():
			case <-time.After(5 * time.Second):
				t.Errorf("signed in with %s, it goes on without a hub", password)
			}
			return nil
		})
		if !errors.Is(err, c.why) {
			t.Errorf("signed in with %s, it ended with %v", password, err)
		}
	}
}
