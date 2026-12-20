package shell

// Paired devices trust the shell's root. The root signs a monthly
// intermediate, which issues seven-day certificates. Relay names must
// be under <host>.<zone>. New roots and all new intermediates also exclude
// IP addresses. Retain existing roots so paired devices keep working.

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"net/netip"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/matapao/indre/transport"

	"github.com/matapao/ytre/internal/identity"
)

type ownRoot struct {
	scope     string       // <host>.<zone>, or the computer's one .local name
	addresses []netip.Addr // nonempty only for a separate Wi-Fi root
	anywhere  bool         // its name is answered to at whatever address the computer has
	now       func() time.Time
	root      *x509.Certificate
	key       *ecdsa.PrivateKey
	mu        sync.Mutex
	inter     *x509.Certificate
	interKey  *ecdsa.PrivateKey
	leaves    map[string]*tls.Certificate
}

// behind is how far the clock of a computer on its own hotspot may be behind
// the devices that check its certificates. It has no one to ask for the time,
// and the clock stands still while the computer is off.
const behind = 365 * 24 * time.Hour

func randSerial() *big.Int {
	n, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 126))
	return n
}

func privatePEM(dir *os.Root, name, kind string) ([]byte, error) {
	f, err := treeFile(dir, name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		return nil, errors.New("identity files must have mode 0600")
	}
	b, err := readLimit(f, 16<<10)
	if err != nil {
		return nil, err
	}
	block, rest := pem.Decode(b)
	if block == nil || block.Type != kind || len(bytes.TrimSpace(rest)) != 0 || !bytes.HasPrefix(b, []byte("-----BEGIN "+kind+"-----")) {
		return nil, errors.New("invalid identity PEM")
	}
	return block.Bytes, nil
}

// Only a complete, matching pair can establish an existing identity. Never
// overwrite one surviving file when the other is missing or unreadable.
func (o *ownRoot) restore(dir *os.Root, now time.Time) (bool, error) {
	cb, certErr := privatePEM(dir, "root.pem", "CERTIFICATE")
	kb, keyErr := privatePEM(dir, "root-key.pem", "EC PRIVATE KEY")
	if errors.Is(certErr, os.ErrNotExist) && errors.Is(keyErr, os.ErrNotExist) {
		return false, nil
	}
	if err := errors.Join(certErr, keyErr); err != nil {
		return false, err
	}
	c, err := x509.ParseCertificate(cb)
	if err != nil {
		return false, err
	}
	k, err := x509.ParseECPrivateKey(kb)
	if err != nil {
		return false, err
	}
	if k.Curve != elliptic.P256() || !k.PublicKey.Equal(c.PublicKey) || c.CheckSignatureFrom(c) != nil ||
		!c.IsCA || c.MaxPathLen != 1 || c.KeyUsage&x509.KeyUsageCertSign == 0 || len(c.UnhandledCriticalExtensions) != 0 ||
		len(c.ExtKeyUsage) != 1 || c.ExtKeyUsage[0] != x509.ExtKeyUsageServerAuth ||
		!c.PermittedDNSDomainsCritical || len(c.PermittedDNSDomains) != 1 || now.Before(c.NotBefore) {
		return false, errors.New("invalid root certificate or key")
	}
	domain := c.PermittedDNSDomains[0]
	host, _, ok := strings.Cut(domain, ".")
	if !ok || c.Subject.CommonName != identity.This.Certificate+" "+host {
		return false, errors.New("invalid root name constraint")
	}
	if len(o.addresses) > 0 {
		if same, err := o.sameDirectScope(c); !same || err != nil {
			return false, err
		}
	} else if !transport.ValidName(domain) || len(c.ExcludedDNSDomains) != 0 {
		return false, errors.New("invalid root name constraint")
	}
	if domain != o.scope || !o.sameAddresses(c) || c.NotAfter.Sub(now) <= 30*24*time.Hour {
		// A new host, zone or renewal needs a fresh root, as does one from
		// before roots excluded IP addresses: devices are offered none that
		// could vouch for more than this shell.
		return false, nil
	}
	o.root, o.key = c, k
	return true, nil
}

// newPair holds a new key and its certificate until each is in its own file.
const newPair = "root-new.pem"

// placePair puts a new key and its certificate in place. They are in one file
// first, which is whole or not there, so one cut off between the two is
// finished here as the root is next read.
func placePair(dir *os.Root) error {
	b, err := readRegular(dir, newPair, 32<<10)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	key, rest := pem.Decode(b)
	cert, _ := pem.Decode(rest)
	if key == nil || cert == nil {
		return errors.New("invalid identity PEM")
	}
	if err := atomicUpload(dir, "root-key.pem", bytes.NewReader(pem.EncodeToMemory(key))); err != nil {
		return err
	}
	if err := atomicUpload(dir, "root.pem", bytes.NewReader(pem.EncodeToMemory(cert))); err != nil {
		return err
	}
	return dir.Remove(newPair)
}

// loadOwnRoot reads the root kept in dir, or makes one: a new one too if the
// one kept is for another host or zone.
func loadOwnRoot(dir, host, zone string) (*ownRoot, error) {
	return loadOwnRootWithClock(dir, host, zone, time.Now)
}

func loadOwnRootWithClock(dir, host, zone string, clock func() time.Time) (*ownRoot, error) {
	scope := strings.ToLower(host + "." + zone)
	if !transport.ValidHost(host) || !transport.ValidName(scope) || strings.Contains(scope, "..") {
		return nil, errors.New("invalid root scope")
	}
	return (&ownRoot{scope: scope, now: clock}).load(dir)
}

func (o *ownRoot) load(dir string) (*ownRoot, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	files, err := confinedRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = files.Close() }()
	if err := placePair(files); err != nil {
		return nil, err
	}
	host, _, _ := strings.Cut(o.scope, ".")
	now := o.now().UTC()
	if kept, err := o.restore(files, now); err != nil {
		return nil, err
	} else if kept {
		return o, nil
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	t := &x509.Certificate{
		SerialNumber: randSerial(), Subject: pkix.Name{CommonName: identity.This.Certificate + " " + host, Organization: []string{"Your " + identity.This.Certificate}},
		NotBefore: now.Add(-time.Hour), NotAfter: now.AddDate(10, 0, 0),
		IsCA: true, BasicConstraintsValid: true, MaxPathLen: 1,
		KeyUsage:    x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	o.constrain(t)
	der, err := x509.CreateCertificate(rand.Reader, t, t, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	c, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	kb, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, err
	}
	pair := append(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb}), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})...)
	if err := atomicUpload(files, newPair, bytes.NewReader(pair)); err != nil {
		return nil, err
	}
	if err := placePair(files); err != nil {
		return nil, err
	}
	o.root, o.key = c, key
	return o, nil
}

// DER is the root's certificate, as a device installs it.
func (o *ownRoot) DER() []byte { return o.root.Raw }

// Fingerprint is its SHA-256, as the person compares it.
func (o *ownRoot) Fingerprint() string {
	h := sha256.Sum256(o.root.Raw)
	return hex.EncodeToString(h[:])
}

// cert is name's certificate, with the intermediate after it.
func (o *ownRoot) cert(name string) (*tls.Certificate, error) {
	name = strings.ToLower(name)
	var ip netip.Addr
	if len(o.addresses) > 0 {
		if name != o.scope {
			ip, _ = netip.ParseAddr(name)
			if !slices.Contains(o.addresses, ip) {
				return nil, errors.New("not an address of this computer")
			}
		}
	} else if !transport.ValidName(name) || strings.Contains(name, "..") || !strings.HasSuffix(name, "."+o.scope) {
		return nil, errors.New("not a name of this shell's root")
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	now := o.now().UTC()
	if now.Before(o.root.NotBefore) || !now.Before(o.root.NotAfter) {
		return nil, errors.New("the root certificate is not currently valid")
	}
	if o.inter == nil || now.Before(o.inter.NotBefore) || o.inter.NotAfter.Sub(now) < 10*24*time.Hour {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return nil, err
		}
		t := &x509.Certificate{
			// Its name inside the root's limit too: some stacks (wolfSSL) read a
			// CA's common name as a DNS name and hold it to the limit.
			SerialNumber: randSerial(), Subject: pkix.Name{CommonName: "ca." + o.scope},
			NotBefore: now.Add(-time.Hour), NotAfter: now.AddDate(0, 1, 0),
			IsCA: true, BasicConstraintsValid: true, MaxPathLen: 0, MaxPathLenZero: true,
			KeyUsage:    x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
			ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		}
		if len(o.addresses) > 0 {
			t.Subject.CommonName = o.scope
		}
		if o.anywhere {
			t.NotAfter = now.Add(behind)
		}
		o.constrain(t)
		if t.NotAfter.After(o.root.NotAfter) {
			t.NotAfter = o.root.NotAfter
		}
		der, err := x509.CreateCertificate(rand.Reader, t, o.root, &key.PublicKey, o.key)
		if err != nil {
			return nil, err
		}
		o.inter, err = x509.ParseCertificate(der)
		if err != nil {
			return nil, err
		}
		o.interKey = key
		o.leaves = map[string]*tls.Certificate{}
	}
	if c := o.leaves[name]; c != nil && !now.Before(c.Leaf.NotBefore) && c.Leaf.NotAfter.Sub(now) > 2*24*time.Hour {
		return c, nil
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	t := &x509.Certificate{
		SerialNumber: randSerial(), Subject: pkix.Name{CommonName: name}, DNSNames: []string{name},
		NotBefore: now.Add(-time.Hour), NotAfter: now.AddDate(0, 0, 7),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	if ip.IsValid() {
		// A numeric common name can be treated as DNS by some verifiers.
		// An empty subject makes the IP SAN the sole identity.
		t.Subject.CommonName = ""
		t.DNSNames = nil
		t.IPAddresses = []net.IP{ip.AsSlice()}
	}
	if o.anywhere {
		t.NotAfter = now.Add(behind)
	}
	if t.NotAfter.After(o.inter.NotAfter) {
		t.NotAfter = o.inter.NotAfter
	}
	der, err := x509.CreateCertificate(rand.Reader, t, o.inter, &key.PublicKey, o.interKey)
	if err != nil {
		return nil, err
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	c := &tls.Certificate{Certificate: [][]byte{der, o.inter.Raw}, PrivateKey: key, Leaf: leaf}
	o.leaves[name] = c
	return c, nil
}
