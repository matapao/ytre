package device

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// browserVariable names the browser the runtime check runs in, by its absolute path.
const browserVariable = "YTRE_RUNTIME_BROWSER"

// heard is a page's report: which run and page, and what it found.
type heard struct {
	run, role string
	found     map[string]json.RawMessage
}

// The runtime check: a fixture page tries what a runtime for app code does,
// in a browser the device unit may name. Only the page's own files run; the
// worker named by its digest answers fetches; a P-256 key that can't be
// exported, kept in IndexedDB, still signs after the browser starts again;
// binary WebSocket, HKDF and AES-GCM work, with the answers Go computes; and
// a page of another origin reaches neither the document nor the storage.
func TestRuntimeCheck(t *testing.T) {
	browser := os.Getenv(browserVariable)
	if browser == "" {
		t.Skip("set " + browserVariable + " to a browser's absolute path to run the runtime check")
	}
	if !filepath.IsAbs(browser) {
		t.Fatalf("%s is %q: give the browser by its absolute path", browserVariable, browser)
	}
	page, err := os.ReadFile("testdata/check.js")
	if err != nil {
		t.Fatal(err)
	}
	worker, err := os.ReadFile("testdata/worker.js")
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(worker)
	workerPath := "/worker-" + hex.EncodeToString(sum[:]) + ".js"
	ikm, salt, iv := random(32), random(16), random(12)

	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr, ok := l.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatalf("listening at %v", l.Addr())
	}
	port := addr.Port
	device, other := fmt.Sprintf("http://a.localhost:%d", port), fmt.Sprintf("http://b.localhost:%d", port)
	reports := make(chan heard, 8)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /check.html", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; connect-src 'self'; worker-src 'self'; frame-src "+other)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, `<!doctype html><meta charset="utf-8"><title>Runtime check</title><script src="/check.js"></script><script>window.inlineRan = true</script>`)
	})
	script := func(body []byte) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/javascript")
			w.Header().Set("Cache-Control", "no-store")
			_, _ = w.Write(body)
		}
	}
	mux.HandleFunc("GET /check.js", script(page))
	mux.HandleFunc("GET "+workerPath, script(worker)) // and no other worker name
	mux.HandleFunc("GET /answer", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "server") })
	mux.HandleFunc("GET /socket", func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = ws.CloseNow() }()
		if typ, b, err := ws.Read(r.Context()); err == nil {
			_ = ws.Write(r.Context(), typ, b)
		}
	})
	mux.HandleFunc("POST /report", func(w http.ResponseWriter, r *http.Request) {
		var found map[string]json.RawMessage
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&found) != nil {
			http.Error(w, "not a report", http.StatusBadRequest)
			return
		}
		reports <- heard{run: r.URL.Query().Get("run"), role: r.URL.Query().Get("role"), found: found}
	})
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(l) }()
	t.Cleanup(func() { _ = srv.Close() })

	profile := t.TempDir()
	b64 := base64.StdEncoding.EncodeToString
	first := device + "/check.html?" + url.Values{"run": {"1"}, "role": {"device"}, "worker": {workerPath},
		"ikm": {b64(ikm)}, "salt": {b64(salt)}, "iv": {b64(iv)}, "other": {other + "/check.html?run=1&role=other"}}.Encode()
	got := open(t, browser, profile, first, reports, "device", "other")
	for role, names := range map[string][]string{"device": {"csp", "worker", "key", "socket", "cipher", "apart"}, "other": {"apart"}} {
		for _, name := range names {
			var r struct {
				OK     bool
				Detail string
			}
			if json.Unmarshal(got[role].found[name], &r) != nil || !r.OK {
				t.Errorf("%s, %s: %s", role, name, got[role].found[name])
			}
		}
	}
	found := got["device"].found
	var sealed, pub, sig string
	_ = json.Unmarshal(found["sealed"], &sealed)
	_ = json.Unmarshal(found["pub"], &pub)
	_ = json.Unmarshal(found["sig"], &sig)
	key, err := hkdf.Key(sha256.New, ikm, salt, "ytre runtime check", 32)
	if err != nil {
		t.Fatal(err)
	}
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	if want := b64(gcm.Seal(nil, iv, []byte("the same on every runtime"), nil)); sealed != want {
		t.Errorf("AES-GCM with an HKDF key: %s, Go makes %s", sealed, want)
	}
	public := verify(t, pub, sig, "run 1", nil)

	// Started again with the same profile: the same key signs.
	again := open(t, browser, profile, device+"/check.html?run=2&role=device", reports, "device")
	var signed struct{ OK bool }
	if json.Unmarshal(again["device"].found["key"], &signed) != nil || !signed.OK {
		t.Fatalf("the key after a restart: %s", again["device"].found["key"])
	}
	_ = json.Unmarshal(again["device"].found["sig"], &sig)
	verify(t, "", sig, "run 2", public)
}

// random is n random bytes.
func random(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return b
}

// open runs the browser with profile at link until each role has reported,
// then ends it as its service manager does, and waits for it to end.
func open(t *testing.T, browser, profile, link string, reports <-chan heard, roles ...string) map[string]heard {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	args := []string{"--user-data-dir=" + profile, "--no-first-run", "--no-default-browser-check", "--disable-background-networking",
		"--disable-component-update", "--disable-sync", "--disable-default-apps", "--disable-breakpad", "--use-mock-keychain",
		"--host-resolver-rules=MAP a.localhost 127.0.0.1,MAP b.localhost 127.0.0.1,MAP * ~NOTFOUND,EXCLUDE 127.0.0.1"}
	if !strings.Contains(filepath.Base(browser), "headless") {
		args = append(args, "--headless") // a browser with a screen, as on a computer that tries the check
	}
	cmd := exec.CommandContext(ctx, browser, append(args, link)...) //nolint:gosec // G204: the browser the person running the test named
	endTogether(cmd)
	cmd.WaitDelay = 20 * time.Second
	var out strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	got := map[string]heard{}
	for len(got) < len(roles) {
		select {
		case h := <-reports:
			got[h.role] = h
		case <-ctx.Done():
			cancel()
			_ = cmd.Wait()
			t.Fatalf("no report from %v; the browser said:\n%s", roles, out.String())
		}
	}
	ending := time.Now()
	cancel()
	_ = cmd.Wait()
	if took := time.Since(ending); took >= cmd.WaitDelay {
		t.Fatalf("the browser took %v to end; the browser said:\n%s", took.Round(time.Second), out.String())
	}
	return got
}

// verify checks sig, a Web Crypto ECDSA P-256 signature of text, with the key
// pub (SPKI, base64) or public, and returns the key.
func verify(t *testing.T, pub, sig, text string, public *ecdsa.PublicKey) *ecdsa.PublicKey {
	t.Helper()
	if public == nil {
		der, err := base64.StdEncoding.DecodeString(pub)
		if err != nil {
			t.Fatalf("the public key: %v", err)
		}
		k, err := x509.ParsePKIXPublicKey(der)
		var ok bool
		if public, ok = k.(*ecdsa.PublicKey); err != nil || !ok {
			t.Fatalf("the public key: %v", err)
		}
	}
	raw, err := base64.StdEncoding.DecodeString(sig)
	if err != nil || len(raw) != 64 {
		t.Fatalf("the signature of %q: %v, %d bytes", text, err, len(raw))
	}
	digest := sha256.Sum256([]byte(text))
	r, s := new(big.Int).SetBytes(raw[:32]), new(big.Int).SetBytes(raw[32:])
	if !ecdsa.Verify(public, digest[:], r, s) {
		t.Fatalf("the signature of %q doesn't verify", text)
	}
	return public
}
