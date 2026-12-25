// Command deploy builds a hub's files offline, and renews the hub's
// certificates there. It never opens a socket, edits a running system, replaces
// existing credentials or prints a key.
package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	_ "embed"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"text/template"
	"time"

	"github.com/matapao/ytre/internal/hubconfig"
	"github.com/matapao/ytre/internal/shell"
	"github.com/nats-io/jwt/v2"
	"github.com/nats-io/nkeys"
)

func main() {
	var p plan
	out := flag.String("out", "", "new directory for the offline archive and separate service directories")
	flag.StringVar(&p.domain, "domain", "", "base domain for hub, d, c and pair")
	flag.StringVar(&p.connZone, "connector-zone", "", "domain for MCP connector names (default c.<domain>)")
	flag.StringVar(&p.wrap, "wrap", "", "page host domain for a single authenticated gateway")
	flag.BoolVar(&p.apex, "apex", false, "use the base domain itself for the hub instead of its hub subdomain")
	flag.StringVar(&p.private, "private-ip", "", "the hub's private IPv4 address, where the gateway's server reaches it")
	flag.BoolVar(&p.lab, "lab", false, "use loopback and local paths for an isolated test")
	flag.StringVar(&p.from, "from", "", "directory made earlier: make the files for that same hub, with its keys and names, in -out. Goes with -private-ip alone")
	renew := flag.String("renew", "", "directory made earlier: give the hub's certificates another 364 days, with the same keys and names, and do nothing else")
	flag.Parse()
	var err error
	switch {
	case flag.NArg() != 0, (*out == "") == (*renew == ""):
		flag.Usage()
		os.Exit(2)
	case *renew != "":
		err = renewHub(*renew)
	default:
		p.domain, p.connZone, p.wrap = strings.ToLower(p.domain), strings.ToLower(p.connZone), strings.ToLower(p.wrap)
		err = issue(*out, p)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "deploy:", err)
		os.Exit(1)
	}
}

func validDomain(name string) bool {
	// Leave room for a sealed name, a 32-byte host label and the d label.
	if len(name) > 191 || !strings.Contains(name, ".") || net.ParseIP(name) != nil {
		return false
	}
	for label := range strings.SplitSeq(name, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' ||
			strings.Trim(label, "abcdefghijklmnopqrstuvwxyz0123456789-") != "" {
			return false
		}
	}
	return true
}

// plan is what the flags ask for.
type plan struct {
	domain, connZone, wrap, private string
	apex, lab                       bool
	from                            string // instead of a domain, the folder of the hub to make files for
}

// hub is the name of a new hub, and what an installer is to know of it.
func (p plan) hub() (string, shell.EnrollConf, error) {
	var ec shell.EnrollConf
	if !validDomain(p.domain) {
		return "", ec, errors.New("give a base domain in ASCII")
	}
	domain, connZone := p.domain, p.connZone
	if connZone == "" {
		connZone = "c." + domain
	} else if !validDomain(connZone) || connZone == domain || strings.HasSuffix(domain, "."+connZone) ||
		connZone == "hub."+domain || connZone == "pair."+domain || connZone == "d."+domain || strings.HasSuffix(connZone, ".d."+domain) {
		return "", ec, errors.New("give a separate ASCII connector zone outside the sealed device zone")
	}
	host := domain
	if !p.apex {
		host = "hub." + domain
	}
	ec = shell.EnrollConf{Hub: "tls://" + host + ":4222", Control: true, ConnZone: connZone, Wrap: p.wrap}
	if p.wrap == "" {
		ec.Own, ec.Zone, ec.Pair = true, "d."+domain, "pair."+domain
	}
	if p.lab {
		host, ec.Hub, ec.Door = "localhost", "tls://127.0.0.1:4222", "tls://localhost:4443"
	}
	return host, ec, nil
}

// files are what the tool makes, each by its name in the folder. What is there
// already, from a folder made earlier, is kept.
type files map[string][]byte

func (f files) wipe() {
	for _, b := range f {
		clear(b)
	}
}

// earlier reads the folder of a hub, for that hub's name and what its installers know.
func (f files) earlier(p plan) (string, shell.EnrollConf, error) {
	var ec shell.EnrollConf
	if p.domain+p.connZone+p.wrap != "" || p.apex || p.lab {
		return "", ec, errors.New("a hub made earlier has its names: give -out, -from and -private-ip alone")
	}
	root, err := os.OpenRoot(p.from)
	if err != nil {
		return "", ec, err
	}
	defer func() { _ = root.Close() }()
	err = fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			f[name], err = root.ReadFile(name)
		}
		return err
	})
	if err != nil {
		return "", ec, err
	}
	if err := json.Unmarshal(f["installer/enroll.json"], &ec); err != nil {
		return "", ec, fmt.Errorf("installer/enroll.json: %w", err)
	}
	hub, err := url.Parse(ec.Hub)
	if err != nil || !validDomain(hub.Hostname()) {
		return "", ec, errors.New("installer/enroll.json has no hub with a name")
	}
	return hub.Hostname(), ec, nil
}

// config is where a hub's settings lead.
type config struct {
	NATS, Files, Store                     string // the NATS server's address, and its folders
	System, Account, SystemJWT, AccountJWT string
	// The rest is for HAProxy.
	Hub, Zone string
	Data, Lab bool // a data gateway too, on this computer
}

// The keys and tokens are generated, and so is the address. Quote every filesystem path,
// including the absolute output directory chosen for a lab.
func (c config) nats() []byte {
	file := func(name string) string { return path.Join(c.Files, name) }
	return fmt.Appendf(nil, `# Render with go run ./deploy. Nobody comes in from the internet: only the hub's own services have a certificate
# from the CA below, and HAProxy, which takes the computers by theirs.
listen: %q
http: "127.0.0.1:8222"
# A connection whose computer is gone counts at HAProxy until this ends it.
ping_interval: "20s"
ping_max: 2

tls {
  cert_file: %q
  key_file: %q
  ca_file: %q
  verify: true
  handshake_first: true
}
operator: %q
system_account: "%s"
resolver: { type: full, dir: %q }
resolver_preload: {
  %s: "%s"
  %s: "%s"
}
`, c.NATS, file("hub.pem"), file("hub-key.pem"), file("hub-ca.pem"), file("operator.jwt"), c.System, c.Store,
		c.System, c.SystemJWT, c.Account, c.AccountJWT)
}

//go:embed haproxy.cfg
var haproxy string

func (c config) haproxy() ([]byte, error) {
	var b bytes.Buffer
	t, err := template.New("haproxy.cfg").Parse(haproxy)
	if err == nil {
		err = t.Execute(&b, c)
	}
	return b.Bytes(), err
}

func issue(out string, p plan) error {
	dir, err := filepath.Abs(out)
	if err != nil {
		return err
	}
	f := files{}
	defer f.wipe()
	host, ec, err := p.hub()
	if p.from != "" {
		host, ec, err = f.earlier(p)
	}
	if err != nil {
		return err
	}
	if ec.Door == "" {
		ec.Door = "tls://" + host + ":443"
	}
	// With -wrap a new hub has no data gateway. One made earlier can have it, for a public home, and keeps it.
	data := ec.Wrap == "" || f["gateway/gateway.creds"] != nil
	nats, door := "/etc/webapps/nats", "/etc/haproxy"
	conf := config{Store: "/var/lib/webapps-nats/jwt", Hub: host, Zone: ec.ConnZone, Data: data, Lab: p.lab}
	if p.lab {
		if p.private != "" {
			return errors.New("use -lab without -private-ip")
		}
		p.private = "127.0.0.1"
		nats, door = filepath.ToSlash(filepath.Join(dir, "nats")), filepath.ToSlash(filepath.Join(dir, "haproxy"))
		conf.Store = path.Join(nats, "jwt")
	} else if ip, err := netip.ParseAddr(p.private); err != nil || !ip.Is4() || !ip.IsPrivate() {
		return errors.New("give a private IPv4 address for -private-ip")
	}
	conf.NATS = p.private + ":4222"
	services := []string{"haproxy", "enroll-service", "control-gateway"}
	if data {
		services = append(services, "gateway")
	}
	if err := f.certificates(host, p.private, services); err != nil {
		return err
	}
	ec.CA = string(f[hubCA+".pem"])
	if ec.Wrap != "" {
		gateway, err := f.pair("control-gateway/client")
		if err != nil {
			return err
		}
		ec.GatewayPin = fmt.Sprintf("%x", sha256.Sum256(gateway.Leaf.RawSubjectPublicKeyInfo))
	}
	if p.from == "" {
		if err := f.credentials(&ec); err != nil {
			return err
		}
	}
	if err := f.joining(&ec); err != nil {
		return err
	}
	for _, a := range []struct {
		name    string
		id, jwt *string
	}{{"account", &conf.Account, &conf.AccountJWT}, {"system", &conf.System, &conf.SystemJWT}} {
		token := string(f["offline/"+a.name+".jwt"])
		claims, err := jwt.DecodeAccountClaims(token)
		if err != nil {
			return fmt.Errorf("offline/%s.jwt: %w", a.name, err)
		}
		*a.id, *a.jwt = claims.Subject, token
	}
	conf.Files = nats
	f["nats/nats.conf"] = conf.nats()
	conf.Files = door
	if f["haproxy/haproxy.cfg"], err = conf.haproxy(); err != nil {
		return err
	}
	if f["haproxy/blocked"] == nil {
		f["haproxy/blocked"] = []byte("# The name at the hub of each computer that is to stay out, one on a line.\n")
	}
	f["nats/operator.jwt"] = f["offline/operator.jwt"]
	f["enroll-service/operator.jwt"] = f["offline/operator.jwt"]
	f["enroll-service/account.jwt"] = f["offline/account.jwt"]
	hub := "HUB=tls://" + conf.NATS + "\n"
	f["enroll-service/settings"] = []byte(hub + "ACCOUNT=" + conf.Account + "\n" +
		"ENROLL_POLICY=\"-operator-jwt /etc/webapps/enroll-service/operator.jwt -account-jwt /etc/webapps/enroll-service/account.jwt\"\n")
	f["control-gateway/settings"] = []byte(hub + "ZONE=" + ec.ConnZone + "\n")
	if data {
		f["gateway/settings"] = []byte(hub + "ZONE=" + ec.Zone + "\nPAIR=" + ec.Pair + "\nEXTRA_ROUTES=\n")
	}
	if ec.Wrap != "" {
		f["control-gateway/settings"] = append(f["control-gateway/settings"], "CLIENT_IDENTITY=\"-client-cert /etc/webapps/control-gateway/client.pem -client-key /etc/webapps/control-gateway/client-key.pem\"\n"...)
	}
	f["installer/enroll.json"], err = json.Marshal(ec)
	if err != nil {
		return err
	}
	if _, err := shell.InstallerEnrollment(f["installer/enroll.json"]); err != nil {
		return err
	}
	return f.write(dir)
}

func (f files) write(dir string) error {
	// Reserve a private, new destination before writing any secret.
	if err := os.Mkdir(dir, 0o700); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	for name, b := range f {
		if err := root.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			return err
		}
		if err := root.WriteFile(name, b, 0o600); err != nil {
			return err
		}
	}
	return nil
}

// joining gives an installer its certificate, for the key it carries.
func (f files) joining(ec *shell.EnrollConf) error {
	ca, err := f.pair(computersCA)
	if err != nil {
		return err
	}
	key, err := jwt.ParseDecoratedUserNKey([]byte(ec.Creds))
	if err != nil {
		return err
	}
	defer key.Wipe()
	id, err := key.PublicKey()
	if err != nil {
		return err
	}
	cert, err := shell.SignComputer(ca, shell.Joining, id)
	ec.Cert = string(cert)
	return err
}

func (f files) signingKey(name string, create func() (nkeys.KeyPair, error)) (nkeys.KeyPair, string, error) {
	key, err := create()
	if err != nil {
		return nil, "", err
	}
	id, err := key.PublicKey()
	if err == nil {
		f[name], err = key.Seed()
	}
	if err != nil {
		key.Wipe()
		return nil, "", err
	}
	return key, id, nil
}

func (f files) credentials(ec *shell.EnrollConf) error {
	// Strict signing keeps both identity keys out of routine issuance.
	// Only the host signer's scoped seed goes to a running service.
	op, id, err := f.signingKey("offline/operator.seed", nkeys.CreateOperator)
	if err != nil {
		return err
	}
	defer op.Wipe()
	opSigner, opSignerID, err := f.signingKey("offline/operator-signer.seed", nkeys.CreateOperator)
	if err != nil {
		return err
	}
	defer opSigner.Wipe()
	account, accountID, err := f.signingKey("offline/account.seed", nkeys.CreateAccount)
	if err != nil {
		return err
	}
	defer account.Wipe()
	userSigner, userSignerID, err := f.signingKey("offline/account-signer.seed", nkeys.CreateAccount)
	if err != nil {
		return err
	}
	defer userSigner.Wipe()
	sys, sysID, err := f.signingKey("offline/system.seed", nkeys.CreateAccount)
	if err != nil {
		return err
	}
	defer sys.Wipe()
	signer, signerID, err := f.signingKey("enroll-service/signer.seed", nkeys.CreateAccount)
	if err != nil {
		return err
	}
	defer signer.Wipe()

	operator := jwt.NewOperatorClaims(id)
	operator.SystemAccount = sysID
	operator.StrictSigningKeyUsage = true
	operator.SigningKeys.Add(opSignerID)
	token, err := operator.Encode(op)
	if err != nil {
		return err
	}
	f["offline/operator.jwt"] = []byte(token)
	app := jwt.NewAccountClaims(accountID)
	app.StrictSigningKeyUsage = true
	app.SigningKeys.Add(userSignerID)
	ec.HostSigner = signerID
	if ec.Wrap == "" {
		app.SigningKeys.AddScopedSigner(shell.HostSignerScope(signerID))
	} else {
		app.SigningKeys.AddScopedSigner(shell.ChannelSignerScope(signerID))
	}
	for name, claims := range map[string]*jwt.AccountClaims{"account": app, "system": jwt.NewAccountClaims(sysID)} {
		token, err := claims.Encode(opSigner)
		if err != nil {
			return err
		}
		f["offline/"+name+".jwt"] = []byte(token)
	}
	route := hubconfig.EnrollmentFor(ec.Wrap != "")
	for _, role := range []string{"gateway", "control-gateway", route.Service, route.Public} {
		if role == "gateway" && ec.Wrap != "" {
			continue
		}
		creds, err := userCredentials(role, accountID, userSigner)
		if err != nil {
			return err
		}
		if role == route.Public {
			ec.Creds = string(creds)
			continue
		}
		if role == route.Service {
			role = "enroll-service" // stable paths in the service unit
		}
		f[role+"/"+role+".creds"] = creds
	}
	return nil
}

func userCredentials(role, accountID string, signer nkeys.KeyPair) ([]byte, error) {
	k, err := nkeys.CreateUser()
	if err != nil {
		return nil, err
	}
	defer k.Wipe()
	id, err := k.PublicKey()
	if err != nil {
		return nil, err
	}
	user := jwt.NewUserClaims(id)
	user.Name = role
	user.IssuerAccount = accountID
	if user.Permissions, err = hubconfig.Permissions(role); err != nil {
		return nil, err
	}
	token, err := user.Encode(signer)
	if err != nil {
		return nil, err
	}
	seed, err := k.Seed()
	if err != nil {
		return nil, err
	}
	defer clear(seed)
	return jwt.FormatUserConfig(token, seed)
}

// hubDays is how long the hub's certificates last, one at the NATS server and
// one at HAProxy, which computers meet.
const hubDays = 364

// pair is the certificate at base, with its key.
func (f files) pair(base string) (tls.Certificate, error) {
	c, err := tls.X509KeyPair(f[base+".pem"], f[base+"-key.pem"])
	if err != nil {
		return c, fmt.Errorf("%s.pem: %w", base, err)
	}
	return c, nil
}

// certify makes the certificate at base as c is, signed by the CA at ca, or by
// itself without one. A key that is there already is kept.
func (f files) certify(base string, c *x509.Certificate, ca string) error {
	var public, private any
	if f[base+"-key.pem"] != nil {
		kept, err := f.pair(base)
		if err != nil {
			return err
		}
		public, private = kept.Leaf.PublicKey, kept.PrivateKey
	} else {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return err
		}
		raw, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			return err
		}
		f[base+"-key.pem"] = pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: raw})
		clear(raw)
		public, private = &key.PublicKey, key
	}
	parent := c
	if ca != "" {
		signer, err := f.pair(ca)
		if err != nil {
			return err
		}
		parent, private = signer.Leaf, signer.PrivateKey
	}
	der, err := x509.CreateCertificate(rand.Reader, c, parent, public, private)
	if err != nil {
		return err
	}
	f[base+".pem"] = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	return nil
}

const (
	hubCA       = "offline/hub-ca"
	computersCA = "enroll-service/computers-ca"
)

// certificates makes the hub's CA with what it signs for these services, and
// the CA that signs the computers'. The hub's certificates have its private
// address, so they are made anew also for a hub made earlier. Its other ones
// stay, since computers know the hub and its gateway by them.
func (f files) certificates(host, private string, services []string) error {
	now := time.Now()
	from, end := now.Add(-time.Hour), now.AddDate(10, 0, 0)
	missing := func(base string, c *x509.Certificate, ca string) error {
		if f[base+".pem"] != nil {
			return nil
		}
		c.KeyUsage, c.NotBefore, c.NotAfter = x509.KeyUsageDigitalSignature, from, end
		if c.IsCA {
			c.KeyUsage, c.BasicConstraintsValid, c.MaxPathLenZero = x509.KeyUsageCertSign, true, true
		}
		return f.certify(base, c, ca)
	}
	if err := missing(hubCA, &x509.Certificate{Subject: pkix.Name{CommonName: "Offline CA for " + host}, IsCA: true}, ""); err != nil {
		return err
	}
	ca, err := f.pair(hubCA)
	if err != nil {
		return err
	}
	end = ca.Leaf.NotAfter // when the hub itself ends
	if err := missing(computersCA, &x509.Certificate{Subject: pkix.Name{CommonName: "Computers at " + host}, IsCA: true}, ""); err != nil {
		return err
	}
	for base, addresses := range map[string][]net.IP{"nats/hub": {net.IPv4(127, 0, 0, 1), net.ParseIP(private)}, "haproxy/hub": nil} {
		if err := f.certify(base, &x509.Certificate{
			DNSNames: []string{host}, IPAddresses: addresses,
			KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
			NotBefore: from, NotAfter: now.AddDate(0, 0, hubDays),
		}, hubCA); err != nil {
			return err
		}
	}
	for _, service := range services {
		if err := missing(service+"/client", &x509.Certificate{
			Subject: pkix.Name{CommonName: service}, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		}, hubCA); err != nil {
			return err
		}
	}
	for _, service := range append(services, "nats") {
		f[service+"/hub-ca.pem"] = f[hubCA+".pem"]
	}
	f["haproxy/computers-ca.pem"] = f[computersCA+".pem"]
	return nil
}

// renewHub signs the hub's certificates in out anew, as they are but for their
// dates and numbers, with the CA that signed them, which is the one that
// computers know the hub by.
func renewHub(out string) error {
	root, err := os.OpenRoot(out)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	hubs := []string{"nats/hub"}
	if _, err := root.Stat("haproxy"); err == nil {
		hubs = append(hubs, "haproxy/hub")
	}
	f := files{}
	defer f.wipe()
	for _, base := range append(hubs, hubCA) {
		for _, name := range []string{base + ".pem", base + "-key.pem"} {
			if f[name], err = root.ReadFile(name); err != nil {
				return err
			}
		}
	}
	ca, err := f.pair(hubCA)
	if err != nil {
		return err
	}
	now := time.Now()
	for _, base := range hubs {
		hub, err := f.pair(base)
		if err != nil {
			return err
		}
		if err := hub.Leaf.CheckSignatureFrom(ca.Leaf); err != nil {
			return fmt.Errorf("%s.pem is another hub's, it didn't sign %s.pem: %w", hubCA, base, err)
		}
		next := *hub.Leaf
		next.SerialNumber, next.NotBefore, next.NotAfter = nil, now.Add(-time.Hour), now.AddDate(0, 0, hubDays)
		if err := f.certify(base, &next, hubCA); err != nil {
			return err
		}
	}
	for _, base := range hubs {
		whole := base + "-new.pem" // before it takes the place of the one with the names
		if err := root.WriteFile(whole, f[base+".pem"], 0o600); err != nil {
			return err
		}
		if err := root.Rename(whole, base+".pem"); err != nil {
			return err
		}
	}
	return nil
}
