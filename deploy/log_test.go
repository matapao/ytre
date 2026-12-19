package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/matapao/ytre/internal/hubconfig"
	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
)

// hubLog is the NATS server's log, a line at a time.
type hubLog chan string

func (l hubLog) line(format string, v ...any) { l <- fmt.Sprintf(format, v...) }

func (l hubLog) Noticef(format string, v ...any) { l.line(format, v...) }
func (l hubLog) Warnf(format string, v ...any)   { l.line(format, v...) }
func (l hubLog) Errorf(format string, v ...any)  { l.line(format, v...) }
func (l hubLog) Fatalf(format string, v ...any)  { l.line(format, v...) }
func (l hubLog) Debugf(string, ...any)           {}
func (l hubLog) Tracef(string, ...any)           {}

// What the hub logs of one connection names its address, and is what the
// service file leaves out of the journal.
func TestHubLogAddresses(t *testing.T) {
	unit, err := os.ReadFile("nats-server.service")
	check(t, err)
	m := regexp.MustCompile(`(?m)^LogFilterPatterns=~(.+)$`).FindSubmatch(unit)
	if m == nil {
		t.Fatal("the service keeps every line")
	}
	left := regexp.MustCompile(string(m[1]))

	out := filepath.Join(t.TempDir(), "lab")
	check(t, issue(out, "infra.example", "", "", "", true, false))
	opts, err := server.ProcessConfigFile(filepath.Join(out, "nats", "nats.conf"))
	check(t, err)
	opts.Port, opts.HTTPPort, opts.NoSigs = -1, 0, true
	ns, err := server.NewServer(opts)
	check(t, err)
	lines := make(hubLog, 1024)
	ns.SetLoggerV2(lines, false, false, false)
	t.Cleanup(ns.Shutdown)
	go ns.Start()
	if !ns.ReadyForConnections(5 * time.Second) {
		t.Fatal("hub did not start")
	}
	// logged waits for a line about the client at address, and checks that it is one of those left out.
	logged := func(what, address string) {
		t.Helper()
		late := time.After(10 * time.Second)
		for {
			select {
			case line := <-lines:
				if !regexp.MustCompile(regexp.QuoteMeta(address) + `\b`).MatchString(line) {
					continue
				}
				if !left.MatchString(line) {
					t.Errorf("%s: the journal would keep %q", what, line)
				}
				return
			case <-late:
				t.Fatalf("%s: the hub logged nothing, so this test proves nothing", what)
			}
		}
	}

	// A client that doesn't trust the hub, as one set up for another hub is.
	var raw net.Conn
	dial := func(network, at string) (net.Conn, error) {
		c, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(t.Context(), network, at)
		raw = c
		return c, err
	}
	url := "tls://" + ns.Addr().String()
	if nc, err := nats.Connect(url, nats.SetCustomDialer(dialFunc(dial)), nats.NoReconnect()); err == nil {
		nc.Close()
		t.Fatal("the hub's own root is trusted by the system")
	}
	logged("a refused certificate", raw.LocalAddr().String())

	// One that asks for what its role may not have.
	refused := make(chan struct{}, 1)
	nc, err := nats.Connect(url, nats.SetCustomDialer(dialFunc(dial)), nats.NoReconnect(),
		nats.RootCAs(filepath.Join(out, "offline", "hub-ca.pem")),
		nats.UserCredentials(filepath.Join(out, "enroll-service", hubconfig.EnrollmentFor(false).Service+".creds")),
		nats.ErrorHandler(func(*nats.Conn, *nats.Subscription, error) {
			select {
			case refused <- struct{}{}:
			default:
			}
		}))
	check(t, err)
	defer nc.Close()
	_, err = nc.SubscribeSync("tunnel.>")
	check(t, err)
	<-refused
	logged("a refused subject", raw.LocalAddr().String())
}

type dialFunc func(network, address string) (net.Conn, error)

func (f dialFunc) Dial(network, address string) (net.Conn, error) { return f(network, address) }
