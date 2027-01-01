package shell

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
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/matapao/indre/transport"
	"github.com/matapao/ytre/internal/hubconfig"
	"github.com/nats-io/jwt/v2"
	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nkeys"
)

// hubDoor stands before a hub that takes its own services alone, each by a
// certificate. It takes computers by theirs, and passes on what they send.
type hubDoor struct {
	door      string           // its address
	computers tls.Certificate  // the CA of the computers' certificates
	service   *tls.Certificate // the door's own at the hub, and the services'
	took      chan string      // the name in each certificate it took
}

func testHubDoor(t *testing.T) *operatorHub {
	t.Helper()
	d := &hubDoor{computers: testCA(t), service: channelCertificate(t, x509.ExtKeyUsageClientAuth), took: make(chan string, 100)}
	return operatorHubWith(t, true, d)
}

func testCA(t *testing.T) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	checkHubOperation(t, err)
	ca := &x509.Certificate{IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, ca, ca, &key.PublicKey, key)
	checkHubOperation(t, err)
	leaf, err := x509.ParseCertificate(der)
	checkHubOperation(t, err)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}
}

// keep has a hub take nobody without a service's certificate.
func (d *hubDoor) keep(hub *server.Options) {
	own := x509.NewCertPool()
	own.AddCert(d.service.Leaf)
	hub.TLSVerify, hub.TLSHandshakeFirst = true, true
	hub.TLSConfig.ClientAuth, hub.TLSConfig.ClientCAs = tls.RequireAndVerifyClientCert, own
}

// shown is what a service of the hub shows it.
func (d *hubDoor) shown() []nats.Option {
	if d == nil {
		return nil
	}
	return showing(func() (tls.Certificate, error) { return *d.service, nil })
}

func (d *hubDoor) open(t *testing.T, h *operatorHub) {
	t.Helper()
	computers, hub := x509.NewCertPool(), x509.NewCertPool()
	computers.AddCert(d.computers.Leaf)
	ca, err := os.ReadFile(h.caFile)
	checkHubOperation(t, err)
	hub.AppendCertsFromPEM(ca)
	ctx := t.Context()
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
	checkHubOperation(t, err)
	context.AfterFunc(ctx, func() { _ = ln.Close() })
	d.door = "tls://" + ln.Addr().String()
	pass := func(c *tls.Conn) {
		defer func() { _ = c.Close() }()
		if c.HandshakeContext(ctx) != nil {
			return
		}
		d.took <- c.ConnectionState().PeerCertificates[0].Subject.CommonName
		to := tls.Dialer{Config: &tls.Config{Certificates: []tls.Certificate{*d.service}, RootCAs: hub, MinVersion: tls.VersionTLS13}}
		up, err := to.DialContext(ctx, "tcp", h.server.Addr().String())
		if err != nil {
			return
		}
		go func() { _, _ = io.Copy(up, c); _ = up.Close() }()
		_, _ = io.Copy(c, up)
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go pass(tls.Server(c, &tls.Config{Certificates: []tls.Certificate{h.cert}, MinVersion: tls.VersionTLS13,
				ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: computers}))
		}
	}()
}

// certificate is one for the key in creds, with that name.
func (d *hubDoor) certificate(t *testing.T, name string, creds []byte) string {
	t.Helper()
	key, err := jwt.ParseDecoratedUserNKey(creds)
	checkHubOperation(t, err)
	pub, err := key.PublicKey()
	checkHubOperation(t, err)
	cert, err := SignComputer(d.computers, name, pub)
	checkHubOperation(t, err)
	return string(cert)
}

func (d *hubDoor) hostCert(t *testing.T, name, credsFile string) string {
	t.Helper()
	creds, err := os.ReadFile(credsFile) //nolint:gosec // the test's own file
	checkHubOperation(t, err)
	file := filepath.Join(t.TempDir(), hostCert)
	checkHubOperation(t, os.WriteFile(file, []byte(d.certificate(t, name, creds)), 0o600)) //nolint:gosec // the test's own file
	return file
}

// next are the names in the next n certificates the door takes.
func (d *hubDoor) next(t *testing.T, n int) (names []string) {
	t.Helper()
	for range n {
		select {
		case name := <-d.took:
			names = append(names, name)
		case <-time.After(10 * time.Second):
			t.Fatalf("the door took %q, and nobody else", names)
		}
	}
	return names
}

// starts has the profile of e start with what it has on disk, as a program does.
func (e *shellEnv) starts(t *testing.T) (rm *remote, stop func()) {
	t.Helper()
	rm, err := openRemote(e.s)
	checkHubOperation(t, err)
	e.s.remote = rm
	rm.hubAgain = time.Millisecond
	ctx, cancel := context.WithCancel(t.Context())
	stop = func() { cancel(); <-rm.done }
	t.Cleanup(cancel)
	checkHubOperation(t, rm.start(ctx, e.h))
	return rm, stop
}

func (rm *remote) waitAtHub(t *testing.T) {
	t.Helper()
	late := time.After(10 * time.Second)
	for {
		rm.mu.Lock()
		at, ring := rm.atHubLocked(), rm.ring
		rm.mu.Unlock()
		if at {
			return
		}
		select {
		case <-ring:
		case <-late:
			t.Fatal("the computer isn't at the hub")
		}
	}
}

// A computer joins at the door as anyone may, by the certificate every
// installer has. From then on it goes in with its own. It has sent the hub its
// public key alone, as it does to a hub without a door.
func TestJoinAtTheDoor(t *testing.T) {
	for name, wrapped := range map[string]bool{"one gateway": true, "two gateways": false} {
		t.Run(name, func(t *testing.T) {
			h := testHubDoor(t)
			var gateway *tls.Certificate
			roads := 2 // one for each gateway
			if wrapped {
				gateway, roads = channelCertificate(t, x509.ExtKeyUsageClientAuth), 1
			}
			ec := h.enrollment(t, gateway)
			asked, err := h.connect(t, "tap").SubscribeSync(hubconfig.EnrollmentFor(wrapped).Subject)
			checkHubOperation(t, err)
			h.startEnrollment(t, wrapped)

			e := newShell(t)
			conf := enrollShell(t, e.s.remote, ec)
			if conf.Hub != h.url || conf.Door != h.door {
				t.Fatalf("joined %s at %s", conf.Hub, conf.Door)
			}
			pair, err := conf.doorPair(remoteDir(e.data))
			checkHubOperation(t, err)
			leaf := pair.Leaf
			computers := x509.NewCertPool()
			computers.AddCert(h.computers.Leaf)
			_, err = leaf.Verify(x509.VerifyOptions{Roots: computers, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}})
			checkHubOperation(t, err)
			public, err := nkeys.Encode(nkeys.PrefixByteUser, leaf.PublicKey.(ed25519.PublicKey)) //nolint:forcetypeassert // doorPair takes no other
			checkHubOperation(t, err)
			if leaf.Subject.CommonName != conf.Host || leaf.IsCA || len(leaf.ExtKeyUsage) != 1 || !leaf.NotAfter.Equal(h.computers.Leaf.NotAfter) {
				t.Errorf("a certificate for %q, until %s", leaf.Subject.CommonName, leaf.NotAfter)
			}
			msg, err := asked.NextMsg(5 * time.Second)
			for err == nil && len(msg.Data) == 0 {
				msg, err = asked.NextMsg(5 * time.Second)
			}
			checkHubOperation(t, err)
			if want := `{"key":"` + string(public) + `"}`; string(msg.Data) != want {
				t.Errorf("it asked %s, not %s", msg.Data, want)
			}
			if names := h.next(t, 1); names[0] != Joining {
				t.Errorf("it joined as %q", names)
			}

			for range 2 { // and as the program starts again
				for len(h.took) != 0 {
					<-h.took // tries to join before the service listened
				}
				rm, stop := e.starts(t)
				rm.waitAtHub(t)
				if names := h.next(t, roads); slices.ContainsFunc(names, func(n string) bool { return n != conf.Host }) {
					t.Errorf("the door took %q, not %s", names, conf.Host)
				}
				stop()
			}

			// The hub itself takes nobody without a service's certificate, whatever credentials it has.
			for _, shown := range [][]nats.Option{
				{nats.TLSHandshakeFirst()},
				showing(func() (tls.Certificate, error) { return pair, nil }),
			} {
				opts := slices.Concat(shown, []nats.Option{nats.RootCAs(h.caFile), nats.NoReconnect(),
					nats.UserCredentials(conf.hubFile(remoteDir(e.data), "host.creds"))})
				if nc, err := transport.ConnectHub(h.url, opts...); err == nil {
					nc.Close()
					t.Error("a computer went past the door")
				}
			}
		})
	}
}

// A computer that joined before its hub had a door gets its certificate by
// itself, once its program knows of the door. It stays the computer it was. The
// program starts without waiting for whoever signs, and asks again when refused.
func TestCertificateForAnEarlierComputer(t *testing.T) {
	h := testHubDoor(t)
	key, public := hubKey(t, nkeys.CreateUser)
	seed, err := key.Seed()
	checkHubOperation(t, err)
	creds, err := jwt.FormatUserConfig(h.channel.answer([]byte(`{"key":"`+public+`"}`)).JWT, seed)
	checkHubOperation(t, err)
	file := filepath.Join(t.TempDir(), "host.creds")
	checkHubOperation(t, os.WriteFile(file, creds, 0o600))
	ec := h.enrollment(t, channelCertificate(t, x509.ExtKeyUsageClientAuth))
	conf := ec.remoteConf()
	conf.Door = ""
	e := newShell(t)
	conf, err = RemoteJoin(e.data, conf, file, h.caFile, "")
	checkHubOperation(t, err)
	settings := filepath.Join(remoteDir(e.data), "remote.json")
	before, err := os.ReadFile(settings) //nolint:gosec // the test's own file
	checkHubOperation(t, err)

	route := hubconfig.EnrollmentFor(true)
	service := h.connect(t, route.Service)
	asked, err := service.QueueSubscribeSync(route.Subject, route.Queue)
	checkHubOperation(t, err)
	checkHubOperation(t, service.Flush())
	e.s.enroll = ec
	began := time.Now()
	rm, stop := e.starts(t)
	view, _ := e.s.remoteView()
	if took := time.Since(began); took > 20*time.Second || view["on"] != true || view["connected"] != false || view["reconnect"] != nil {
		t.Errorf("before anybody answers, after %s: %v", took, view)
	}
	msg, err := asked.NextMsg(10 * time.Second)
	checkHubOperation(t, err)
	checkHubOperation(t, asked.Unsubscribe())
	checkHubOperation(t, service.Flush()) // so that nobody hears it ask again
	checkHubOperation(t, msg.Respond([]byte(`{"error":"not now"}`)))
	h.startEnrollment(t, true)
	rm.waitAtHub(t)
	names := h.next(t, len(h.took))
	if last := len(names) - 1; last < 2 || names[last] != conf.Host || slices.ContainsFunc(names[:last], func(n string) bool { return n != Joining }) {
		t.Errorf("the door took %q", names)
	}
	if after, err := os.ReadFile(settings); err != nil || !bytes.Equal(after, before) { //nolint:gosec // the test's own file
		t.Errorf("its settings changed: %s %v", after, err)
	}
	stop()

	// It has one now, so it asks for no other.
	rm, stop = e.starts(t)
	rm.waitAtHub(t)
	if names := h.next(t, 1); names[0] != conf.Host {
		t.Errorf("then the door took %q", names)
	}
	stop()
}

// The enrollment service signs a certificate for a computer whose credentials
// it signed, for the key in them, and for nobody else.
func TestEnrollmentCertifiesItsOwnComputers(t *testing.T) {
	account, _ := hubKey(t, nkeys.CreateAccount)
	other, _ := hubKey(t, nkeys.CreateAccount)
	user, key := hubKey(t, nkeys.CreateUser)
	_, another := hubKey(t, nkeys.CreateUser)
	const name = "thiscomputer"
	token := func(signer nkeys.KeyPair, change func(*jwt.UserClaims)) string {
		claims := hostClaims(key, name)
		if change != nil {
			change(claims)
		}
		tok, err := claims.Encode(signer)
		checkHubOperation(t, err)
		return tok
	}
	mine := token(account, nil)
	s := &EnrollmentSigner{key: account, computers: testCA(t)}
	ask := func(s *EnrollmentSigner, question map[string]string) enrolled {
		b, err := json.Marshal(question)
		checkHubOperation(t, err)
		return s.answer(b)
	}
	for what, question := range map[string]map[string]string{"its credentials": {"jwt": mine}, "another key beside them": {"jwt": mine, "key": another}} {
		got := ask(s, question)
		seed, err := user.Seed()
		checkHubOperation(t, err)
		creds, err := jwt.FormatUserConfig(mine, seed)
		checkHubOperation(t, err)
		pair, err := doorPair(creds, []byte(got.Cert))
		if err != nil || got.Error != "" || got.JWT != "" || pair.Leaf.Subject.CommonName != name {
			t.Errorf("%s: %+v %v", what, got, err)
		}
	}
	altered := strings.Split(token(account, func(c *jwt.UserClaims) { c.Name = "othercomputer" }), ".")
	parts := strings.Split(mine, ".")
	for what, tok := range map[string]string{
		"another account's":    token(other, nil),
		"out of date":          token(account, func(c *jwt.UserClaims) { c.Expires = time.Now().Add(-time.Minute).Unix() }),
		"a service's":          token(account, func(c *jwt.UserClaims) { c.Name = "gateway" }),
		"one with other words": parts[0] + "." + altered[1] + "." + parts[2],
		"none":                 "none",
	} {
		if got := ask(s, map[string]string{"jwt": tok}); got.Error == "" || got.Cert != "" || got.JWT != "" {
			t.Errorf("%s: %+v", what, got)
		}
	}
	// One without a CA, at a hub without a door.
	s = &EnrollmentSigner{key: account}
	if got := ask(s, map[string]string{"jwt": mine}); got.Error == "" || got.Cert != "" {
		t.Errorf("without a CA: %+v", got)
	}
	if got := ask(s, map[string]string{"key": another}); got.JWT == "" || got.Cert != "" || got.Error != "" {
		t.Errorf("without a CA, a new computer: %+v", got)
	}
}

// The CA is one, with its key.
func TestCertifyNeedsACA(t *testing.T) {
	write := func(c tls.Certificate) (cert, key string) {
		der, err := x509.MarshalPKCS8PrivateKey(c.PrivateKey)
		checkHubOperation(t, err)
		dir := t.TempDir()
		cert, key = filepath.Join(dir, "ca.pem"), filepath.Join(dir, "ca-key.pem")
		checkHubOperation(t, os.WriteFile(cert, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c.Certificate[0]}), 0o600))
		checkHubOperation(t, os.WriteFile(key, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600))
		return cert, key
	}
	s := &EnrollmentSigner{}
	cert, key := write(testCA(t))
	_, others := write(testCA(t))
	leaf, leafKey := write(*channelCertificate(t, x509.ExtKeyUsageClientAuth))
	if s.Certify(cert, others) == nil || s.Certify(leaf, leafKey) == nil || s.computers.Leaf != nil {
		t.Error("took what is no CA with its key")
	}
	if err := s.Certify(cert, key); err != nil || s.computers.Leaf == nil {
		t.Error(err)
	}
}

// An installer carries the certificate for joining, and never another one.
func TestInstallerCertificate(t *testing.T) {
	h := testHubDoor(t)
	ec := h.enrollment(t, channelCertificate(t, x509.ExtKeyUsageClientAuth))
	release := func(change func(*EnrollConf)) (*EnrollConf, error) {
		next := *ec
		change(&next)
		b, err := json.Marshal(next)
		checkHubOperation(t, err)
		out, err := InstallerEnrollment(b)
		if err != nil {
			return nil, err
		}
		return decodeEnroll("installer", out)
	}
	got, err := release(func(next *EnrollConf) { next.Cert = "# a note\n" + next.Cert })
	checkHubOperation(t, err)
	if got.Door != h.door || got.Cert != ec.Cert {
		t.Errorf("the installer goes to %s with\n%s", got.Door, got.Cert)
	}
	if _, err := release(func(next *EnrollConf) { next.Door, next.Cert = "", "" }); err != nil {
		t.Error("a hub without a door:", err)
	}

	signed := func(ca tls.Certificate, change func(*x509.Certificate)) string {
		pair, err := doorPair([]byte(ec.Creds), []byte(ec.Cert))
		checkHubOperation(t, err)
		leaf := *pair.Leaf
		leaf.SerialNumber = nil
		change(&leaf)
		der, err := x509.CreateCertificate(rand.Reader, &leaf, ca.Leaf, leaf.PublicKey, ca.PrivateKey)
		checkHubOperation(t, err)
		return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	}
	key := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte("a key")}))
	for what, change := range map[string]func(*EnrollConf){
		"a computer's name": func(next *EnrollConf) { next.Cert = h.certificate(t, "somecomputer", []byte(ec.Creds)) },
		"another key":       func(next *EnrollConf) { next.Cert = h.certificate(t, Joining, []byte(h.public["enroll-public"])) },
		"a server's": func(next *EnrollConf) {
			next.Cert = signed(h.computers, func(c *x509.Certificate) { c.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth} })
		},
		"a CA": func(next *EnrollConf) {
			next.Cert = signed(h.computers, func(c *x509.Certificate) { c.IsCA, c.BasicConstraintsValid = true, true })
		},
		"a key after it":       func(next *EnrollConf) { next.Cert += key },
		"no certificate":       func(next *EnrollConf) { next.Cert = "" },
		"no door":              func(next *EnrollConf) { next.Door = "" },
		"a door without TLS":   func(next *EnrollConf) { next.Door = "nats://127.0.0.1:1" },
		"a door with a secret": func(next *EnrollConf) { next.Door = strings.Replace(next.Door, "tls://", "tls://user:secret@", 1) },
	} {
		if _, err := release(change); err == nil {
			t.Errorf("%s went into an installer", what)
		}
	}
}

// Joining by hand takes the door with a certificate for the key it is given,
// and leaves what was there as it was when it refuses.
func TestRemoteJoinWithADoor(t *testing.T) {
	h := testHubDoor(t)
	data, dir := t.TempDir(), ""
	creds, others := h.hostCreds(t, "firstcomputer"), h.hostCreds(t, "othercomputer")
	conf := RemoteConf{Hub: h.url, Door: h.door, Zone: deviceZone, Own: true, Home: homeName}
	joined, err := RemoteJoin(data, conf, creds, h.caFile, h.hostCert(t, "firstcomputer", creds))
	checkHubOperation(t, err)
	dir = remoteDir(data)
	if _, err := joined.doorPair(dir); err != nil || joined.Door != h.door {
		t.Fatal("no certificate for the door", err)
	}
	was, err := os.ReadFile(filepath.Join(dir, "remote.json")) //nolint:gosec // the test's own file
	checkHubOperation(t, err)
	plain := conf
	plain.Door = "nats://127.0.0.1:1"
	none := conf
	none.Door = ""
	for what, c := range map[string]struct {
		conf RemoteConf
		cert string
	}{
		"no certificate":     {conf, ""},
		"another computer's": {conf, h.hostCert(t, "othercomputer", others)},
		"a CA's file":        {conf, h.caFile},
		"a door without TLS": {plain, h.hostCert(t, "firstcomputer", creds)},
		"no door":            {none, h.hostCert(t, "firstcomputer", creds)},
	} {
		if _, err := RemoteJoin(data, c.conf, creds, h.caFile, c.cert); err == nil {
			t.Errorf("%s: it joined", what)
		}
		if now, err := os.ReadFile(filepath.Join(dir, "remote.json")); err != nil || !bytes.Equal(now, was) { //nolint:gosec // the test's own file
			t.Errorf("%s: the settings changed", what)
		}
	}
	// A hub without a door needs none, and an earlier one is not kept for it.
	again, err := RemoteJoin(data, none, creds, h.caFile, "")
	checkHubOperation(t, err)
	again, err = RemoteJoin(data, again, creds, h.caFile, "")
	checkHubOperation(t, err)
	if _, err := os.Stat(again.hubFile(dir, hostCert)); !os.IsNotExist(err) {
		t.Error("the certificate of another hub was kept", err)
	}
}
