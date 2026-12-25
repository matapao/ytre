package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/matapao/indre/transport"
	"github.com/matapao/ytre/internal/shell"
	"github.com/nats-io/jwt/v2"
	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nkeys"
)

// What HAProxy's settings read is in its folder, and they lead to where the services listen.
func TestHAProxySettings(t *testing.T) {
	for _, wrap := range []string{"", "p.product.example"} {
		out := filepath.Join(t.TempDir(), "new")
		check(t, issue(out, plan{domain: "infra.example", wrap: wrap, private: ip}))
		made := tree(t, out)
		cfg := made["haproxy/haproxy.cfg"]
		read := regexp.MustCompile(`(?: crt| key| ca-file) (\S+\.pem)| -f "/etc/haproxy/(\S+)"`).FindAllStringSubmatch(cfg, -1)
		for _, m := range read {
			if _, ok := made["haproxy/"+m[1]+m[2]]; !ok {
				t.Errorf("HAProxy reads %s, which the tool doesn't make", m[1]+m[2])
			}
		}
		if len(read) != 9 || strings.Contains(cfg, "{{") {
			t.Errorf("HAProxy reads %q", read)
		}
		for backend, unit := range map[string]string{"control-gateway": "webapps-control-gateway.service", "gateway": "webapps-gateway.service"} {
			b, err := os.ReadFile(unit) //nolint:gosec // a service of this folder
			check(t, err)
			at := regexp.MustCompile(` -listen (\S+) `).FindSubmatch(b)
			if at == nil {
				t.Fatalf("%s listens nowhere", unit)
			}
			if leads, wanted := strings.Contains(cfg, "server "+backend+" "+string(at[1])+"\n"), backend != "gateway" || wrap == ""; leads != wanted {
				t.Errorf("with pages at %q, HAProxy leads to %s: %v", wrap, unit, leads)
			}
		}
		if !strings.Contains(made["nats/nats.conf"], `listen: "`+ip+`:4222"`) || !strings.Contains(cfg, "server nats "+ip+":4222 ") {
			t.Error("HAProxy leads to another hub")
		}
	}
	// Until the hub notices that a computer is gone, HAProxy counts its connection.
	lab := filepath.Join(t.TempDir(), "lab")
	check(t, issue(lab, plan{domain: "infra.example", lab: true}))
	hub := hubOptions(t, lab)
	if after := hub.PingInterval * time.Duration(hub.MaxPingsOut+1); after == 0 || after > time.Minute {
		t.Errorf("the hub asks every %s, %d times", hub.PingInterval, hub.MaxPingsOut)
	}
}

// haproxyVariable names HAProxy's program, 3.0 or later.
const haproxyVariable = "YTRE_HAPROXY"

// door is HAProxy on this computer, with the settings the tool made in out. It gets its listeners from here, so
// whoever connects waits until it runs.
type door struct {
	t              *testing.T
	out, settings  string
	names, between *net.TCPListener
	stop           func()
}

func listener(t *testing.T) *net.TCPListener {
	t.Helper()
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	check(t, err)
	t.Cleanup(func() { _ = ln.Close() })
	return ln.(*net.TCPListener) //nolint:forcetypeassert // what "tcp" gives
}

// newDoor is one that leads elsewhere than the tool's settings do, each pair being what is there and what is to be.
func newDoor(t *testing.T, out string, leads ...string) *door {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(out, "haproxy", "haproxy.cfg")) //nolint:gosec // in the test's own folder
	check(t, err)
	d := &door{t: t, out: out, names: listener(t), between: listener(t), stop: func() {}}
	d.settings = replaced(t, string(b), append(leads, "bind 127.0.0.1:4443", "bind fd@3", "bind 127.0.0.1:8442", "bind fd@4",
		"server computers 127.0.0.1:8442", "server computers "+d.between.Addr().String())...)
	t.Cleanup(func() { d.stop() })
	return d
}

func replaced(t *testing.T, settings string, pairs ...string) string {
	t.Helper()
	for i := 0; i < len(pairs); i += 2 {
		if strings.Count(settings, pairs[i]) != 1 {
			t.Fatalf("the settings have no single %q", pairs[i])
		}
		settings = strings.Replace(settings, pairs[i], pairs[i+1], 1)
	}
	return settings
}

// address is where computers go in, by the name in the hub's certificate.
func (d *door) address() string {
	_, port, err := net.SplitHostPort(d.names.Addr().String())
	check(d.t, err)
	return "tls://localhost:" + port
}

// start starts HAProxy, anew if it runs, with these changes to its settings.
func (d *door) start(changes ...string) {
	t := d.t
	t.Helper()
	d.stop()
	cfg := filepath.Join(d.out, "haproxy", "running.cfg")
	check(t, os.WriteFile(cfg, []byte(replaced(t, d.settings, changes...)), 0o600))
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, os.Getenv(haproxyVariable), "-db", "-dW", "-f", cfg) //nolint:gosec // whoever runs the test names it
	var said bytes.Buffer
	cmd.Stdout, cmd.Stderr = &said, &said
	for _, ln := range []*net.TCPListener{d.names, d.between} {
		f, err := ln.File()
		check(t, err)
		cmd.ExtraFiles = append(cmd.ExtraFiles, f)
	}
	err := cmd.Start()
	for _, f := range cmd.ExtraFiles {
		_ = f.Close()
	}
	check(t, err)
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		if err := cmd.Wait(); ctx.Err() == nil {
			t.Errorf("HAProxy ended: %v\n%s", err, said.String())
			_ = d.names.Close()
		}
	}()
	d.stop = func() { cancel(); <-ended }
}

// gateway is one that ends the TLS of these names, and the certificates that whoever comes for them trusts.
func gateway(t *testing.T, names ...string) (string, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	check(t, err)
	c := &x509.Certificate{DNSNames: names, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, c, c, &key.PublicKey, key)
	check(t, err)
	leaf, err := x509.ParseCertificate(der)
	check(t, err)
	trusts := x509.NewCertPool()
	trusts.AddCert(leaf)
	ln := listener(t)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				c := tls.Server(c, &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, MinVersion: tls.VersionTLS13})
				_, _ = io.Copy(c, c)
				_ = c.Close()
			}()
		}
	}()
	return ln.Addr().String(), trusts
}

// halves sends the first thing it is given in two parts, with something else in between.
type halves struct {
	net.Conn
	between func()
}

func (h *halves) Write(b []byte) (int, error) {
	between := h.between
	if h.between = nil; between == nil {
		return h.Conn.Write(b)
	}
	n, err := h.Conn.Write(b[:len(b)/2])
	if err != nil {
		return n, err
	}
	between()
	m, err := h.Conn.Write(b[n:])
	return n + m, err
}

// member is who goes in to the hub: its credentials, and the certificate for the key in them.
type member struct {
	creds []byte
	pair  tls.Certificate
}

func newMember(t *testing.T, creds []byte, cert string) member {
	t.Helper()
	kp, err := jwt.ParseDecoratedUserNKey(creds)
	check(t, err)
	seed, err := kp.Seed()
	check(t, err)
	_, raw, err := nkeys.DecodeSeed(seed)
	check(t, err)
	block, _ := pem.Decode([]byte(cert))
	if block == nil {
		t.Fatalf("no certificate in %q", cert)
	}
	return member{creds, tls.Certificate{Certificate: [][]byte{block.Bytes}, PrivateKey: ed25519.NewKeyFromSeed(raw)}}
}

// HAProxy itself, with the settings made here, before the NATS server with the settings made here.
func TestHAProxy(t *testing.T) {
	if os.Getenv(haproxyVariable) == "" {
		t.Skip(haproxyVariable + " names no HAProxy")
	}
	out := filepath.Join(t.TempDir(), "lab")
	check(t, issue(out, plan{domain: "infra.example", lab: true}))
	ns := startHub(t, hubOptions(t, out), nil)
	control, controls := gateway(t, "*.c.infra.example")
	data, datas := gateway(t, "computer.d.infra.example", "pair.infra.example", "apps.example")
	hub := ns.Addr().String()
	d := newDoor(t, out, "127.0.0.1:4222", hub, "127.0.0.1:8443", control, "127.0.0.1:8444", data)
	d.start()

	dial := func() net.Conn {
		t.Helper()
		c, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(t.Context(), "tcp", d.names.Addr().String())
		check(t, err)
		check(t, c.SetDeadline(time.Now().Add(10*time.Second)))
		return c
	}
	// through goes by a name, and is answered by whoever has a certificate for it.
	through := func(c net.Conn, name string, trusts *x509.CertPool) error {
		tc := tls.Client(c, &tls.Config{ServerName: name, RootCAs: trusts, MinVersion: tls.VersionTLS13})
		defer func() { _ = tc.Close() }()
		if _, err := tc.Write([]byte("hello")); err != nil {
			return err
		}
		_, err := io.ReadFull(tc, make([]byte, 5))
		return err
	}
	for name, trusts := range map[string]*x509.CertPool{
		"computer.c.infra.example": controls, "Computer.C.infra.example": controls,
		"computer.d.infra.example": datas, "pair.infra.example": datas, "apps.example": datas,
	} {
		check(t, through(dial(), name, trusts))
		// A browser's first message can come in parts.
		check(t, through(&halves{dial(), func() { check(t, through(dial(), "apps.example", datas)) }}, name, trusts))
	}
	// What isn't TLS goes nowhere.
	c := dial()
	_, err := c.Write([]byte("GET / HTTP/1.1\r\nHost: apps.example\r\n\r\n"))
	check(t, err)
	if b, err := io.ReadAll(c); len(b) != 0 {
		t.Errorf("without TLS it answers %q, %v", b, err)
	}

	connect := func(m member, opts ...nats.Option) (*nats.Conn, error) {
		if m.pair.Certificate != nil {
			opts = append(opts, nats.ClientTLSConfig(func() (tls.Certificate, error) { return m.pair, nil }, nil))
		}
		nc, err := transport.ConnectHub(d.address(), append(opts, nats.RootCAs(filepath.Join(out, hubCA+".pem")),
			nats.TLSHandshakeFirst(), nats.NoReconnect(), nats.UserCredentialBytes(m.creds))...)
		if err == nil {
			t.Cleanup(nc.Close)
		}
		return nc, err
	}
	comes := func(m member, opts ...nats.Option) *nats.Conn {
		t.Helper()
		nc, err := connect(m, opts...)
		check(t, err)
		return nc
	}
	refused := func(what string, m member, opts ...nats.Option) {
		t.Helper()
		before, err := ns.Varz(nil)
		check(t, err)
		if _, err := connect(m, opts...); err == nil {
			t.Errorf("%s: it came in", what)
		}
		if after, err := ns.Varz(nil); err != nil || after.TotalConnections != before.TotalConnections {
			t.Errorf("%s: the hub heard of it: %v", what, err)
		}
	}

	// Two computers join with the installer's certificate, and get one of their own.
	enrollment(t, out, ns)
	ec, err := shell.ReadEnroll(filepath.Join(out, "installer", "enroll.json"))
	check(t, err)
	installer := newMember(t, []byte(ec.Creds), ec.Cert)
	joining := comes(installer, nats.CustomInboxPrefix("_INBOX.enroll-public"))
	name, computer := join(t, joining)
	_, other := join(t, joining)
	comes(computer)

	refused("no certificate", member{creds: computer.creds})
	service := filepath.Join(out, "control-gateway", "client")
	pair, err := tls.LoadX509KeyPair(service+".pem", service+"-key.pem")
	check(t, err)
	refused("a service's certificate", member{computer.creds, pair})
	refused("an older TLS, which shows the certificate", computer,
		nats.Secure(&tls.Config{MinVersion: tls.VersionTLS12, MaxVersion: tls.VersionTLS12})) //nolint:gosec // to be refused

	// A name in the list stays out, from when HAProxy starts again. The installer's is that of everyone who has none yet.
	blocked := filepath.Join(out, "haproxy", "blocked")
	for _, c := range []struct {
		name          string
		blocked, free member
	}{{name, computer, installer}, {shell.Joining, installer, computer}} {
		check(t, os.WriteFile(blocked, []byte("# names\n"+c.name+"\n"), 0o600))
		d.start()
		refused(c.name+", which is in the list", c.blocked)
		comes(c.free)
		comes(other)
	}
	check(t, os.WriteFile(blocked, nil, 0o600))

	// Each limit, made 2, holds for whoever goes past it, and others still come in.
	for _, c := range []struct {
		limit  string
		who    member
		stay   bool // while the next comes
		others []member
	}{
		{"reject if { sc_conn_cur(0) gt 2000 }", computer, true, nil}, // all here have one address
		{"reject if { sc_conn_rate(0) gt 1000 }", computer, false, nil},
		{"reject if !joining { sc_conn_cur(0) gt 16 }", computer, true, []member{other, installer}},
		{"reject if !joining { sc_conn_rate(0) gt 60 }", computer, false, []member{other, installer}},
		{"reject if joining { sc_conn_cur(0) gt 1000 }", installer, true, []member{computer}},
		{"reject if joining { sc_conn_rate(1) gt 120 }", installer, false, []member{computer}},
	} {
		d.start(c.limit, regexp.MustCompile(`gt \d+`).ReplaceAllString(c.limit, "gt 2"))
		for range 2 {
			if nc := comes(c.who); !c.stay {
				nc.Close()
			}
		}
		refused(c.limit, c.who)
		for _, m := range c.others {
			comes(m)
		}
	}
	d.start("limit 10m", "limit 100k")
	nc, began := comes(computer), time.Now()
	check(t, nc.Publish("something", make([]byte, 200<<10)))
	check(t, nc.FlushTimeout(20*time.Second))
	if took := time.Since(began); took < time.Second/2 {
		t.Errorf("200 KB went through in %s, at 100 KB a second", took)
	}

	// Another hub at that address, which would take anyone, hears nothing.
	elsewhere := filepath.Join(t.TempDir(), "other")
	check(t, issue(elsewhere, plan{domain: "infra.example", lab: true}))
	opts := hubOptions(t, elsewhere)
	opts.TLSConfig.ClientAuth = tls.RequireAnyClientCert
	opts.TLSConfig.VerifyConnection = func(tls.ConnectionState) error {
		t.Error("HAProxy passed a computer on to another hub")
		return nil
	}
	d.start(hub, startHub(t, opts, nil).Addr().String())
	refused("a computer, at another hub", computer)
}

// enrollment is the enrollment service with what is in its folder, at this hub.
func enrollment(t *testing.T, out string, ns *server.Server) {
	t.Helper()
	dir := filepath.Join(out, "enroll-service")
	seed, err := os.ReadFile(filepath.Join(dir, "signer.seed")) //nolint:gosec // in the test's own folder
	check(t, err)
	signer, err := nkeys.FromSeed(seed)
	check(t, err)
	token, err := os.ReadFile(filepath.Join(dir, "account.jwt")) //nolint:gosec // in the test's own folder
	check(t, err)
	account, err := jwt.DecodeAccountClaims(string(token))
	check(t, err)
	service, err := shell.NewEnrollmentSigner(signer, account.Subject, filepath.Join(dir, "operator.jwt"), filepath.Join(dir, "account.jwt"))
	check(t, err)
	check(t, service.Certify(filepath.Join(dir, "computers-ca.pem"), filepath.Join(dir, "computers-ca-key.pem")))
	nc, err := transport.ConnectHub(strings.Replace(ns.ClientURL(), "nats:", "tls:", 1),
		append(shown(out, "enroll-service"), nats.UserCredentials(filepath.Join(dir, "enroll-service.creds")))...)
	check(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() { served <- service.Serve(ctx, nc) }()
	t.Cleanup(func() { cancel(); check(t, <-served); nc.Close() })
}

// join is a new computer that asks the enrollment service through nc, and its name.
func join(t *testing.T, nc *nats.Conn) (string, member) {
	t.Helper()
	key, err := nkeys.CreateUser()
	check(t, err)
	id, err := key.PublicKey()
	check(t, err)
	seed, err := key.Seed()
	check(t, err)
	var reply *nats.Msg
	for reply == nil {
		reply, err = nc.Request("webapps.enroll", []byte(`{"key":"`+id+`"}`), 5*time.Second)
		if !errors.Is(err, nats.ErrNoResponders) { // until the service listens
			check(t, err)
		}
	}
	var got struct{ JWT, Cert string }
	check(t, json.Unmarshal(reply.Data, &got))
	claims, err := jwt.DecodeUserClaims(got.JWT)
	check(t, err)
	creds, err := jwt.FormatUserConfig(got.JWT, seed)
	check(t, err)
	return claims.Name, newMember(t, creds, got.Cert)
}
