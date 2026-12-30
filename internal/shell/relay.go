package shell

// The relay: how devices, AI chats and, for what is public, anyone reach this
// shell from anywhere, through a public gateway and the hub's subjects (indre's
// transport). It opens no port for this: it goes to the hub itself, as enroll.go
// or `remote join` set it up.
//
// With -wrap, everything comes on the control channel (control.go): the gateway
// ends the TLS and starts another to this shell's own key. What a device sends
// there was encrypted in its browser (wrap.go).
//
// An older profile has that channel for AI chats alone, and data streams for
// the rest. The TLS of a sealed name ends here, under the shell's own root
// (ownroot.go), and so does a public name's (the home, public apps), unless the
// gateway is set to end it. The TLS of a random name under the gateway's zone
// ends in the gateway, which passes on what was sent, as it came, with the name.
//
// Every name but a public one is random, and says nothing of the app, the shell
// or the person. Nothing of a connection is logged.

import (
	"cmp"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/matapao/indre/transport"
	"github.com/matapao/indre/x/reach"
	"github.com/matapao/ytre/internal/pagehost"
	"github.com/matapao/ytre/internal/web"
	"github.com/nats-io/jwt/v2"
	"github.com/nats-io/nats.go"
	"golang.org/x/crypto/acme"
	"golang.org/x/crypto/acme/autocert"
)

// relayConn is the shell's way to the hub. The remote's mu is held.
type relayConn struct {
	hub         []*nats.Conn       // one for each road, nil while the hub refuses it
	stop        context.CancelFunc // ends them; nil while the relay is off
	stopped     chan struct{}      // closed once the connections stop ends have closed
	publicPages map[net.Conn]bool  // connections HTTP handed off to the live sockets of pages at a public address
}

// atHubLocked says whether the hub passes the shell all it should now.
func (rm *remote) atHubLocked() bool {
	away := func(nc *nats.Conn) bool { return nc == nil || !nc.IsConnected() }
	return len(rm.hub) != 0 && !slices.ContainsFunc(rm.hub, away)
}

// RemoteJoin keeps the hub's address, the apps' names and this shell's
// credentials, for the shell to connect as it starts. The shell's name at the
// hub is its credentials' user. caFile, if given, is the hub's own CA: then it
// alone is trusted for the hub's TLS, not the system's. certFile is the shell's
// certificate at the hub's door, for a hub that has one.
func RemoteJoin(data string, conf RemoteConf, credsFile, caFile, certFile string) (RemoteConf, error) {
	lock, err := lockProfile(data)
	if err != nil {
		return conf, err
	}
	defer func() { _ = lock.Close() }()
	creds, err := os.ReadFile(credsFile) //nolint:gosec // the file the person names
	if err != nil {
		return conf, err
	}
	defer clear(creds)
	var ca, cert []byte
	if caFile != "" {
		if ca, err = os.ReadFile(caFile); err != nil { //nolint:gosec // the file the person names
			return conf, err
		}
	}
	if certFile != "" {
		if cert, err = os.ReadFile(certFile); err != nil { //nolint:gosec // the file the person names
			return conf, err
		}
	}
	return joinWith(data, conf, creds, ca, cert)
}

// joinWith is RemoteJoin with what is in the files.
func joinWith(data string, conf RemoteConf, creds, ca, cert []byte) (RemoteConf, error) {
	if err := transport.CheckHub(conf.Hub); err != nil {
		return conf, err
	}
	if conf.Door != "" || cert != nil {
		if err := checkDoor(conf.Door); err != nil {
			return conf, err
		}
		if _, err := doorPair(creds, cert); err != nil {
			return conf, err
		}
	}
	if err := conf.checkChannel(); err != nil {
		return conf, err
	}
	conf.Zone = strings.ToLower(conf.Zone)
	conf.Pinned = ca != nil
	if ca != nil && !x509.NewCertPool().AppendCertsFromPEM(ca) {
		return conf, errors.New("the hub's CA: no PEM certificate")
	}
	tok, err := jwt.ParseDecoratedJWT(creds)
	if err != nil {
		return conf, errors.New("missing credential token")
	}
	uc, err := jwt.DecodeUserClaims(tok)
	if err != nil {
		return conf, errors.New("invalid credential token")
	}
	validation := jwt.CreateValidationResults()
	uc.Validate(validation)
	if validation.IsBlocking(true) {
		return conf, errors.New("invalid or expired credentials")
	}
	key, err := jwt.ParseDecoratedUserNKey(creds)
	if err != nil {
		return conf, errors.New("credentials need a user key")
	}
	defer key.Wipe()
	seed, err := key.Seed()
	if err != nil {
		return conf, errors.New("credentials need a user seed")
	}
	defer clear(seed)
	// The SDK verifies the public subject against the seed, then formats
	// exactly one credential pair as the NATS client will read it.
	creds, err = jwt.FormatUserConfig(tok, seed)
	if err != nil {
		return conf, errors.New("the key does not match the credentials")
	}
	defer clear(creds)
	if !transport.ValidHost(uc.Name) {
		return conf, errors.New("credentials: the user is no host's name (8 to 32 of a-z and 0-9)")
	}
	if (conf.Wrap != "" || conf.HostSigner != "") && !scopedHost(uc, uc.Name, conf.HostSigner) {
		return conf, errors.New("expected scoped host credentials from the pinned host signer")
	}
	conf.Host = uc.Name
	dir := remoteDir(data)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return conf, err
	}
	// Write the inactive credential pair first. Replacing remote.json is the
	// single publication point, including after a crash. Existing profiles
	// and first enrollments use the original filenames.
	config := filepath.Join(dir, "remote.json")
	var old RemoteConf
	b, err := os.ReadFile(config) //nolint:gosec // fixed remote.json inside the selected profile
	switch {
	case err == nil:
		if json.Unmarshal(b, &old) != nil {
			return conf, errors.New("cannot read the existing relay settings")
		}
		conf.Alternate = !old.Alternate
	case errors.Is(err, os.ErrNotExist):
		conf.Alternate = false
	default:
		return conf, err
	}
	conf.GrantID = old.GrantID
	if old.Host != "" && (old.Wrap != "" || conf.Wrap != "") &&
		(old.Wrap != conf.Wrap || old.Host != conf.Host || old.ConnZone != conf.ConnZone ||
			old.HostSigner != conf.HostSigner || old.GatewayPin != conf.GatewayPin) {
		conf.GrantID = randID()
	}
	for _, pair := range []RemoteConf{old, conf} {
		for _, file := range []string{"host.creds", hubCA, hostCert} {
			fi, err := os.Lstat(pair.hubFile(dir, file))
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return conf, err
			}
			if !fi.Mode().IsRegular() {
				return conf, errors.New("unexpected file in the relay settings")
			}
		}
	}
	conf.Installations = map[string]string{}
	for _, app := range conf.Public {
		if !appID.MatchString(app) {
			return conf, errors.New("invalid public app id")
		}
		conf.Installations[app] = metaOf(data, app).Installation
	}
	if err := writeAtomic(conf.hubFile(dir, "host.creds"), creds); err != nil {
		return conf, err
	}
	for name, b := range map[string][]byte{hubCA: ca, hostCert: cert} {
		file := conf.hubFile(dir, name)
		if b != nil {
			err = writeAtomic(file, b)
		} else if err = os.Remove(file); errors.Is(err, os.ErrNotExist) {
			err = nil
		}
		if err != nil {
			return conf, err
		}
	}
	b, err = json.MarshalIndent(conf, "", "  ")
	if err != nil {
		return conf, err
	}
	return conf, writeAtomic(config, b)
}

func (conf RemoteConf) hubFile(dir, name string) string {
	if conf.Alternate {
		name = "alternate-" + name
	}
	return filepath.Join(dir, name)
}

// Remember the CA of a pre-existing enrollment before the first connection.
// From then on, losing the file cannot silently change the trust roots.
func (rm *remote) checkHub() error {
	rm.conf.Zone = strings.ToLower(rm.conf.Zone)
	if err := transport.CheckHub(rm.conf.Hub); err != nil {
		return err
	}
	if rm.conf.Door != "" {
		if err := checkDoor(rm.conf.Door); err != nil {
			return err
		}
	}
	if err := rm.conf.checkChannel(); err != nil {
		return err
	}
	// A previously saved configuration must meet the same requirement as a
	// new join before it can change settings or connect to the hub.
	if rm.conf.Wrap != "" {
		if err := rm.conf.checkControlCredentials(rm.dir); err != nil {
			return err
		}
	}
	if rm.conf.Pinned {
		return nil
	}
	_, err := os.Stat(rm.conf.hubFile(rm.dir, hubCA))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	rm.conf.Pinned = true
	b, err := json.MarshalIndent(rm.conf, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(rm.dir, "remote.json"), b)
}

// ours says whether n is a name of this shell under its zone: one made before
// a join to another zone or as another host is none.
func (rm *remote) ours(n string) bool {
	conf, _ := rm.confNow()
	if conf.Wrap != "" {
		label, ok := strings.CutSuffix(n, "."+conf.Wrap)
		return ok && pagehost.ValidLabel(label)
	}
	parse := transport.HostOf
	if conf.Own {
		parse = transport.SealedHostOf
	}
	host, ok := parse(n, conf.Zone)
	return ok && host == conf.Host
}

// connectorOurs says whether n is this shell's connector name as its
// settings name it now: under connectorZone, for this host. One made under
// another zone (as the own-root variant once made under its sealed zone,
// which no public certificate covers) is none, and the next AI chat added
// makes a new one.
// On the control channel, it is also the name of the key kept for it.
func (rm *remote) connectorOurs(n string) bool {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	return rm.connectorOursLocked(n)
}

// connectorOursLocked is connectorOurs, with mu held (and so the settings,
// which change only with it too).
func (rm *remote) connectorOursLocked(n string) bool {
	host, ok := transport.HostOf(n, rm.conf.connectorZone())
	if !ok || host != rm.conf.Host || n != strings.ToLower(n) {
		return false
	}
	if rm.conf.Control {
		if rm.connPin == nil || rm.connPin.name != n {
			ck, err := loadConnectorKey(rm.dir, rm.conf.Host, rm.conf.connectorZone())
			if err != nil || ck.name != n {
				return false
			}
			rm.connPin = ck
		}
	}
	return true
}

// confNow is the hub's settings as joined, and whether the shell is: for
// what doesn't hold mu (enroll changes them while the shell serves).
func (rm *remote) confNow() (RemoteConf, bool) {
	rm.confMu.RLock()
	defer rm.confMu.RUnlock()
	return rm.conf, rm.joined
}

// nameLocked makes key's name (an app's, or deviceHome's), if it has none and
// can have one.
func (rm *remote) nameLocked(key string) {
	if rm.names[key] != "" {
		return
	}
	switch {
	case rm.conf.Wrap != "":
		rm.newPageLocked(key)
	case rm.conf.Zone == "":
		return
	case rm.conf.Own:
		rm.names[key] = transport.NewSealedName(rm.conf.Host, rm.conf.Zone)
	default:
		rm.names[key] = transport.NewName(rm.conf.Host, rm.conf.Zone)
	}
}

// keyFor looks up an assigned name. Only HTTP requests need app file checks.
func (rm *remote) keyFor(name string) string {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	return rm.keyForLocked(strings.ToLower(name))
}

func (rm *remote) keyForLocked(name string) string {
	for key, n := range rm.names {
		if n == name {
			return key
		}
	}
	return ""
}

// publicFor is what a public name serves: the home, or an installed app.
func (rm *remote) publicFor(name string) (app string, home, ok bool) {
	name = strings.ToLower(name)
	conf, _ := rm.confNow()
	if conf.Home != "" && name == conf.Home {
		return "", true, true
	}
	app = conf.Public[name]
	if app == "" || metaOf(rm.s.data, app).Installation != conf.Installations[app] {
		return "", false, false
	}
	if _, installed := rm.s.verifiedApp(app); !installed {
		return "", false, false
	}
	return app, false, true
}

// road is one kind of stream the shell takes at the hub, over a connection of
// its own: one the hub refuses leaves the other as it is.
type road struct {
	listen func(nc *nats.Conn, host string, most int) (*transport.Listener, error)
	serve  func(ctx context.Context, l net.Listener) error // until ctx or l ends
}

// roads are the ones conf has, with what each needs in place.
func (rm *remote) roads(conf RemoteConf) ([]road, error) {
	var roads []road
	if conf.Wrap != "" {
		rm.mu.Lock()
		defer rm.mu.Unlock()
		if err := rm.ensureConnectorLocked(); err != nil {
			return nil, err
		}
		if err := rm.ensureChannelKeyLocked(); err != nil {
			return nil, err
		}
	} else {
		tc, err := rm.dataTLS(conf)
		if err != nil {
			return nil, err
		}
		roads = append(roads, road{transport.Listen, func(ctx context.Context, l net.Listener) error { return rm.serveData(ctx, l, tc) }})
	}
	if conf.Control {
		if err := conf.checkControlCredentials(rm.dir); err != nil {
			return nil, err
		}
		roads = append(roads, road{transport.ListenControl, rm.serveControl})
	}
	return roads, nil
}

// connect goes to the hub and serves the streams it takes there, until
// disconnect or ctx (the shell's) ends. The client finds a hub that is away
// again by itself. One that refuses the shell is asked again, and a client
// that was closed for good, as one refused twice is, is replaced. The log says
// why, and the same again after an hour at the soonest. switching is held.
func (rm *remote) connect(ctx context.Context) error {
	if rm.next == nil || rm.stop != nil {
		return nil // not serving yet, or on already
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	conf, _ := rm.confNow()
	status := func(*nats.Conn) {
		rm.mu.Lock()
		if ctx.Err() == nil {
			rm.changedLocked()
		}
		rm.mu.Unlock()
	}
	opts := []nats.Option{nats.UserCredentials(conf.hubFile(rm.dir, "host.creds")),
		nats.MaxReconnects(-1), nats.Name("ytre"), nats.RetryOnFailedConnect(true),
		nats.ConnectHandler(status), nats.ReconnectHandler(status),
		nats.DisconnectErrHandler(func(c *nats.Conn, _ error) { status(c) })}
	ca, err := os.ReadFile(conf.hubFile(rm.dir, hubCA))
	if err == nil {
		o, err := hubTLS(ca)
		if err != nil {
			return err
		}
		opts = append(opts, o)
	} else if conf.Pinned || !errors.Is(err, os.ErrNotExist) {
		return errors.New("cannot read the hub's CA")
	}
	address, certified := conf.Hub, true
	door := rm.door(conf)
	if door != "" {
		_, err := conf.doorPair(rm.dir)
		address, certified = door, err == nil
		opts = append(opts, showing(func() (tls.Certificate, error) { return conf.doorPair(rm.dir) })...)
	}
	roads, err := rm.roads(conf)
	if err != nil {
		return err
	}

	relayCtx, stop := context.WithCancel(ctx)
	stopped, hub := make(chan struct{}), make([]*nats.Conn, len(roads))
	rm.mu.Lock()
	rm.hub, rm.stop, rm.stopped = hub, stop, stopped
	rm.publicPages = make(map[net.Conn]bool)
	rm.mu.Unlock()
	at := func(i int, nc *nats.Conn) {
		rm.mu.Lock()
		hub[i] = nc
		rm.changedLocked()
		rm.mu.Unlock()
	}
	var certifying sync.Mutex // one certificate, whichever road asks first
	take := func(i int) (*transport.Listener, *nats.Conn, error) {
		if door != "" {
			certifying.Lock()
			err := rm.certified(relayCtx, conf)
			certifying.Unlock()
			if err != nil {
				return nil, nil, err
			}
		}
		nc, err := transport.ConnectHub(address, opts...)
		if err != nil {
			return nil, nil, err
		}
		l, err := roads[i].listen(nc, conf.Host, localConnections)
		if err != nil {
			nc.Close()
			return nil, nil, err
		}
		at(i, nc)
		return l, nc, nil
	}
	var serving sync.WaitGroup
	for i, r := range roads {
		var l *transport.Listener
		var nc *nats.Conn
		var err error
		if certified {
			l, nc, err = take(i) // here, so what connect was called for can be asked of the shell at once
		}
		serving.Go(func() {
			if !certified {
				l, nc, err = take(i) // here, so that the shell starts without waiting for its certificate
			}
			said, when := "", time.Time{}
			for ; ; l, nc, err = take(i) {
				if err == nil {
					if nc.IsConnected() {
						said = ""
					}
					err = r.serve(relayCtx, l)
					at(i, nil)
					if relayCtx.Err() != nil {
						rm.closeRelaySockets()
						if nc.IsConnected() {
							_ = nc.FlushTimeout(2 * time.Second)
						}
					}
					if errors.Is(err, nats.ErrConnectionClosed) {
						err = cmp.Or(nc.LastError(), err)
					}
					nc.Close()
				}
				if relayCtx.Err() != nil {
					return
				}
				if why := err.Error(); why != said || time.Since(when) > time.Hour {
					said, when = why, time.Now()
					slog.Warn("relay: the hub", "err", why)
				}
				select {
				case <-relayCtx.Done():
					return
				case <-time.After(rm.hubAgain):
				}
			}
		})
	}
	go func() {
		serving.Wait()
		close(stopped)
	}()
	slog.Info("relay: on", "control", conf.Control)
	return nil
}

// serveControl serves the control streams l takes, until ctx or l ends.
func (rm *remote) serveControl(ctx context.Context, l net.Listener) error {
	srv := rm.controlServer(ctx)
	defer func() { _ = srv.Close() }()
	defer context.AfterFunc(ctx, func() { _ = srv.Close() })()
	return srv.Serve(tls.NewListener(l, rm.controlTLS()))
}

// serveData serves a legacy profile's data streams, until ctx or l ends: its
// public and its devices' names. One the gateway ended the TLS of comes with
// its name, and the TLS of any other ends here, with tc.
func (rm *remote) serveData(ctx context.Context, l net.Listener, tc *tls.Config) error {
	hs := rm.deviceServer(ctx, rm.relayHandler(rm.next))
	hs.Protocols = new(http.Protocols)
	hs.Protocols.SetHTTP1(true)
	hs.Protocols.SetHTTP2(true)
	hs.Protocols.SetUnencryptedHTTP2(true)
	plain, sealed := newConnQueue(l.Addr()), newConnQueue(l.Addr())
	var serving sync.WaitGroup
	defer serving.Wait()
	defer func() { _ = hs.Close() }()
	defer context.AfterFunc(ctx, func() { _ = hs.Close(); _ = l.Close() })()
	for _, q := range []net.Listener{plain, tls.NewListener(sealed, tc)} {
		serving.Go(func() { _ = hs.Serve(q) })
	}
	for {
		c, err := l.Accept()
		if err != nil {
			return err
		}
		q := sealed
		if transport.NameOf(c) != "" {
			q = plain
		}
		if !q.put(c) {
			_ = c.Close()
		}
	}
}

// Only legacy profiles use public certificates or a local device root.
func (rm *remote) dataTLS(conf RemoteConf) (*tls.Config, error) {
	tc := rm.tls
	if tc == nil {
		// Let's Encrypt, whose check comes through the tunnel too, for the public
		// names alone: the random ones' TLS ends at the gateway.
		m := &autocert.Manager{
			Prompt: autocert.AcceptTOS,
			Cache:  autocert.DirCache(filepath.Join(rm.dir, "certs")),
			Client: &acme.Client{HTTPClient: reach.Client(reach.Public.Transport(), time.Minute)},
			HostPolicy: func(_ context.Context, name string) error {
				if _, _, public := rm.publicFor(name); !public {
					return errors.New("not a public name")
				}
				return nil
			},
		}
		tc = m.TLSConfig()
		tc.MinVersion = tls.VersionTLS12
	}
	if conf.Own && conf.Zone != "" {
		own, err := loadOwnRoot(filepath.Join(rm.dir, "root"), conf.Host, conf.Zone)
		if err != nil {
			return nil, fmt.Errorf("the shell's own root: %w", err)
		}
		rm.mu.Lock()
		rm.own = own
		rm.mu.Unlock()
		tc = tc.Clone()
		public := tc.GetCertificate
		tc.GetCertificate = func(h *tls.ClientHelloInfo) (*tls.Certificate, error) {
			name := strings.ToLower(h.ServerName)
			if rm.ours(name) {
				// A matching suffix alone must not grow the certificate cache.
				if rm.keyFor(name) == "" {
					return nil, errors.New("unassigned device name")
				}
				return own.cert(name)
			}
			if public == nil {
				return nil, errors.New("no certificate for " + name)
			}
			return public(h)
		}
	}
	return tc, nil
}

// HTTP handed the pages' WebSockets off. Send their EOF and flush it before
// closing NATS, otherwise the gateway can wait indefinitely.
func (rm *remote) closeRelaySockets() {
	rm.mu.Lock()
	active := rm.deviceConnsLocked(func(d *Device) bool { return !d.Direct })
	for c := range rm.publicPages {
		active = append(active, c)
	}
	rm.publicPages = nil
	rm.mu.Unlock()
	closeDeviceConns(active)
}

// connQueue is a listener of the connections put on it.
type connQueue struct {
	addr  net.Addr
	conns chan net.Conn
	done  chan struct{}
	once  sync.Once
}

func newConnQueue(a net.Addr) *connQueue {
	return &connQueue{addr: a, conns: make(chan net.Conn), done: make(chan struct{})}
}

func (q *connQueue) put(c net.Conn) bool {
	select {
	case q.conns <- c:
		return true
	case <-q.done:
		return false
	}
}

func (q *connQueue) Accept() (net.Conn, error) {
	select {
	case c := <-q.conns:
		return c, nil
	case <-q.done:
		return nil, net.ErrClosed
	}
}

func (q *connQueue) Close() error {
	q.once.Do(func() { close(q.done) })
	return nil
}

func (q *connQueue) Addr() net.Addr { return q.addr }

// disconnect leaves the hub, and returns once it has: no device's connection
// stays, and nothing listens. switching is held.
func (rm *remote) disconnect() {
	rm.mu.Lock()
	stop, stopped := rm.stop, rm.stopped
	rm.hub, rm.stop, rm.stopped = nil, nil, nil
	rm.changedLocked()
	rm.mu.Unlock()
	if stop != nil {
		stop()
		<-stopped
		slog.Info("relay: off, not at the hub")
	}
}

// relayHandler serves what comes through the relay: the public names, the AI
// chats' connector, and the devices' home and apps by their random names.
func (rm *remote) relayHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conf, _ := rm.confNow()
		if conf.Wrap != "" {
			http.NotFound(w, r)
			return
		}
		// The name the device asked for: in its TLS here, for a public name; as
		// the gateway passed it on, for a random one, whose TLS it ended.
		name, sealed := "", r.TLS != nil
		if sealed {
			name = strings.ToLower(r.TLS.ServerName)
		} else if c, _ := r.Context().Value(connKey{}).(net.Conn); c != nil {
			name = transport.NameOf(c)
		}
		if name == "" {
			http.NotFound(w, r)
			return
		}
		if app, home, ok := rm.publicFor(name); ok {
			if host, _, _ := strings.Cut(r.Host, ":"); !strings.EqualFold(host, name) {
				http.Error(w, "misdirected", http.StatusMisdirectedRequest)
				return
			}
			rm.public(w, r, next, name, app, home)
			return
		}
		if rm.isConnector(name) {
			if sealed || conf.Control {
				http.NotFound(w, r) // on the control channel alone
				return
			}
			rm.serveAssistant(w, r, name)
			return
		}
		// A stream name supplied by the gateway is not proof of device TLS.
		// The shell must terminate TLS itself for every sealed device name.
		if sealed != conf.Own {
			http.NotFound(w, r)
			return
		}
		key := rm.keyFor(name)
		if key == "" {
			http.NotFound(w, r)
			return
		}
		// The name it asked TLS for is the one it asks HTTP for: one app's
		// connection never reaches another's (421: a browser asks again on a
		// connection of the name's own, as after HTTP/2 used one connection to
		// the gateway for two names of its certificate).
		if host, _, _ := strings.Cut(r.Host, ":"); !strings.EqualFold(host, name) {
			http.Error(w, "misdirected", http.StatusMisdirectedRequest)
			return
		}
		web.HTTPSOnly(w.Header())
		if key == deviceHome {
			rm.serveHome(w, r, deviceRoute{origin: "https://" + name})
			return
		}
		app, ok := rm.s.verifiedApp(key)
		if !ok {
			http.NotFound(w, r)
			return
		}
		rm.serveApp(w, r, next, app.ID, deviceRoute{origin: "https://" + name})
	})
}
