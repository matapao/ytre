package names

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// sealedPage is a page's side, made here on its own.
type sealedPage struct {
	t     *testing.T
	ws    *websocket.Conn
	aead  cipher.AEAD
	hello []byte
	sent  uint64
	had   uint64
}

func sealedServer(t *testing.T, key []byte) string {
	t.Helper()
	m := New()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { m.Serve(w, r, Access{App: "walls", Seal: key}) }))
	t.Cleanup(func() { m.Close(); srv.Close() })
	return "ws" + strings.TrimPrefix(srv.URL, "http")
}

func dialSealed(t *testing.T, url string, key []byte) *sealedPage {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	ws, res, err := websocket.Dial(ctx, url, &websocket.DialOptions{Subprotocols: []string{SealedProtocol}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Body != nil {
		_ = res.Body.Close()
	}
	t.Cleanup(func() { _ = ws.CloseNow() })
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		t.Fatal(err)
	}
	mine := []byte("the page's hello")
	if err := ws.Write(ctx, websocket.MessageBinary, mine); err != nil {
		t.Fatal(err)
	}
	_, theirs, err := ws.Read(ctx)
	if err != nil || len(theirs) != 16 {
		t.Fatalf("the computer's hello: %x %v", theirs, err)
	}
	return &sealedPage{t: t, ws: ws, aead: aead, hello: append(mine, theirs...)}
}

func (p *sealedPage) bound(from byte, n uint64) []byte {
	return binary.BigEndian.AppendUint64(append([]byte{from}, p.hello...), n)
}

func (p *sealedPage) seal(said string) []byte {
	b := p.aead.Seal(nil, nil, append([]byte{1}, said...), p.bound(1, p.sent)) //nolint:gosec // G407: this AEAD makes its own random nonce, and takes none
	p.sent++
	return b
}

func (p *sealedPage) write(b []byte) {
	p.t.Helper()
	if err := p.ws.Write(p.t.Context(), websocket.MessageBinary, b); err != nil {
		p.t.Fatal(err)
	}
}

// read is the next message, and how the socket closed if it did.
func (p *sealedPage) read() (string, websocket.StatusCode) {
	p.t.Helper()
	ctx, cancel := context.WithTimeout(p.t.Context(), 5*time.Second)
	defer cancel()
	typ, b, err := p.ws.Read(ctx)
	if err != nil {
		return "", websocket.CloseStatus(err)
	}
	if strings.Contains(string(b), "time") {
		p.t.Error("it can be read on the way")
	}
	plain, err := p.aead.Open(nil, nil, b, p.bound(2, p.had))
	if err != nil || typ != websocket.MessageBinary || plain[0] != 1 {
		p.t.Fatalf("not sealed in order: %v", err)
	}
	p.had++
	return string(plain[1:]), 0
}

func TestSealedSocket(t *testing.T) {
	key := []byte("a key of thirty-two bytes, yes! ")
	url := sealedServer(t, key)
	p := dialSealed(t, url, key)
	for range 3 {
		p.write(p.seal(`{"id":1,"do":"time"}`))
		if got, _ := p.read(); !strings.Contains(got, `"time"`) {
			t.Fatalf("answered %s", got)
		}
	}
	good := p.seal(`{"id":2,"do":"time"}`)
	for name, b := range map[string]func(p *sealedPage) []byte{
		"from another connection": func(*sealedPage) []byte { return good },
		"as it is":                func(*sealedPage) []byte { return []byte("\x01" + `{"id":1,"do":"time"}`) },
		"empty":                   func(*sealedPage) []byte { return nil },
		"changed": func(p *sealedPage) []byte {
			b := p.seal(`{"id":1,"do":"time"}`)
			b[len(b)-1] ^= 1
			return b
		},
		"after one left out": func(p *sealedPage) []byte {
			_ = p.seal(`{"id":1,"do":"time"}`)
			return p.seal(`{"id":1,"do":"time"}`)
		},
		"back where it came from": func(p *sealedPage) []byte {
			p.write(p.seal(`{"id":1,"do":"time"}`))
			_, b, err := p.ws.Read(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			return b
		},
		"twice": func(p *sealedPage) []byte {
			b := p.seal(`{"id":1,"do":"time"}`)
			p.write(b)
			_, _ = p.read()
			return b
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := dialSealed(t, url, key)
			p.write(b(p))
			if got, code := p.read(); got != "" || code != ClosePolicy {
				t.Fatalf("taken: %q, closed with %d", got, code)
			}
		})
	}
	// Another key, and a page that doesn't seal.
	other := dialSealed(t, url, []byte("another key of thirty-two bytes!"))
	other.write(other.seal(`{"id":1,"do":"time"}`))
	if _, code := other.read(); code != ClosePolicy {
		t.Fatalf("another key: %d", code)
	}
	ws, res, err := websocket.Dial(t.Context(), url, &websocket.DialOptions{Subprotocols: []string{Protocol}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Body != nil {
		_ = res.Body.Close()
	}
	if _, _, err := ws.Read(t.Context()); websocket.CloseStatus(err) != websocket.StatusProtocolError {
		t.Fatalf("a page that doesn't seal: %v", err)
	}
}

// The page's own client over plain HTTP, against this one.
func TestSealedClient(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node isn't installed")
	}
	key := []byte("a key of thirty-two bytes, yes! ")
	url := sealedServer(t, key)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	//nolint:gosec // G204: Node on a script of this repository
	out, err := exec.CommandContext(ctx, node, "sealed.test.mjs", url).CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "passed" {
		t.Fatalf("%v: %s", err, out)
	}
}
