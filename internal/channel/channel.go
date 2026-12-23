// Package channel carries one request and one streamed reply between a browser
// and a shell. The caller chooses the trusted signing key and allowed origins.
// A verified device key proves possession only. The caller still authorizes
// the device, installation and action on every request.
package channel

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/mlkem"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"errors"
	"math/big"
	"strings"
)

//go:embed client.js
var clientJS string

// Compiled from ui/mlkem.ts.
//
//go:embed mlkem.js
var mlkemJS string

// ClientJS is the browser implementation for the trusted worker, exchange and
// all it needs in one script.
var ClientJS = "const { encapsulate } = (() => {\n" + strings.ReplaceAll(mlkemJS, "\nexport ", "\n") + "return { encapsulate }\n})()\n" +
	strings.Replace(strings.TrimPrefix(clientJS, "import { encapsulate } from \"./mlkem.js\"\n"),
		"export async function exchange(", "async function exchange(", 1)

// WebApps channel v1 uses P-256 uncompressed points and raw ECDSA r || s.
// All digests are SHA-256. The binding commits to the protocol, endpoint,
// exact page origin and pinned signing key. Both ephemeral points are fresh.
//
//	POST 01 || client point -> server point || signature over binding || client point || server point
//	POST 02 || id || sealed(device point || device signature || request) -> reply records
//
// id is the digest of the signed handshake. Each side uses it as the HKDF
// salt for two AES-256-GCM keys. Request nonce zero is used once. Reply
// nonces count from zero. A reply record is a four-byte big-endian plaintext
// length followed by sealed bytes. The length is authenticated. A final
// empty record is mandatory, including for an empty reply.
//
// Channel v2 adds ML-KEM-768 (FIPS 203), so who records an exchange must
// break it and P-256 both. The server's half has a fresh key of it, and the
// second POST the ciphertext that key opens:
//
//	POST 03 || client point -> server point || server key || signature over binding || client point || server point || server key
//	POST 04 || id || ciphertext || sealed(device point || device signature || request) -> reply records
//
// The digest of id and ciphertext takes the place of v1's id in the salt, the
// request's authenticated data and the device's proof. The input to HKDF is
// the P-256 secret, then ML-KEM's. The binding names the version, so neither
// version's challenge answers the other. The signatures are P-256's in both.
//
// v1 is for the workers of devices paired before v2. The current worker uses
// v2 alone, so nothing on the way can turn it back.
const (
	version    = "WebApps channel v1 P256 HKDF-SHA256 AES256GCM\x00"
	version2   = "WebApps channel v2 P256 MLKEM768 HKDF-SHA256 AES256GCM\x00"
	proofLabel = "WebApps device proof v1\x00"
	pointSize  = 65
	sigSize    = 64
	tagSize    = 16
	recordSize = 64 << 10
	maxRecords = 1 << 20
	maxReply   = 1 << 30
	maxRequest = 64<<20 + 32<<10 // full document plus the request metadata
)

type digest = [sha256.Size]byte

func binding(version string, key *ecdsa.PrivateKey, host, path, origin string) (digest, error) {
	if key == nil || key.Curve != elliptic.P256() {
		return digest{}, errors.New("expected a P-256 signing key")
	}
	pub, err := key.PublicKey.Bytes()
	if err != nil {
		return digest{}, err
	}
	return sha256.Sum256(append([]byte(version+host+"\x00"+path+"\x00"+origin+"\x00"), pub...)), nil
}

type exchange struct {
	binding digest
	request cipher.AEAD
	reply   cipher.AEAD
	// v2, until its second POST
	secret []byte
	kem    *mlkem.DecapsulationKey768
}

// settle makes the keys of an exchange, whose id is salt from here on.
func (x *exchange) settle(secret []byte, salt digest) (err error) {
	defer clear(secret)
	if x.request, err = trafficKey(secret, salt, "request"); err == nil {
		x.reply, err = trafficKey(secret, salt, "reply")
	}
	return err
}

// settle2 is v2's second POST: what its ciphertext holds joins the secret.
func (x *exchange) settle2(id digest, ciphertext []byte) (digest, error) {
	shared, err := x.kem.Decapsulate(ciphertext)
	if err != nil {
		return digest{}, err
	}
	session := sha256.Sum256(append(id[:], ciphertext...))
	err = x.settle(append(x.secret, shared...), session)
	clear(shared)
	clear(x.secret)
	x.secret, x.kem = nil, nil
	return session, err
}

func newExchange(key *ecdsa.PrivateKey, bound digest, client []byte, hybrid bool) (digest, *exchange, []byte, error) {
	peer, err := ecdh.P256().NewPublicKey(client)
	if err != nil {
		return digest{}, nil, nil, err
	}
	ephemeral, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return digest{}, nil, nil, err
	}
	secret, err := ephemeral.ECDH(peer)
	if err != nil {
		return digest{}, nil, nil, err
	}
	x := &exchange{binding: bound}
	server := ephemeral.PublicKey().Bytes()
	if hybrid {
		if x.kem, err = mlkem.GenerateKey768(); err != nil {
			return digest{}, nil, nil, err
		}
		server = append(server, x.kem.EncapsulationKey().Bytes()...)
	}
	id := sha256.Sum256(append(append(bound[:], client...), server...))
	r, s, err := ecdsa.Sign(rand.Reader, key, id[:])
	if err != nil {
		return digest{}, nil, nil, err
	}
	var sig [sigSize]byte
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	if hybrid {
		x.secret = secret
	} else if err := x.settle(secret, id); err != nil {
		return digest{}, nil, nil, err
	}
	return id, x, append(server, sig[:]...), nil
}

func trafficKey(secret []byte, id digest, direction string) (cipher.AEAD, error) {
	raw, err := hkdf.Key(sha256.New, secret, id[:], direction, 32)
	if err != nil {
		return nil, err
	}
	defer clear(raw)
	block, err := aes.NewCipher(raw)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func nonce(counter uint32) []byte {
	var iv [12]byte
	binary.BigEndian.PutUint32(iv[8:], counter)
	return iv[:]
}

func (x *exchange) open(id digest, body []byte) ([]byte, []byte, bool) {
	plain, err := x.request.Open(body[:0], nonce(0), body, id[:])
	if err != nil || len(plain) < pointSize+sigSize {
		return nil, nil, false
	}
	device, sig, data := plain[:pointSize:pointSize], plain[pointSize:pointSize+sigSize], plain[pointSize+sigSize:]
	pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), device)
	if err != nil {
		return nil, nil, false
	}
	hash := sha256.Sum256(data)
	proof := sha256.Sum256(append(append(append([]byte(proofLabel), id[:]...), device...), hash[:]...))
	if !ecdsa.Verify(pub, proof[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		return nil, nil, false
	}
	return device, data, true
}
