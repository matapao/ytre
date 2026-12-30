package shell

import (
	"bufio"
	"bytes"
	"context"
	"github.com/matapao/ytre/internal/web"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// The fixture supplies the identity the encrypted channel authenticates.
// Exercise the actual shell routes and both shipped clients, including
// revocation while a stream is open. A page here and one on the device meet in
// a namespace.
func TestDeviceNameStream(t *testing.T) { deviceStream(t, web.Names, "testdata/name-stream.mjs") }

// The same for wires: a page here and one on the device meet at a name, and
// each changes its names while connected.
func TestDeviceWireStream(t *testing.T) { deviceStream(t, web.Wires, "testdata/wire-stream.mjs") }

func deviceStream(t *testing.T, path, script string) {
	t.Helper()
	e := newShell(t)
	rm := e.s.remote
	via := grantDemoDevice(rm)
	rm.conf.Wrap = zone
	via.proof = "key:verified"
	rm.bindAppLocked(via.proof, entryToken{device: "phone", app: "demo"})

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != path {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Upgrade") == "websocket" {
			local := e.s.appOrigin("demo")
			r.Host = strings.TrimPrefix(local, "http://")
			r.Header.Set("Origin", local)
			e.h.ServeHTTP(w, r)
			return
		}
		r.Host = remoteName
		r.Header.Set("Origin", via.origin)
		r = r.WithContext(withChannelDevice(r.Context(), []byte("verified")))
		rm.serveApp(w, r, e.h, "demo", via)
	})
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	srv := httptest.NewUnstartedServer(handler)
	srv.Config = rm.deviceServer(ctx, handler)
	srv.Start()
	defer srv.Close()

	for _, method := range []string{"GET", "POST"} {
		headers := map[string]string{"Host": strings.TrimPrefix(e.s.appOrigin("demo"), "http://"),
			"Accept": "application/octet-stream", "Content-Type": "application/octet-stream"}
		if res, _ := e.do(method, path, "", headers); res.StatusCode < 400 {
			t.Fatalf("unwrapped request started a device stream: %d", res.StatusCode)
		}
	}

	cmd := exec.CommandContext(ctx, "node", script) //nolint:gosec // G204: a fixture of this package
	cmd.Stdin = strings.NewReader(strings.Join([]string{srv.URL, via.origin, e.s.appOrigin("demo"), e.s.appToken("demo"), rm.deviceToken("phone", "demo", false)}, "\n"))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	line, readErr := bufio.NewReader(out).ReadString('\n')
	if line == "connected\n" {
		if res, _ := e.do("DELETE", "/shell/remote/devices/phone", `{"revision":1}`, nil); res.StatusCode != 204 {
			t.Errorf("revocation returned %d", res.StatusCode)
			cancel()
		}
	}
	if err := cmd.Wait(); err != nil || readErr != nil || line != "connected\n" {
		t.Fatalf("clients: %v, %v: %s", err, readErr, stderr.String())
	}
}
