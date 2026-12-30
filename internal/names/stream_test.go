package names

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func streamRecord(t *testing.T, typ byte, body []byte) []byte {
	t.Helper()
	return append(binary.BigEndian.AppendUint32([]byte{typ}, uint32(len(body))), body...) //nolint:gosec // G115: test frames are small
}

func readRecord(t *testing.T, r io.Reader) (byte, []byte) {
	t.Helper()
	var header [5]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		t.Fatal(err)
	}
	body := make([]byte, binary.BigEndian.Uint32(header[1:]))
	if _, err := io.ReadFull(r, body); err != nil {
		t.Fatal(err)
	}
	return header[0], body
}

// The signed channel supplies an app and what it verified of the device. A
// captured batch cannot be used by another device or after replacement.
func TestStreamScope(t *testing.T) {
	m, wsURL := server(t)
	screen, at := visit(t, wsURL, "screen"), "wall"
	invite := screen.invites(at)
	screen.ask("listen", "names", []string{at})

	const device = "one"
	walls := Access{App: "walls"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.ServeStream(w, r, walls, device)
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	get, err := http.NewRequestWithContext(ctx, "GET", srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	get.Header.Set("Accept", "application/octet-stream")
	resp, err := srv.Client().Do(get)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	kind, key := readRecord(t, resp.Body)
	if resp.StatusCode != 200 || kind != 0 || len(key) != 16 || resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("no stream")
	}
	post := func(key []byte, n uint32, body []byte, access Access, binding string, want int) {
		t.Helper()
		b := binary.BigEndian.AppendUint32(bytes.Clone(key), n)
		req := httptest.NewRequestWithContext(ctx, "POST", "/", bytes.NewReader(append(b, body...)))
		req.Header.Set("Content-Type", "application/octet-stream")
		w := httptest.NewRecorder()
		m.ServeStream(w, req, access, binding)
		if w.Code != want {
			t.Fatalf("post %d: got %d, want %d", n, w.Code, want)
		}
	}
	other, replaced := walls, walls
	other.App, replaced.Current = "other", func() bool { return false }
	enter := streamRecord(t, 1, []byte(`{"id":1,"do":"page","key":"`+secretOf("phone")+`"}`))
	enter = append(enter, streamRecord(t, 1, []byte(`{"id":2,"do":"enter","at":"`+at+`","invite":"`+invite+`"}`))...)
	post(key, 0, enter, other, device, 404)
	post(key, 0, enter, walls, "two", 404)
	post(key, 0, enter, walls, "", 404)
	post(key, 0, enter, replaced, device, 404)
	post(make([]byte, 16), 0, enter, walls, device, 404)
	post(key, 1, enter, walls, device, 409)
	post(key, 0, append(bytes.Clone(enter), 0), walls, device, 400)
	post(key, 0, enter, walls, device, 204)
	post(key, 0, enter, walls, device, 409)
	var phone string
	for n := uint64(1); n <= 2; n++ {
		kind, body := readRecord(t, resp.Body)
		var got said
		if kind != 1 || json.Unmarshal(body, &got) != nil || got.Re != n || got.Error != "" {
			t.Fatalf("expected one answer to each request, not %s", body)
		}
		if n == 1 {
			_ = json.Unmarshal(got.Page, &phone)
		}
	}
	batch := streamRecord(t, 4, nil)
	for i := byte(1); i <= 2; i++ {
		batch = append(batch, streamRecord(t, 2, msg{name: at, data: string(i)}.bytes(t))...)
	}
	post(key, 1, batch, walls, device, 204)
	for i := byte(1); i <= 2; i++ {
		screen.gets(msg{page: phone, name: at, data: string(i)})
	}
	m.Forget("walls")
	rest, err := io.ReadAll(resp.Body)
	if end := streamRecord(t, 3, append([]byte{0x03, 0xe9}, "app replaced"...)); err != nil || !bytes.HasSuffix(rest, end) {
		t.Fatalf("the stream ended with %q, %v", rest, err)
	}
	post(key, 2, enter, walls, device, 404)
}
