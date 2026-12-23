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
	"errors"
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
	const ip = "10.25.0.7"
	for _, tt := range []struct{ domain, ip string }{
		{"bad.example\nEXTRA_ROUTES=bad", ip}, {"*.example", ip}, {"infra.example", "192.0.2.1"},
	} {
		if err := issue(out, tt.domain, "", "", tt.ip, false, false); err == nil {
			t.Fatalf("accepted %q or %q", tt.domain, tt.ip)
		}
	}
	check(t, issue(out, "infra.example", "", "", ip, false, false))
	if err := issue(out, "infra.example", "", "", ip, false, false); !errors.Is(err, os.ErrExist) {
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
	if ec.Hub != "tls://hub.infra.example:4222" || !ec.Own || !ec.Control || ec.Zone != "d.infra.example" ||
		ec.Pair != "pair.infra.example" || ec.ConnZone != "c.infra.example" {
		t.Fatal("installer must select sealed names and control streams")
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM([]byte(ec.CA)) {
		t.Fatal("missing installer trust root")
	}
	// The renewal hook publishes one private PEM bundle. Check that the
	// gateway can open a certificate and key from that same path.
	chain, err := root.ReadFile("nats/hub.pem")
	check(t, err)
	key, err := root.ReadFile("nats/hub-key.pem")
	check(t, err)
	check(t, root.WriteFile("edge-bundle.pem", append(chain, key...), 0o600))
	bundle := filepath.Join(out, "edge-bundle.pem")
	cert, err := transport.CertFiles(bundle, bundle)(nil)
	check(t, err)
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	check(t, err)
	for _, name := range []string{"hub.infra.example", ip, "127.0.0.1"} {
		_, err := leaf.Verify(x509.VerifyOptions{Roots: pool, DNSName: name})
		check(t, err)
	}
}

func TestConnectorZone(t *testing.T) {
	out := filepath.Join(t.TempDir(), "new")
	const domain, ip = "infra.example", "10.25.0.7"
	if err := issue(out, "shared.infra.example", domain, "", ip, false, true); err == nil {
		t.Fatal("connector wildcard would cover the hub")
	}
	for _, zone := range []string{"*.product.example", "bad.example\nHUB=other", domain, "hub.infra.example",
		"pair.infra.example", "d.infra.example", "connect.d.infra.example"} {
		if err := issue(out, domain, zone, "", ip, false, true); err == nil {
			t.Fatalf("accepted connector zone %q", zone)
		}
	}
	check(t, issue(out, domain, "connect.product.example", "", ip, false, true))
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
		"gateway":         "ZONE=d.infra.example\nPAIR=pair.infra.example\nEXTRA_ROUTES=\n",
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
	check(t, issue(out, "infra.example", "", "", "10.25.0.7", false, true))
	ec, err := shell.ReadEnroll(filepath.Join(out, "installer", "enroll.json"))
	check(t, err)
	if ec.Hub != "tls://infra.example:4222" || ec.Zone != "d.infra.example" ||
		ec.Pair != "pair.infra.example" || ec.ConnZone != "c.infra.example" {
		t.Fatal("apex mode must change only the hub address")
	}
	cert, err := transport.CertFiles(filepath.Join(out, "nats", "hub.pem"), filepath.Join(out, "nats", "hub-key.pem"))(nil)
	check(t, err)
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	check(t, err)
	check(t, leaf.VerifyHostname("infra.example"))
	if leaf.VerifyHostname("hub.infra.example") == nil {
		t.Fatal("unexpected extra name on hub certificate")
	}
}

func TestWrappedGatewayUsesHubDNS(t *testing.T) {
	const domain, wrap = "infra.example", "p.product.example"
	out := filepath.Join(t.TempDir(), "dns")
	if issue(out, domain, "", "", "", false, true) == nil || issue(out, domain, "", wrap, "192.0.2.1", false, true) == nil {
		t.Fatal("missing legacy private address or invalid override accepted")
	}
	check(t, issue(out, domain, "", wrap, "", false, true))
	root, err := os.OpenRoot(out)
	check(t, err)
	defer func() { _ = root.Close() }()
	settings, err := root.ReadFile("control-gateway/settings")
	check(t, err)
	if !strings.HasPrefix(string(settings), "HUB=tls://infra.example:4222\n") {
		t.Fatal("gateway must use the public hub name")
	}
	cert, err := tls.LoadX509KeyPair(filepath.Join(out, "nats", "hub.pem"), filepath.Join(out, "nats", "hub-key.pem"))
	check(t, err)
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	check(t, err)
	check(t, leaf.VerifyHostname(domain))
	check(t, leaf.VerifyHostname("127.0.0.1"))
	if len(leaf.IPAddresses) != 1 || len(leaf.DNSNames) != 1 {
		t.Fatal("certificate must cover only hub DNS and local enrollment")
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

// The hub's certificate is renewed with the key it has, and a hub that runs takes it.
func TestRenewHubCertificate(t *testing.T) {
	out := filepath.Join(t.TempDir(), "lab")
	check(t, issue(out, "infra.example", "", "", "", true, false))
	opts := hubOptions(t, out)
	ns := startHub(t, opts, nil)
	connect := func() (*nats.Conn, *x509.Certificate) {
		t.Helper()
		nc, err := transport.ConnectHub(strings.Replace(ns.ClientURL(), "nats:", "tls:", 1), nats.NoReconnect(),
			nats.UserCredentials(filepath.Join(out, "gateway", "gateway.creds")), nats.CustomInboxPrefix("_INBOX.gateway"),
			nats.RootCAs(filepath.Join(out, "offline", "hub-ca.pem")))
		check(t, err)
		t.Cleanup(nc.Close)
		state, err := nc.TLSConnectionState()
		check(t, err)
		return nc, state.PeerCertificates[0]
	}
	before, old := connect()

	check(t, renewHub(out))
	again := hubOptions(t, out)
	again.AccountResolver.Close()
	again.AccountResolver = opts.AccountResolver // the server compares another one while it runs, which is a race of its own
	check(t, ns.ReloadOptions(again))
	_, renewed := connect()
	if renewed.SerialNumber.Cmp(old.SerialNumber) == 0 || !bytes.Equal(renewed.RawSubjectPublicKeyInfo, old.RawSubjectPublicKeyInfo) ||
		!slices.Equal(renewed.DNSNames, old.DNSNames) || !reflect.DeepEqual(renewed.IPAddresses, old.IPAddresses) ||
		!slices.Equal(renewed.ExtKeyUsage, old.ExtKeyUsage) || renewed.SignatureAlgorithm != x509.ECDSAWithSHA256 {
		t.Error("the renewed certificate has another key, name or use")
	}
	if left := time.Until(renewed.NotAfter); left < 363*24*time.Hour || left > 364*24*time.Hour {
		t.Error("the renewed certificate lasts", left)
	}
	check(t, before.FlushTimeout(5*time.Second)) // still connected

	// Another hub's CA, put back by mistake, signs none: no computer that joined would know the hub.
	other, kept := filepath.Join(t.TempDir(), "other"), filepath.Join(out, "nats", "hub.pem")
	check(t, issue(other, "infra.example", "", "", "", true, false))
	was, err := os.ReadFile(kept) //nolint:gosec // in the test's own folder
	check(t, err)
	check(t, os.RemoveAll(filepath.Join(out, "offline")))
	check(t, os.Rename(filepath.Join(other, "offline"), filepath.Join(out, "offline")))
	if renewHub(out) == nil {
		t.Error("another hub's CA renewed the certificate")
	}
	if now, err := os.ReadFile(kept); err != nil || !bytes.Equal(now, was) { //nolint:gosec // in the test's own folder
		t.Error("the certificate isn't as it was", err)
	}
}

// The guide gives each folder to the account whose service reads it, and the tool makes what the service reads there.
func TestGuideSetsUpServices(t *testing.T) {
	out := filepath.Join(t.TempDir(), "new")
	check(t, issue(out, "infra.example", "", "", "10.25.0.7", false, false))
	made, err := os.OpenRoot(out)
	check(t, err)
	defer func() { _ = made.Close() }()
	guide, err := os.ReadFile("../guides/running-a-hub.md")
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
	guide, err := os.ReadFile("../guides/running-a-hub.md")
	check(t, err)
	for _, wrap := range []string{"", "p.product.example"} {
		out, private := filepath.Join(t.TempDir(), "new"), "10.25.0.7"
		if wrap != "" {
			private = ""
		}
		check(t, issue(out, "infra.example", "", wrap, private, false, false))
		started := map[string]bool{"installer": true, "offline": true} // for no server
		for _, m := range regexp.MustCompile(`(?m)^systemctl enable --now ([^#\n]+)(.*)$`).FindAllStringSubmatch(string(guide), -1) {
			if wrap != "" && strings.Contains(m[2], "without -wrap") {
				continue
			}
			for unit := range strings.FieldsSeq(m[1]) {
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
	check(t, issue(out, "infra.example", "", wrap, "", true, false))
	opts := hubOptions(t, out)
	if opts.Host != "127.0.0.1" || opts.HTTPHost != "127.0.0.1" || opts.TLSConfig == nil || len(opts.TrustedOperators) != 1 {
		t.Fatal("expected an isolated TLS operator hub")
	}
	ns := startHub(t, opts, nil)
	ec, err := shell.ReadEnroll(filepath.Join(out, "installer", "enroll.json"))
	check(t, err)
	if ec.Hub != "tls://127.0.0.1:4222" {
		t.Fatal("lab enrollment must stay on loopback")
	}
	connect := func(auth nats.Option, inbox string) *nats.Conn {
		t.Helper()
		nc, err := transport.ConnectHub(strings.Replace(ns.ClientURL(), "nats:", "tls:", 1), auth,
			nats.RootCAs(filepath.Join(out, "offline", "hub-ca.pem")), nats.NoReconnect(), nats.CustomInboxPrefix("_INBOX."+inbox))
		check(t, err)
		t.Cleanup(nc.Close)
		return nc
	}
	service := func(role, inbox string) *nats.Conn {
		return connect(nats.UserCredentials(filepath.Join(out, role, role+".creds")), inbox)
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
	first, _, _ := strings.Cut(string(settings), "\n")
	account := strings.TrimPrefix(first, "ACCOUNT=")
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
		cert, err := tls.LoadX509KeyPair(filepath.Join(out, "control-gateway", "client.pem"), filepath.Join(out, "control-gateway", "client-key.pem"))
		check(t, err)
		leaf, err := x509.ParseCertificate(cert.Certificate[0])
		check(t, err)
		digest := sha256.Sum256(leaf.RawSubjectPublicKeyInfo)
		if hex.EncodeToString(digest[:]) != ec.GatewayPin {
			t.Fatal("installer does not pin the generated gateway identity")
		}
	}
	operatorFile := filepath.Join(out, "enroll-service", "operator.jwt")
	accountFile := filepath.Join(out, "enroll-service", "account.jwt")
	grant, err := shell.NewEnrollmentSigner(signer, account, operatorFile, accountFile)
	check(t, err)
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
	nc, err := transport.ConnectHub(strings.Replace(ns.ClientURL(), "nats:", "tls:", 1),
		nats.UserJWT(func() (string, error) { return direct, nil }, key.Sign), nats.NoReconnect(),
		nats.RootCAs(filepath.Join(out, "offline", "hub-ca.pem")))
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
	var issued struct{ JWT string }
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
	joined, err := shell.RemoteJoin(t.TempDir(), shell.RemoteConf{
		Hub: ec.Hub, Zone: ec.Zone, Own: ec.Own, Pair: ec.Pair, ConnZone: ec.ConnZone,
		Control: ec.Control, Wrap: ec.Wrap, GatewayPin: ec.GatewayPin, HostSigner: ec.HostSigner,
	}, hostFile, filepath.Join(out, "offline", "hub-ca.pem"))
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
