package shell

// Wrapped devices use the existing home, app and approval handlers. The
// channel authenticates a browser key. Possession alone grants no access.

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/matapao/ytre/internal/channel"
	"github.com/matapao/ytre/internal/jsonutil"
	"github.com/matapao/ytre/internal/pagehost"
	"github.com/matapao/ytre/internal/web"
)

type wrappedRelay struct {
	channel.Server
	key  *ecdsa.PrivateKey
	pin  string
	apps map[string]entryToken // short-lived entry tokens, held under remote.mu
}

func (rm *remote) channelID() string {
	if rm.conf.Wrap == "" {
		return rm.conf.GrantID
	}
	return hashOf(strings.Join([]string{rm.conf.GatewayPin, rm.conf.Wrap, rm.conn, rm.conf.HostSigner, rm.conf.GrantID}, "\x00"))
}

// Keep the browser signing identity separate from both legs of transport TLS.
// Never silently change the anchor of previously issued links.
func (rm *remote) ensureChannelKeyLocked() error {
	if rm.wrapped.key != nil {
		return nil
	}
	const file = "browser-key.pem"
	dir, err := confinedRoot(rm.dir)
	if err != nil {
		return err
	}
	defer func() { _ = dir.Close() }()
	der, err := privatePEM(dir, file, "EC PRIVATE KEY")
	var key *ecdsa.PrivateKey
	switch {
	case errors.Is(err, os.ErrNotExist) && len(rm.names) == 0:
		key, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return err
		}
		der, err = x509.MarshalECPrivateKey(key)
		if err != nil {
			return err
		}
		defer clear(der)
		if err := writeAtomic(filepath.Join(rm.dir, file), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der})); err != nil {
			return err
		}
	case err != nil:
		return err
	default:
		defer clear(der)
		key, err = x509.ParseECPrivateKey(der)
		if err != nil || key.Curve != elliptic.P256() {
			return errors.New("invalid browser signing key")
		}
	}
	pub, err := key.PublicKey.Bytes()
	if err != nil {
		return err
	}
	rm.wrapped.key, rm.wrapped.pin = key, base64.RawURLEncoding.EncodeToString(pub)
	return nil
}

// The page host gets only a random page name and the root path. The browser
// removes the fragment before making a network request or starting the app.
func (wr *wrappedRelay) fragment(host string, values url.Values) string {
	values.Set("n", host)
	values.Set("k", wr.pin)
	values.Set("h", pagehost.WorkerHash())
	return "/#" + values.Encode()
}

// A Home key belongs to exactly one pairing. An entry token authorizes a fresh
// worker key for one installation and revision, for at most five minutes.
// Only Home can renew it. Neither side saves app signing authority to disk.
func (rm *remote) bindAppLocked(proof string, grant entryToken) bool {
	now := time.Now()
	if old, ok := rm.wrapped.apps[proof]; ok && now.Before(old.until) &&
		(old.device != grant.device || old.app != grant.app) {
		return false
	}
	if rm.wrapped.apps == nil {
		rm.wrapped.apps = make(map[string]entryToken)
	}
	for k, v := range rm.wrapped.apps {
		if !now.Before(v.until) || v.device == grant.device && v.app == grant.app {
			delete(rm.wrapped.apps, k)
		}
	}
	grant.until = now.Add(5 * time.Minute)
	rm.wrapped.apps[proof] = grant
	return true
}

func (rm *remote) homeProofLocked(proof string) *Device {
	for _, d := range rm.devices {
		if !d.Direct && !gone(d) && d.Keys[deviceHome] == proof {
			return d
		}
	}
	return nil
}

func (rm *remote) wrappedDevice(key string, via deviceRoute) *Device {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	if via.proof == "" || rm.off || rm.conf.Wrap == "" || via.origin != "https://"+rm.names[key] {
		return nil
	}
	var d *Device
	if key == deviceHome {
		d = rm.homeProofLocked(via.proof)
		if d == nil {
			return nil
		}
	} else {
		p, ok := rm.wrapped.apps[via.proof]
		d = rm.devices[p.device]
		if !ok || p.app != key || !time.Now().Before(p.until) || d == nil || d.Direct ||
			gone(d) || !d.Approved || p.revision != d.Revision || !d.reaches(key) {
			return nil
		}
	}
	cp := *d
	cp.Keys, cp.Apps = nil, slices.Clone(d.Apps)
	return &cp
}

func (rm *remote) serveWrapped(w http.ResponseWriter, r *http.Request, name string) {
	origin := r.Header.Get("Origin")
	host, ok := strings.CutPrefix(origin, "https://")
	app := rm.keyFor(host)
	rm.mu.Lock()
	key, pin := rm.wrapped.key, rm.wrapped.pin
	valid := ok && app != "" && key != nil && rm.conf.Wrap != "" && !rm.off &&
		rm.names[app] == host && rm.conn == name && r.Host == name
	rm.mu.Unlock()
	if !valid {
		http.NotFound(w, r)
		return
	}
	web.AllowOrigin(w.Header(), origin)
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodOptions {
		if r.Header.Get("Access-Control-Request-Method") != http.MethodPost ||
			!strings.EqualFold(r.Header.Get("Access-Control-Request-Headers"), "content-type") {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Access-Control-Allow-Methods", "POST")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		w.Header().Set("Access-Control-Max-Age", "600")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	conn := http.NewResponseController(w)
	defer func() { _ = conn.SetWriteDeadline(time.Time{}) }() // the connection's next request has its own
	rm.wrapped.Serve(w, r, key, func(device, data []byte, send func([]byte) error) error {
		via := deviceRoute{origin: origin, proof: "key:" + hashOf(name+"\x00"+pin+"\x00"+origin+"\x00"+string(device))}
		q, err := wrappedRequest(r, host, device, data)
		if err != nil {
			return err
		}
		out := &wrappedResponse{header: make(http.Header), send: send, limit: conn.SetWriteDeadline}
		if app == deviceHome {
			if q.Method == http.MethodGet && q.RequestURI == web.Worker {
				// Only an approved Home may ask the pinned shell which
				// worker to install. Keep the digest inside the channel.
				if d := rm.wrappedDevice(deviceHome, via); d != nil && d.Approved {
					out.Header().Set("X-WebApps-Worker", pagehost.WorkerHash())
					out.WriteHeader(http.StatusNoContent)
				} else {
					out.WriteHeader(http.StatusUnauthorized)
				}
			} else {
				rm.serveHome(out, q, via)
			}
		} else if a, ok := rm.s.verifiedApp(app); ok {
			rm.serveApp(out, q, rm.next, a.ID, via)
		} else {
			http.NotFound(out, q)
		}
		return out.FlushError()
	})
}

var errChannelRequest = errors.New("invalid browser request")

// Each request starts with one bounded JSON line. Nothing supplied by
// the browser chooses the host, connection, cookie or authenticated origin.
func wrappedRequest(r *http.Request, host string, device, data []byte) (*http.Request, error) {
	head, body, ok := bytes.Cut(data, []byte{'\n'})
	var meta struct {
		Method  string            `json:"method"`
		Path    string            `json:"path"`
		Headers map[string]string `json:"headers"`
	}
	if !ok || len(head) > 32<<10 || jsonutil.DecodeCommand(head, &meta) != nil ||
		!strings.HasPrefix(meta.Path, "/") || strings.ContainsAny(meta.Path, "#\\") {
		return nil, errChannelRequest
	}
	switch meta.Method {
	case "GET", "HEAD":
		if len(body) != 0 {
			return nil, errChannelRequest
		}
	case "POST", "PUT", "PATCH", "DELETE":
	default:
		return nil, errChannelRequest
	}
	u, err := url.ParseRequestURI(meta.Path)
	if err != nil || u.IsAbs() || u.Host != "" || strings.ContainsAny(u.Path, "\x00\r\n\\") ||
		strings.Contains(strings.ToLower(u.RawPath), "%2f") { // it would say another path once decoded
		return nil, errChannelRequest
	}
	ctx := withRoomDevice(r.Context(), device)
	q, err := http.NewRequestWithContext(ctx, meta.Method, "https://"+host+meta.Path, bytes.NewReader(body))
	if err != nil || q.URL.Path != pagePath(q) || q.Host != host {
		return nil, errChannelRequest
	}
	q.RequestURI = meta.Path
	q.Header.Set("Origin", "https://"+host)
	for k, v := range meta.Headers {
		switch k {
		case "accept", "accept-language", "content-type", "authorization", "x-authorization", "if-match", "range", "x-webapps-installation", "x-webapps-instance", "x-webapps-browser", "last-event-id":
		default:
			return nil, errChannelRequest
		}
		if strings.ContainsAny(v, "\x00\r\n") {
			return nil, errChannelRequest
		}
		q.Header.Set(k, v)
	}
	return q, nil
}

// alone is added to the policy of a page in a sandbox of its own. The worker
// answers for pages of the app's origin alone, so what such a page asked its
// address for would go to the page host, by the file's name. It has what it
// holds itself.
const alone = ", default-src 'unsafe-inline' 'wasm-unsafe-eval' data: blob:"

// The first authenticated record is the response metadata. Subsequent
// records stream binary bodies and server-sent events without buffering.
type wrappedResponse struct {
	header  http.Header
	send    func([]byte) error
	limit   func(time.Time) error // the connection's write deadline
	own     bool                  // the handler set one
	started bool
	err     error
}

// SetWriteDeadline passes a handler's own time limit on to the connection.
// Without one, each record has turnWait: a reader that went without a word
// would otherwise keep one of the channel's places.
func (w *wrappedResponse) SetWriteDeadline(t time.Time) error {
	if w.own = !t.IsZero(); !w.own {
		t = time.Now().Add(turnWait)
	}
	return w.limit(t)
}

func (w *wrappedResponse) pass(b []byte) error {
	for record := range slices.Chunk(b, 64<<10) {
		if !w.own {
			_ = w.limit(time.Now().Add(turnWait))
		}
		if err := w.send(record); err != nil {
			return err
		}
	}
	return nil
}

func (w *wrappedResponse) Header() http.Header { return w.header }

func (w *wrappedResponse) WriteHeader(code int) {
	if w.started {
		return
	}
	w.started = true
	headers := map[string]string{}
	for _, k := range web.Relayed {
		if v := w.header.Get(k); v != "" {
			headers[k] = v
		}
	}
	if csp := "Content-Security-Policy"; strings.HasPrefix(headers[csp], "sandbox ") {
		headers[csp] += alone
	}
	b, err := json.Marshal(struct {
		Status  int               `json:"status"`
		Headers map[string]string `json:"headers"`
	}{code, headers})
	if err != nil || len(b) > 32<<10 {
		w.err = io.ErrShortBuffer
		return
	}
	w.err = w.pass(b)
}

func (w *wrappedResponse) Write(b []byte) (int, error) {
	if !w.started && len(b) > 0 && w.header.Get("Content-Type") == "" {
		w.header.Set("Content-Type", http.DetectContentType(b))
	}
	if err := w.FlushError(); err != nil {
		return 0, err
	}
	w.err = w.pass(b)
	if w.err != nil {
		return 0, w.err
	}
	return len(b), nil
}
func (w *wrappedResponse) FlushError() error {
	if !w.started {
		w.WriteHeader(http.StatusOK)
	}
	return w.err
}
func (w *wrappedResponse) Flush() { _ = w.FlushError() }
