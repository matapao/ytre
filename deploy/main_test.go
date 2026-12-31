package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/matapao/indre/transport"
	"github.com/matapao/ytre/internal/hubconfig"
	"github.com/matapao/ytre/internal/shell"
	"github.com/nats-io/jwt/v2"
	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nkeys"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestOfflineFiles(t *testing.T) {
	out := filepath.Join(t.TempDir(), "new")
	for _, p := range []plan{
		{domain: "bad.example\nEXTRA_ROUTES=bad", private: ip}, {domain: "*.example", private: ip}, {domain: "infra.example", private: "192.0.2.1"},
		{domain: "infra.example"}, {domain: "infra.example", wrap: "p.product.example"}, {domain: "infra.example", private: ip, lab: true},
	} {
		if err := issue(out, p); err == nil {
			t.Fatalf("accepted %+v", p)
		}
	}
	check(t, issue(out, plan{domain: "infra.example", private: ip}))
	if err := issue(out, plan{domain: "infra.example", private: ip}); !errors.Is(err, os.ErrExist) {
		t.Fatal("issuer must refuse an existing destination", err)
	}
	root, err := os.OpenRoot(out)
	check(t, err)
	defer func() { _ = root.Close() }()
	check(t, filepath.Walk(out, func(_ string, info os.FileInfo, err error) error {
		if err == nil && runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
			t.Errorf("unexpected permissions on %s", info.Name())
		}
		return err
	}))
	ec, err := shell.ReadEnroll(filepath.Join(out, "installer", "enroll.json"))
	check(t, err)
	if ec.Hub != "tls://hub.infra.example:4222" || ec.Door != "tls://hub.infra.example:443" || !ec.Own || !ec.Control || ec.Zone != "d.infra.example" ||
		ec.Pair != "pair.infra.example" || ec.ConnZone != "c.infra.example" {
		t.Fatal("installer must select sealed names and control streams")
	}
	// The renewal hook publishes one private PEM bundle. Check that the
	// gateway can open a certificate and key from that same path.
	chain, err := root.ReadFile("nats/hub.pem")
	check(t, err)
	key, err := root.ReadFile("nats/hub-key.pem")
	check(t, err)
	check(t, root.WriteFile("edge-bundle.pem", append(chain, key...), 0o600))
	bundle := filepath.Join(out, "edge-bundle.pem")
	_, err = transport.CertFiles(bundle, bundle)(nil)
	check(t, err)
}

// ip is a hub's private address.
const ip = "10.25.0.7"

// leaf is the certificate at base in out, if the key beside it is its own.
func leaf(t *testing.T, out, base string) *x509.Certificate {
	t.Helper()
	pair, err := tls.LoadX509KeyPair(filepath.Join(out, base+".pem"), filepath.Join(out, base+"-key.pem"))
	check(t, err)
	return pair.Leaf
}

// Each certificate does one thing, by the CA that whoever meets it knows, and lasts as long as the hub, but for the
// hub's own two.
func TestCertificates(t *testing.T) {
	for _, wrap := range []string{"", "p.product.example"} {
		out := filepath.Join(t.TempDir(), "new")
		check(t, issue(out, plan{domain: "infra.example", wrap: wrap, private: ip}))
		ec, err := shell.ReadEnroll(filepath.Join(out, "installer", "enroll.json"))
		check(t, err)
		hub, computers := leaf(t, out, hubCA), leaf(t, out, computersCA)
		by := func(ca *x509.Certificate) *x509.CertPool {
			pool := x509.NewCertPool()
			pool.AddCert(ca)
			return pool
		}
		sameFile := func(want string, names ...string) {
			t.Helper()
			first, err := os.ReadFile(filepath.Join(out, want)) //nolint:gosec // in the test's own folder
			check(t, err)
			for _, name := range names {
				if b, err := os.ReadFile(filepath.Join(out, name)); err != nil || !bytes.Equal(b, first) { //nolint:gosec // in the test's own folder
					t.Errorf("%s isn't %s: %v", name, want, err)
				}
			}
		}
		services := []string{"haproxy", "enroll-service", "control-gateway"}
		if wrap == "" {
			services = append(services, "gateway")
		}
		for _, service := range append(services, "nats") {
			sameFile("offline/hub-ca.pem", service+"/hub-ca.pem")
		}
		sameFile("enroll-service/computers-ca.pem", "haproxy/computers-ca.pem")
		if ca, _ := pem.Decode([]byte(ec.CA)); ca == nil || !bytes.Equal(ca.Bytes, hub.Raw) {
			t.Error("an installer knows another CA")
		}

		joining, _ := pem.Decode([]byte(ec.Cert))
		if joining == nil {
			t.Fatal("an installer has no certificate for joining")
		}
		join, err := x509.ParseCertificate(joining.Bytes)
		check(t, err)
		type use struct {
			cert *x509.Certificate
			ca   *x509.Certificate
			does x509.ExtKeyUsage
			ends time.Time
			name string
		}
		year := time.Now().AddDate(0, 0, hubDays)
		uses := map[string]use{
			"nats/hub":      {leaf(t, out, "nats/hub"), hub, x509.ExtKeyUsageServerAuth, year, ""},
			"haproxy/hub":   {leaf(t, out, "haproxy/hub"), hub, x509.ExtKeyUsageServerAuth, year, ""},
			"the installer": {join, computers, x509.ExtKeyUsageClientAuth, computers.NotAfter, shell.Joining},
		}
		for _, service := range services {
			uses[service+"/client"] = use{leaf(t, out, service+"/client"), hub, x509.ExtKeyUsageClientAuth, hub.NotAfter, service}
		}
		keys := map[string]string{string(hub.RawSubjectPublicKeyInfo): hubCA, string(computers.RawSubjectPublicKeyInfo): computersCA}
		if !hub.NotAfter.Equal(computers.NotAfter) || time.Until(hub.NotAfter) < 9*365*24*time.Hour {
			t.Errorf("the CAs end at %s and %s", hub.NotAfter, computers.NotAfter)
		}
		for what, u := range uses {
			_, err := u.cert.Verify(x509.VerifyOptions{Roots: by(u.ca), KeyUsages: []x509.ExtKeyUsage{u.does}})
			if other := map[bool]*x509.Certificate{true: computers, false: hub}[u.ca == hub]; err == nil {
				if _, wrong := u.cert.Verify(x509.VerifyOptions{Roots: by(other), KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageAny}}); wrong == nil {
					err = errors.New("the other CA signed it too")
				}
			}
			if err != nil || u.cert.IsCA || len(u.cert.ExtKeyUsage) != 1 || u.cert.Subject.CommonName != u.name || u.cert.NotAfter.Sub(u.ends).Abs() > time.Minute {
				t.Errorf("%s: for %v, called %q, until %s: %v", what, u.cert.ExtKeyUsage, u.cert.Subject.CommonName, u.cert.NotAfter, err)
			}
			if first := keys[string(u.cert.RawSubjectPublicKeyInfo)]; first != "" {
				t.Errorf("%s has the key of %s", what, first)
			}
			keys[string(u.cert.RawSubjectPublicKeyInfo)] = what
		}
		for _, name := range []string{"hub.infra.example", ip, "127.0.0.1"} {
			check(t, uses["nats/hub"].cert.VerifyHostname(name))
		}
		check(t, uses["haproxy/hub"].cert.VerifyHostname("hub.infra.example"))
		if c := uses["haproxy/hub"].cert; len(c.DNSNames) != 1 || len(c.IPAddresses) != 0 {
			t.Errorf("HAProxy is %v and %v", c.DNSNames, c.IPAddresses)
		}
		if pin := sha256.Sum256(uses["control-gateway/client"].cert.RawSubjectPublicKeyInfo); wrap != "" && hex.EncodeToString(pin[:]) != ec.GatewayPin {
			t.Error("an installer pins another gateway")
		}
	}
}

func TestConnectorZone(t *testing.T) {
	out := filepath.Join(t.TempDir(), "new")
	const domain = "infra.example"
	if err := issue(out, plan{domain: "shared.infra.example", connZone: domain, private: ip, apex: true}); err == nil {
		t.Fatal("connector wildcard would cover the hub")
	}
	for _, zone := range []string{"*.product.example", "bad.example\nHUB=other", domain, "hub.infra.example",
		"pair.infra.example", "d.infra.example", "connect.d.infra.example"} {
		if err := issue(out, plan{domain: domain, connZone: zone, private: ip, apex: true}); err == nil {
			t.Fatalf("accepted connector zone %q", zone)
		}
	}
	check(t, issue(out, plan{domain: domain, connZone: "connect.product.example", private: ip, apex: true}))
	ec, err := shell.ReadEnroll(filepath.Join(out, "installer", "enroll.json"))
	check(t, err)
	if !ec.Control || ec.ConnZone != "connect.product.example" || ec.Hub != "tls://infra.example:4222" ||
		!ec.Own || ec.Zone != "d.infra.example" || ec.Pair != "pair.infra.example" {
		t.Fatal("wrong installer routing")
	}
	root, err := os.OpenRoot(out)
	check(t, err)
	defer func() { _ = root.Close() }()
	for name, want := range map[string]string{
		"control-gateway": "HUB=tls://10.25.0.7:4222\nZONE=connect.product.example\n",
		"gateway":         "HUB=tls://10.25.0.7:4222\nZONE=d.infra.example\nPAIR=pair.infra.example\nEXTRA_ROUTES=\n",
	} {
		got, err := root.ReadFile(filepath.Join(name, "settings"))
		check(t, err)
		if string(got) != want {
			t.Errorf("wrong settings for %s", name)
		}
	}
}

func TestApexHub(t *testing.T) {
	out := filepath.Join(t.TempDir(), "apex")
	check(t, issue(out, plan{domain: "infra.example", private: ip, apex: true}))
	ec, err := shell.ReadEnroll(filepath.Join(out, "installer", "enroll.json"))
	check(t, err)
	if ec.Hub != "tls://infra.example:4222" || ec.Door != "tls://infra.example:443" || ec.Zone != "d.infra.example" ||
		ec.Pair != "pair.infra.example" || ec.ConnZone != "c.infra.example" {
		t.Fatal("apex mode must change only the hub address")
	}
	for _, base := range []string{"nats/hub", "haproxy/hub"} {
		cert := leaf(t, out, base)
		check(t, cert.VerifyHostname("infra.example"))
		if cert.VerifyHostname("hub.infra.example") == nil {
			t.Fatal("unexpected extra name on hub certificate")
		}
	}
}

// earlier is a folder as this tool made it before a hub had a door, of the hub in out.
func earlier(t *testing.T, out string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "earlier")
	check(t, os.CopyFS(dir, os.DirFS(out)))
	root, err := os.OpenRoot(dir)
	check(t, err)
	t.Cleanup(func() { _ = root.Close() })
	check(t, root.RemoveAll("haproxy"))
	for _, name := range []string{"enroll-service/computers-ca", "enroll-service/client", "gateway/client"} {
		for _, file := range []string{name + ".pem", name + "-key.pem"} {
			if err := root.Remove(file); !errors.Is(err, os.ErrNotExist) {
				check(t, err)
			}
		}
	}
	check(t, root.Remove("nats/hub-ca.pem"))
	b, err := root.ReadFile("installer/enroll.json")
	check(t, err)
	var ec map[string]any
	check(t, json.Unmarshal(b, &ec))
	delete(ec, "door")
	delete(ec, "cert")
	b, err = json.Marshal(ec)
	check(t, err)
	check(t, root.WriteFile("installer/enroll.json", b, 0o600))
	return dir
}

// tree is what is in the folder, by name.
func tree(t *testing.T, dir string) map[string]string {
	t.Helper()
	all := map[string]string{}
	check(t, fs.WalkDir(os.DirFS(dir), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(filepath.Join(dir, name)) //nolint:gosec // in the test's own folder
		all[name] = string(b)
		return err
	}))
	return all
}

// A hub made before it had a door gets one in a new folder. It is the same hub: every key and name that somebody
// knows it by stays, and the folder it had is left as it was.
func TestEarlierHub(t *testing.T) {
	const pages = "p.product.example"
	for _, c := range []struct {
		wrap string
		data bool // a data gateway beside -wrap, for a public home
	}{{"", false}, {pages, false}, {pages, true}} {
		made := filepath.Join(t.TempDir(), "made")
		check(t, issue(made, plan{domain: "infra.example", connZone: "connect.product.example", wrap: c.wrap, private: ip, apex: true}))
		if c.data {
			check(t, os.Mkdir(filepath.Join(made, "gateway"), 0o700))
			check(t, os.WriteFile(filepath.Join(made, "gateway", "gateway.creds"), []byte("its credentials"), 0o600))
		}
		from := earlier(t, made)
		before, out := tree(t, from), filepath.Join(t.TempDir(), "new")
		for _, p := range []plan{
			{from: from}, {from: from, private: "192.0.2.1"}, {from: from, private: ip, lab: true}, {from: from, private: ip, apex: true},
			{from: from, private: ip, domain: "infra.example"}, {from: from, private: ip, wrap: "p.example"}, {from: made + "-none", private: ip},
		} {
			if issue(out, p) == nil {
				t.Fatalf("accepted %+v", p)
			}
		}
		check(t, issue(out, plan{from: from, private: "10.25.0.8"}))
		if !maps.Equal(tree(t, from), before) {
			t.Error("the earlier folder changed")
		}
		after, whole := tree(t, out), tree(t, made)
		if c.data {
			for _, name := range []string{"client.pem", "client-key.pem", "hub-ca.pem", "settings"} {
				whole["gateway/"+name] = ""
			}
		}
		if leads := strings.Contains(after["haproxy/haproxy.cfg"], "server gateway "); leads != (c.data || c.wrap == "") {
			t.Errorf("%+v: HAProxy leads to a data gateway: %v", c, leads)
		}
		if a, b := slices.Sorted(maps.Keys(after)), slices.Sorted(maps.Keys(whole)); !slices.Equal(a, b) {
			t.Errorf("it has %v, and a hub made now %v", a, b)
		}
		changes := []string{"nats/hub.pem", "nats/nats.conf", "enroll-service/settings", "control-gateway/settings", "gateway/settings", "installer/enroll.json"}
		for name, b := range before {
			if after[name] != b && !slices.Contains(changes, name) {
				t.Errorf("%s changed", name)
			}
		}
		was, err := shell.ReadEnroll(filepath.Join(from, "installer", "enroll.json"))
		check(t, err)
		now, err := shell.ReadEnroll(filepath.Join(out, "installer", "enroll.json"))
		check(t, err)
		if now.Door != "tls://infra.example:443" || now.Cert == "" {
			t.Errorf("computers go to %q", now.Door)
		}
		now.Door, now.Cert = "", ""
		if !reflect.DeepEqual(was, now) {
			t.Error("computers know another hub")
		}
		check(t, leaf(t, out, "nats/hub").VerifyHostname("10.25.0.8"))
		for name, want := range map[string]string{"nats/nats.conf": `listen: "10.25.0.8:4222"`, "enroll-service/settings": "HUB=tls://10.25.0.8:4222\n",
			"control-gateway/settings": "HUB=tls://10.25.0.8:4222\n", "haproxy/haproxy.cfg": "server nats 10.25.0.8:4222 "} {
			if !strings.Contains(after[name], want) {
				t.Errorf("%s has no %q", name, want)
			}
		}

		// Then that folder is a hub's like any other.
		again := filepath.Join(t.TempDir(), "again")
		check(t, os.WriteFile(filepath.Join(out, "haproxy", "blocked"), []byte("somecomputer\n"), 0o600))
		check(t, issue(again, plan{from: out, private: "10.25.0.8"}))
		for name, b := range tree(t, out) {
			if after := tree(t, again)[name]; after != b && !slices.Contains([]string{"nats/hub.pem", "haproxy/hub.pem", "installer/enroll.json"}, name) {
				t.Errorf("made again, %s changed", name)
			}
		}
	}
}

// hubOptions are the settings of a lab's hub, on a free port.
func hubOptions(t *testing.T, out string) *server.Options {
	t.Helper()
	opts, err := server.ProcessConfigFile(filepath.Join(out, "nats", "nats.conf"))
	check(t, err)
	opts.Port, opts.HTTPPort, opts.NoSigs = -1, 0, true
	return opts
}

// shown is what the service whose folder this is shows the hub, before anything else.
func shown(out, service string) []nats.Option {
	return []nats.Option{nats.TLSHandshakeFirst(), nats.RootCAs(filepath.Join(out, service, "hub-ca.pem")),
		nats.ClientCert(filepath.Join(out, service, "client.pem"), filepath.Join(out, service, "client-key.pem"))}
}

func startHub(t *testing.T, opts *server.Options, log server.Logger) *server.Server {
	t.Helper()
	ns, err := server.NewServer(opts)
	check(t, err)
	if log != nil {
		ns.SetLoggerV2(log, false, false, false)
	}
	t.Cleanup(ns.Shutdown)
	go ns.Start()
	if !ns.ReadyForConnections(5 * time.Second) {
		t.Fatal("hub did not start")
	}
	return ns
}

// The hub's certificates are renewed with the keys they have, and a hub that runs takes its own.
func TestRenewHubCertificate(t *testing.T) {
	out := filepath.Join(t.TempDir(), "lab")
	check(t, issue(out, plan{domain: "infra.example", lab: true}))
	opts := hubOptions(t, out)
	ns := startHub(t, opts, nil)
	connect := func() (*nats.Conn, *x509.Certificate) {
		t.Helper()
		nc, err := transport.ConnectHub(strings.Replace(ns.ClientURL(), "nats:", "tls:", 1), append(shown(out, "gateway"), nats.NoReconnect(),
			nats.UserCredentials(filepath.Join(out, "gateway", "gateway.creds")), nats.CustomInboxPrefix("_INBOX.gateway"))...)
		check(t, err)
		t.Cleanup(nc.Close)
		state, err := nc.TLSConnectionState()
		check(t, err)
		return nc, state.PeerCertificates[0]
	}
	before, old := connect()
	first, others := leaf(t, out, "haproxy/hub"), tree(t, out)

	check(t, renewHub(out))
	for name, b := range tree(t, out) {
		if changed := name == "nats/hub.pem" || name == "haproxy/hub.pem"; changed == (others[name] == b) {
			t.Errorf("%s: changed is %v", name, !changed)
		}
	}
	again := hubOptions(t, out)
	again.AccountResolver.Close()
	again.AccountResolver = opts.AccountResolver // the server compares another one while it runs, which is a race of its own
	check(t, ns.ReloadOptions(again))
	_, renewed := connect()
	for _, c := range [][2]*x509.Certificate{{old, renewed}, {first, leaf(t, out, "haproxy/hub")}} {
		old, renewed := c[0], c[1]
		if renewed.SerialNumber.Cmp(old.SerialNumber) == 0 || !bytes.Equal(renewed.RawSubjectPublicKeyInfo, old.RawSubjectPublicKeyInfo) ||
			!slices.Equal(renewed.DNSNames, old.DNSNames) || !reflect.DeepEqual(renewed.IPAddresses, old.IPAddresses) ||
			!slices.Equal(renewed.ExtKeyUsage, old.ExtKeyUsage) || renewed.SignatureAlgorithm != x509.ECDSAWithSHA256 {
			t.Error("the renewed certificate has another key, name or use")
		}
		if left := time.Until(renewed.NotAfter); left < 363*24*time.Hour || left > 364*24*time.Hour {
			t.Error("the renewed certificate lasts", left)
		}
	}
	check(t, before.FlushTimeout(5*time.Second)) // still connected

	// A hub made before it had a door has one certificate.
	from := earlier(t, out)
	one := leaf(t, from, "nats/hub")
	check(t, renewHub(from))
	if leaf(t, from, "nats/hub").Equal(one) {
		t.Error("the certificate of an earlier hub wasn't renewed")
	}

	// Another hub's CA, put back by mistake, signs none: no computer that joined would know the hub.
	other := filepath.Join(t.TempDir(), "other")
	check(t, issue(other, plan{domain: "infra.example", lab: true}))
	check(t, os.RemoveAll(filepath.Join(out, "offline")))
	check(t, os.Rename(filepath.Join(other, "offline"), filepath.Join(out, "offline")))
	was := tree(t, out)
	if renewHub(out) == nil {
		t.Error("another hub's CA renewed the certificates")
	}
	if !maps.Equal(tree(t, out), was) {
		t.Error("the certificates aren't as they were")
	}
}

// The guide gives each folder to the account whose service reads it, and the tool makes what the service reads there.
func TestGuideSetsUpServices(t *testing.T) {
	out := filepath.Join(t.TempDir(), "new")
	check(t, issue(out, plan{domain: "infra.example", private: ip}))
	made, err := os.OpenRoot(out)
	check(t, err)
	defer func() { _ = made.Close() }()
	guide, err := os.ReadFile("../guides/running-a-hub/README.md")
	check(t, err)
	accounts := map[string]string{}
	for _, m := range regexp.MustCompile(`(?m)^role (\S+) (\S+)`).FindAllStringSubmatch(string(guide), -1) {
		accounts[m[1]] = m[2]
	}
	units, err := filepath.Glob("*.service")
	check(t, err)
	if len(units) != len(accounts) {
		t.Errorf("%d services, and the guide sets up %d", len(units), len(accounts))
	}
	for _, unit := range units {
		b, err := os.ReadFile(unit) //nolint:gosec // a service of this folder
		check(t, err)
		text := string(b)
		for _, m := range regexp.MustCompile(`/etc/webapps/([a-z-]+)/([\w.-]+)`).FindAllStringSubmatch(text, -1) {
			folder, file := m[1], m[2]
			if !strings.Contains(text, "\nUser="+accounts[folder]+"\nGroup="+accounts[folder]+"\n") {
				t.Errorf("%s doesn't run as %q, whom the guide gives %s", unit, accounts[folder], folder)
			}
			if _, err := made.Stat(folder + "/" + file); err != nil && file != "edge-bundle.pem" {
				t.Errorf("%s reads what the tool doesn't make: %v", unit, err)
			}
		}
	}
	hook, err := os.ReadFile("renew-edge.sh")
	check(t, err)
	for _, m := range regexp.MustCompile(`role=(\S+); group=(\S+)`).FindAllStringSubmatch(string(hook), -1) {
		if accounts[m[1]] != m[2] {
			t.Errorf("renew-edge.sh gives %s to %s, and the guide to %q", m[1], m[2], accounts[m[1]])
		}
	}
}

// Whichever way a hub is made, the guide starts the services whose folders the tool made, and no other.
func TestGuideStartsServices(t *testing.T) {
	guide, err := os.ReadFile("../guides/running-a-hub/README.md")
	check(t, err)
	for _, wrap := range []string{"", "p.product.example"} {
		out := filepath.Join(t.TempDir(), "new")
		check(t, issue(out, plan{domain: "infra.example", wrap: wrap, private: ip}))
		started := map[string]bool{"installer": true, "offline": true} // for no server
		for _, m := range regexp.MustCompile(`(?m)^systemctl (?:enable --now|restart) ([^#\n]+)(.*)$`).FindAllStringSubmatch(string(guide), -1) {
			if wrap != "" && strings.Contains(m[2], "without -wrap") {
				continue
			}
			for unit := range strings.FieldsSeq(m[1]) {
				if unit == "haproxy" { // the system's own
					started[unit] = true
					continue
				}
				b, err := os.ReadFile(unit + ".service") //nolint:gosec // a service of this folder
				check(t, err)
				for _, of := range regexp.MustCompile(`/etc/webapps/([a-z-]+)/`).FindAllStringSubmatch(string(b), -1) {
					started[of[1]] = true
				}
			}
		}
		folders, err := os.ReadDir(out)
		check(t, err)
		made := map[string]bool{}
		for _, f := range folders {
			made[f.Name()] = true
		}
		if !maps.Equal(made, started) {
			t.Errorf("with pages at %q the tool makes %v, and the guide starts %v", wrap, made, started)
		}
	}
}

// Run the generated NATS configuration with the real enrollment service. The
// public enrollment credential can get a host signed by the delegated key,
// and that host can take both edges' streams.
func TestLabHub(t *testing.T) {
	t.Run("legacy", func(t *testing.T) { testLabHub(t, "") })
	t.Run("one-channel", func(t *testing.T) { testLabHub(t, "p.product.example") })
}

// Read the offline backup exactly as a future operator would. A working broker
// alone cannot prove the archived signing keys can reissue its credentials.
func checkAuthority(t *testing.T, root *os.Root, ec *shell.EnrollConf, account string) nkeys.KeyPair {
	t.Helper()
	read := func(name string) []byte {
		b, err := root.ReadFile(name)
		check(t, err)
		t.Cleanup(func() { clear(b) })
		return b
	}
	identity := func(name string) (nkeys.KeyPair, string) {
		key, err := nkeys.FromSeed(read("offline/" + name + ".seed"))
		check(t, err)
		t.Cleanup(key.Wipe)
		id, err := key.PublicKey()
		check(t, err)
		return key, id
	}
	_, operatorID := identity("operator")
	_, operatorSigner := identity("operator-signer")
	principal, accountID := identity("account")
	_, accountSigner := identity("account-signer")
	_, systemID := identity("system")
	op, err := jwt.DecodeOperatorClaims(string(read("offline/operator.jwt")))
	check(t, err)
	if op.Subject != operatorID || op.Issuer != operatorID || !op.StrictSigningKeyUsage ||
		op.SystemAccount != systemID || len(op.SigningKeys) != 1 || op.SigningKeys[0] != operatorSigner || operatorSigner == operatorID {
		t.Fatal("operator must delegate account issuance to the archived signing key")
	}
	app, err := jwt.DecodeAccountClaims(string(read("offline/account.jwt")))
	check(t, err)
	system, err := jwt.DecodeAccountClaims(string(read("offline/system.jwt")))
	check(t, err)
	if !op.DidSign(app) || !op.DidSign(system) || app.Subject != accountID || app.Subject != account || system.Subject != systemID ||
		!app.StrictSigningKeyUsage || len(app.SigningKeys) != 2 || app.SigningKeys[ec.HostSigner] == nil || accountSigner == accountID {
		t.Fatal("unexpected account delegation")
	}
	route := hubconfig.EnrollmentFor(ec.Wrap != "")
	creds := map[string][]byte{
		route.Public:      []byte(ec.Creds),
		route.Service:     read("enroll-service/enroll-service.creds"),
		"control-gateway": read("control-gateway/control-gateway.creds"),
	}
	if ec.Wrap == "" {
		creds["gateway"] = read("gateway/gateway.creds")
	}
	for role, data := range creds {
		token, err := jwt.ParseDecoratedJWT(data)
		check(t, err)
		claim, err := jwt.DecodeUserClaims(token)
		check(t, err)
		want, err := hubconfig.Permissions(role)
		check(t, err)
		if claim.Name != role || claim.Issuer != accountSigner || claim.IssuerAccount != account || !app.DidSign(claim) ||
			claim.BearerToken || !reflect.DeepEqual(claim.Permissions, want) {
			t.Fatalf("wrong signer or permissions for %s", role)
		}
	}
	return principal
}

func testLabHub(t *testing.T, wrap string) {
	out := filepath.Join(t.TempDir(), "lab")
	check(t, issue(out, plan{domain: "infra.example", wrap: wrap, lab: true}))
	opts := hubOptions(t, out)
	if opts.Host != "127.0.0.1" || opts.HTTPHost != "127.0.0.1" || opts.TLSConfig == nil || len(opts.TrustedOperators) != 1 {
		t.Fatal("expected an isolated TLS operator hub")
	}
	ns := startHub(t, opts, nil)
	ec, err := shell.ReadEnroll(filepath.Join(out, "installer", "enroll.json"))
	check(t, err)
	if ec.Hub != "tls://127.0.0.1:4222" || ec.Door != "tls://localhost:4443" {
		t.Fatal("lab enrollment must stay on loopback")
	}
	hub := strings.Replace(ns.ClientURL(), "nats:", "tls:", 1)
	by := func(service string, auth nats.Option, inbox string) *nats.Conn {
		t.Helper()
		nc, err := transport.ConnectHub(hub, append(shown(out, service), auth, nats.NoReconnect(), nats.CustomInboxPrefix("_INBOX."+inbox))...)
		check(t, err)
		t.Cleanup(nc.Close)
		return nc
	}
	// Whoever comes in at HAProxy meets the hub with HAProxy's certificate.
	connect := func(auth nats.Option, inbox string) *nats.Conn { return by("haproxy", auth, inbox) }
	service := func(role, inbox string) *nats.Conn {
		return by(role, nats.UserCredentials(filepath.Join(out, role, role+".creds")), inbox)
	}
	// Credentials alone are not heard.
	for role, options := range map[string][]nats.Option{"TLS first": {nats.TLSHandshakeFirst()}, "the hub first": nil} {
		nc, err := transport.ConnectHub(hub, append(options, nats.UserCredentials(filepath.Join(out, "control-gateway", "control-gateway.creds")),
			nats.RootCAs(filepath.Join(out, "offline", "hub-ca.pem")), nats.NoReconnect(), nats.Timeout(200*time.Millisecond))...)
		if err == nil {
			nc.Close()
			t.Fatal("the hub took a service without its certificate:", role)
		}
	}
	root, err := os.OpenRoot(out)
	check(t, err)
	defer func() { _ = root.Close() }()
	seed, err := root.ReadFile("enroll-service/signer.seed")
	check(t, err)
	defer clear(seed)
	signer, err := nkeys.FromSeed(seed)
	check(t, err)
	defer signer.Wipe()
	settings, err := root.ReadFile("enroll-service/settings")
	check(t, err)
	_, account, _ := strings.Cut(string(settings), "\nACCOUNT=")
	account, _, _ = strings.Cut(account, "\n")
	principal := checkAuthority(t, root, ec, account)
	if !strings.Contains(string(settings), "ENROLL_POLICY=") {
		t.Fatal("missing enrollment signing policy")
	}
	if wrap != "" {
		if ec.Wrap != wrap || ec.Zone != "" || ec.Own || !ec.Control || ec.Pair != "" || ec.GatewayPin == "" {
			t.Fatal("incorrect single-channel settings")
		}
		for _, field := range []string{"hostSigner", "gatewayPin", "wrap", "control"} {
			raw, err := json.Marshal(ec)
			check(t, err)
			var config map[string]json.RawMessage
			check(t, json.Unmarshal(raw, &config))
			delete(config, field)
			bad, err := json.Marshal(config)
			check(t, err)
			if _, err := shell.InstallerEnrollment(bad); err == nil {
				t.Fatalf("accepted missing %s", field)
			}
		}
		if _, err := root.Stat("gateway"); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("created a second gateway")
		}
		gateway, err := root.ReadFile("control-gateway/settings")
		check(t, err)
		if !strings.Contains(string(gateway), "CLIENT_IDENTITY=") {
			t.Fatal("missing gateway authentication")
		}
	}
	operatorFile := filepath.Join(out, "enroll-service", "operator.jwt")
	accountFile := filepath.Join(out, "enroll-service", "account.jwt")
	grant, err := shell.NewEnrollmentSigner(signer, account, operatorFile, accountFile)
	check(t, err)
	check(t, grant.Certify(filepath.Join(out, "enroll-service", "computers-ca.pem"), filepath.Join(out, "enroll-service", "computers-ca-key.pem")))
	svc := service("enroll-service", "service")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	done := make(chan error, 1)
	go func() { done <- grant.Serve(ctx, svc) }()
	defer func() { cancel(); check(t, <-done) }()

	pubFile := filepath.Join(t.TempDir(), "public.creds")
	check(t, os.WriteFile(pubFile, []byte(ec.Creds), 0o600))
	inbox, subject := "enroll-public", "webapps.enroll"
	if wrap != "" {
		inbox, subject = "channel-enroll-public", "webapps.enroll.channel"
	}
	public := connect(nats.UserCredentials(pubFile), inbox)
	key, err := nkeys.CreateUser()
	check(t, err)
	defer key.Wipe()
	id, err := key.PublicKey()
	check(t, err)
	// A valid signature from the account identity itself must be refused.
	direct, err := jwt.NewUserClaims(id).Encode(principal)
	check(t, err)
	nc, err := transport.ConnectHub(hub, append(shown(out, "haproxy"),
		nats.UserJWT(func() (string, error) { return direct, nil }, key.Sign), nats.NoReconnect())...)
	if nc != nil {
		nc.Close()
	}
	if !errors.Is(err, nats.ErrAuthorization) {
		t.Fatalf("expected strict operator to reject a direct account signature, got %v", err)
	}
	ask, err := json.Marshal(map[string]string{"key": id})
	check(t, err)
	var reply *nats.Msg
	for {
		reply, err = public.RequestWithContext(ctx, subject, ask)
		if !errors.Is(err, nats.ErrNoResponders) {
			break
		}
	}
	check(t, err)
	var issued struct{ JWT, Cert string }
	check(t, json.Unmarshal(reply.Data, &issued))
	claim, err := jwt.DecodeUserClaims(issued.JWT)
	check(t, err)
	if claim.IssuerAccount != account || claim.Subject != id || claim.Issuer != ec.HostSigner || !claim.HasEmptyPermissions() {
		t.Fatal("wrong account or scoped host identity")
	}
	// The shell must accept the scoped host even on the legacy two-edge path.
	hostSeed, err := key.Seed()
	check(t, err)
	defer clear(hostSeed)
	creds, err := jwt.FormatUserConfig(issued.JWT, hostSeed)
	check(t, err)
	defer clear(creds)
	hostFile := filepath.Join(t.TempDir(), "host.creds")
	check(t, os.WriteFile(hostFile, creds, 0o600))
	certFile := filepath.Join(t.TempDir(), "host.pem")
	check(t, os.WriteFile(certFile, []byte(issued.Cert), 0o600))
	joined, err := shell.RemoteJoin(t.TempDir(), shell.RemoteConf{
		Hub: ec.Hub, Door: ec.Door, Zone: ec.Zone, Own: ec.Own, Pair: ec.Pair, ConnZone: ec.ConnZone,
		Control: ec.Control, Wrap: ec.Wrap, GatewayPin: ec.GatewayPin, HostSigner: ec.HostSigner,
	}, hostFile, filepath.Join(out, "offline", "hub-ca.pem"), certFile)
	check(t, err)
	if joined.Host != claim.Name || !joined.Pinned {
		t.Fatal("shell did not retain the host and hub trust root")
	}
	auth := nats.UserJWT(func() (string, error) { return issued.JWT, nil }, key.Sign)
	host := connect(auth, "host")
	for _, edge := range []struct {
		role, inbox, channel string
		listen               func(*nats.Conn, string, int) (*transport.Listener, error)
	}{
		{"gateway", "gateway", "tunnel", transport.Listen},
		{"control-gateway", "control", "control", transport.ListenControl},
	} {
		if wrap != "" && edge.channel == "tunnel" {
			denied := connect(auth, "host")
			_, err := denied.SubscribeSync("tunnel." + claim.Name + ".open")
			check(t, err)
			check(t, denied.FlushTimeout(5*time.Second))
			if !errors.Is(denied.LastError(), nats.ErrPermissionViolation) {
				t.Fatal("wrapped host could open the legacy channel")
			}
			continue
		}
		ln, err := edge.listen(host, claim.Name, 1)
		check(t, err)
		gw := service(edge.role, edge.inbox)
		msg, err := gw.RequestWithContext(ctx, edge.channel+"."+claim.Name+".open", []byte(rand.Text()[:22]))
		check(t, err)
		check(t, ln.Close())
		if string(msg.Data) != "ok" {
			t.Errorf("host refused %s", edge.role)
		}
	}
}
