package shell

// The hub's door: where computers go in to a hub whose NATS server isn't on
// the internet. What stands there takes a computer by its certificate, before
// the hub hears of it. The hub then asks for its credentials, as any hub does.
//
// The enrollment service signs the certificate as it signs the credentials,
// for the same name and the same key. So it is no secret: it opens nothing
// without the key, which stays in the credentials on this computer.

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/matapao/indre/transport"
	"github.com/nats-io/jwt/v2"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nkeys"
)

const hostCert = "host.pem" // this computer's certificate at the door

// Joining is the name in the certificate that every installer has, for whoever
// has no name yet. It is no computer's: theirs have 8 letters or more.
const Joining = "joining"

// SignComputer signs a certificate for the computer that has this name at the
// hub and this key there (a user's public key). It lasts as long as the CA.
func SignComputer(ca tls.Certificate, name, key string) ([]byte, error) {
	public, err := nkeys.Decode(nkeys.PrefixByteUser, []byte(key))
	if err != nil {
		return nil, err
	}
	der, err := x509.CreateCertificate(rand.Reader, &x509.Certificate{
		Subject: pkix.Name{CommonName: name}, KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		NotBefore:   time.Now().Add(-time.Hour), NotAfter: ca.Leaf.NotAfter,
	}, ca.Leaf, ed25519.PublicKey(public), ca.PrivateKey)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), nil
}

// doorPair is the certificate in cert, if it is for the key in creds, with it.
func doorPair(creds, cert []byte) (tls.Certificate, error) {
	kp, err := jwt.ParseDecoratedUserNKey(creds)
	if err != nil {
		return tls.Certificate{}, errors.New("credentials need a user key")
	}
	defer kp.Wipe()
	seed, err := kp.Seed()
	if err != nil {
		return tls.Certificate{}, errors.New("credentials need a user seed")
	}
	defer clear(seed)
	_, raw, err := nkeys.DecodeSeed(seed)
	if err != nil {
		return tls.Certificate{}, errors.New("credentials need a user seed")
	}
	defer clear(raw)
	key := ed25519.NewKeyFromSeed(raw)
	block, rest := pem.Decode(cert)
	if block == nil || block.Type != "CERTIFICATE" || len(block.Headers) != 0 || len(rest) != 0 {
		return tls.Certificate{}, errors.New("the certificate for the hub: no PEM certificate alone")
	}
	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return tls.Certificate{}, errors.New("the certificate for the hub can't be read")
	}
	if public, ok := leaf.PublicKey.(ed25519.PublicKey); !ok || !public.Equal(key.Public()) {
		return tls.Certificate{}, errors.New("the certificate for the hub is for another key")
	}
	return tls.Certificate{Certificate: [][]byte{block.Bytes}, PrivateKey: key, Leaf: leaf}, nil
}

// A door speaks TLS from the first byte, also on this computer.
func checkDoor(address string) error {
	if !strings.HasPrefix(address, "tls://") {
		return errors.New("the hub's door needs a tls:// address")
	}
	return transport.CheckHub(address)
}

// showing makes a client start with TLS, and show the certificate each time it
// connects. Without one that the door takes, it hears nothing from the hub.
func showing(pair func() (tls.Certificate, error)) []nats.Option {
	return []nats.Option{nats.ClientTLSConfig(pair, nil), nats.TLSHandshakeFirst()}
}

func (conf RemoteConf) doorPair(dir string) (tls.Certificate, error) {
	creds, err := os.ReadFile(conf.hubFile(dir, "host.creds"))
	if err != nil {
		return tls.Certificate{}, err
	}
	defer clear(creds)
	cert, err := os.ReadFile(conf.hubFile(dir, hostCert))
	if err != nil {
		return tls.Certificate{}, err
	}
	return doorPair(creds, cert)
}

// door is where this computer goes in to its hub, "" where it goes to the hub
// itself: as this version was built, for the hub it is built for, or else as
// the computer joined.
func (rm *remote) door(conf RemoteConf) string {
	if ec := rm.s.enroll; ec.at(conf) {
		return ec.Door
	}
	return conf.Door
}

// at says whether ec has a door, and is of the hub that conf joined.
func (ec *EnrollConf) at(conf RemoteConf) bool {
	return ec != nil && ec.Door != "" && ec.Hub == conf.Hub && ec.HostSigner == conf.HostSigner
}

// certified gets this computer the certificate it lacks, as one does that
// joined before its hub had a door. Its credentials say which computer it is.
// The enrollment service signs for no other key than the one in them.
func (rm *remote) certified(ctx context.Context, conf RemoteConf) error {
	if _, err := conf.doorPair(rm.dir); err == nil {
		return nil
	}
	ec := rm.s.enroll
	if !ec.at(conf) {
		return errors.New("this computer has no certificate for the hub's door: join the hub again")
	}
	creds, err := os.ReadFile(conf.hubFile(rm.dir, "host.creds"))
	if err != nil {
		return err
	}
	defer clear(creds)
	mine, err := jwt.ParseDecoratedJWT(creds)
	if err != nil {
		return err
	}
	got, err := ec.ask(ctx, nats.DefaultTimeout, map[string]string{"jwt": mine})
	if err != nil {
		return fmt.Errorf("a certificate for the hub's door: %w", err)
	}
	if _, err := doorPair(creds, []byte(got.Cert)); err != nil {
		return err
	}
	return writeAtomic(conf.hubFile(rm.dir, hostCert), []byte(got.Cert))
}
