package names

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"time"

	"github.com/coder/websocket"

	"github.com/matapao/ytre/internal/stream"
)

// SealedProtocol is the subprotocol of a socket over plain HTTP. The page and
// this computer have a key that went neither this way nor through the network
// (Access.Seal). Each first sends 16 random bytes as they are. Every message
// after that is sealed whole with AES-256-GCM: a random nonce, then the kind
// and the message. It is bound to who sent it, to both of those random values
// and to its place in the order, so one that was changed, repeated, left out or
// taken from another connection ends this one.
const SealedProtocol = "webapps.names.sealed.v1"

const (
	sealHello  = 16
	sealExtra  = 12 + 1 + 16 // the nonce, the kind and the tag
	sealHurry  = 10 * time.Second
	fromPage   = 1
	toPage     = 2
	sealedText = 1
	sealedData = 2
)

var errSeal = errors.New("not sealed as agreed")

// sealedSocket seals what one socket carries. One goroutine reads it and one writes.
type sealedSocket struct {
	stream.Socket
	aead    cipher.AEAD
	hello   []byte // the page's, then this computer's
	in, out uint64
}

// sealSocket is s with all it carries sealed by key, once both have said hello.
func sealSocket(ctx context.Context, s stream.Socket, key []byte) (*sealedSocket, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, sealHurry)
	defer cancel()
	typ, page, err := s.Read(ctx)
	if err != nil {
		return nil, err
	}
	if typ != websocket.MessageBinary || len(page) != sealHello {
		return nil, errSeal
	}
	mine := make([]byte, sealHello)
	_, _ = rand.Read(mine) // it never fails
	if err := s.Write(ctx, websocket.MessageBinary, mine); err != nil {
		return nil, err
	}
	return &sealedSocket{Socket: s, aead: aead, hello: append(page[:sealHello:sealHello], mine...)}, nil
}

// bound is what message n from one of them is bound to.
func (s *sealedSocket) bound(from byte, n uint64) []byte {
	return binary.BigEndian.AppendUint64(append([]byte{from}, s.hello...), n)
}

func (s *sealedSocket) Read(ctx context.Context) (websocket.MessageType, []byte, error) {
	typ, b, err := s.Socket.Read(ctx)
	if err != nil {
		return 0, nil, err
	}
	if typ == websocket.MessageBinary {
		b, err = s.aead.Open(nil, nil, b, s.bound(fromPage, s.in))
	}
	if typ != websocket.MessageBinary || err != nil || len(b) == 0 || b[0] != sealedText && b[0] != sealedData {
		_ = s.Close(ClosePolicy, errSeal.Error())
		return 0, nil, errSeal
	}
	s.in++
	if b[0] == sealedText {
		typ = websocket.MessageText
	}
	return typ, b[1:], nil
}

func (s *sealedSocket) Write(ctx context.Context, typ websocket.MessageType, b []byte) error {
	kind := byte(sealedData)
	if typ == websocket.MessageText {
		kind = sealedText
	}
	out := s.aead.Seal(make([]byte, 0, len(b)+sealExtra), nil, append([]byte{kind}, b...), s.bound(toPage, s.out)) //nolint:gosec // G407: this AEAD makes a random nonce for each message itself, and takes none
	s.out++
	return s.Socket.Write(ctx, websocket.MessageBinary, out)
}
