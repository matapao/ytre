package shell

// Direct access needs no hub. The devices' home and each app use separate
// ports, so each has its own origin. Network addresses limit reachability.
// A device still pairs, is approved and can use only its approved apps.
// Existing HTTP listeners stay on until switched off. Enabling direct
// access always uses the profile's dedicated Wi-Fi root. A device that scanned
// an app's own code has a way of its own, apart from all of it (scan.go).

import (
	"crypto/tls"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/matapao/indre/x/reach"
	"github.com/matapao/ytre/internal/identity"
	"github.com/matapao/ytre/internal/web"
)

// directFirstPort is where the home's and apps' ports start, each kept once given. An identity's is always a number.
var directFirstPort, _ = strconv.Atoi(identity.This.Direct)

// sharedSpace is 100.64.0.0/10: a VPN's own addresses (Tailscale's, for one),
// or a carrier's network.
var sharedSpace = netip.MustParsePrefix("100.64.0.0/10")

// directPeer says whether a connection's remote address is on one of this
// computer's own networks: loopback, private, link-local or shared, or one its
// own address is in, as a home's public IPv6 addresses are. Any other is
// closed as it comes, and is answered nothing.
func directPeer(ip netip.Addr) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || sharedSpace.Contains(ip) || onNetwork(ownNetworks(), ip)
}

// onNetwork says whether ip is in one of networks. One of every address, as
// some tunnels have, says nothing.
func onNetwork(networks []netip.Prefix, ip netip.Addr) bool {
	return slices.ContainsFunc(networks, func(n netip.Prefix) bool { return n.Bits() > 0 && n.Contains(ip) })
}

// ownNetworks are the networks this computer's interfaces that are up are in,
// each with this computer's address there.
func ownNetworks() []netip.Prefix {
	ifs, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []netip.Prefix
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, err := i.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			n, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			if ip, ok := netip.AddrFromSlice(n.IP); ok {
				ones, _ := n.Mask.Size()
				out = append(out, netip.PrefixFrom(ip.Unmap(), ones))
			}
		}
	}
	return out
}

// ownAddresses are this computer's addresses that aren't link-local.
func ownAddresses() []netip.Addr {
	var out []netip.Addr
	for _, n := range ownNetworks() {
		if !n.Addr().IsLinkLocalUnicast() {
			out = append(out, n.Addr())
		}
	}
	return out
}

// Legacy HTTP accepts this computer's addresses or a single .local label.
func directHost(host string, port int) bool {
	h, p, err := net.SplitHostPort(host)
	if err != nil || p != strconv.Itoa(port) {
		return false
	}
	h = strings.ToLower(h)
	if h == "localhost" || localName(h) {
		return true
	}
	ip, err := netip.ParseAddr(h)
	return err == nil && slices.Contains(ownAddresses(), ip.Unmap())
}

// Only show current addresses. A new address needs a new certificate before
// advertising it. Put local links ahead of shared VPN and carrier addresses.
func (rm *remote) directLinks(port int, wifi *ownRoot) []string {
	var private, shared []string
	if wifi != nil && wifi.anywhere {
		private = append(private, "https://"+net.JoinHostPort(wifi.scope, strconv.Itoa(port)))
	}
	for _, ip := range rm.directAddresses() {
		if rm.steady && !slices.Contains(ownAddresses(), ip) {
			continue // its own hotspot is off
		}
		scheme := "http://"
		if wifi != nil {
			if !slices.Contains(wifi.addresses, ip) {
				continue
			}
			scheme = "https://"
		} else if !ip.Is4() {
			continue // legacy links were IPv4 only
		}
		link := scheme + net.JoinHostPort(ip.String(), strconv.Itoa(port))
		if sharedSpace.Contains(ip) {
			shared = append(shared, link)
		} else {
			private = append(private, link)
		}
	}
	return append(private, shared...)
}

// directListener is the listener of the devices' home, or of one app.
type directListener struct {
	port int
	hs   *http.Server
}

// Bind the home before announcing access or changing any device grants.
// The caller holds switching throughout startup.
func (rm *remote) openDirect() (*ownRoot, error) {
	if rm.next == nil || rm.ctx.Err() != nil {
		return nil, errors.New("direct access unavailable")
	}
	var wifi *ownRoot
	if !rm.direct || rm.directTLS {
		var err error
		wifi, err = rm.loadDirectRoot()
		if err != nil {
			return nil, err
		}
	}
	f, err := rm.listenDirect(deviceHome, wifi)
	if err != nil {
		return nil, err
	}
	rm.listeners[deviceHome] = f
	return wifi, nil
}

// setDirect runs under switching. Only an already active HTTP listener
// can stay on HTTP. Re-enabling never reuses a plaintext pairing.
func (rm *remote) setDirect(on bool) error {
	wifi := rm.wifi
	if !on {
		wifi = nil
	} else if rm.listeners[deviceHome] == nil {
		var err error
		wifi, err = rm.openDirect()
		if err != nil {
			rm.mu.Lock()
			rm.direct = false
			rm.mu.Unlock()
			return err
		}
	}
	rm.mu.Lock()
	if rm.direct != on {
		rm.code = pairCode{} // one-time codes belong to the routes shown
	}
	if wifi != nil && !rm.directTLS {
		rm.directTLS = true
		for id, d := range rm.devices {
			if d.Direct && !d.scanned() {
				delete(rm.devices, id)
				rm.cleanup = append(rm.cleanup, id)
			}
		}
	}
	rm.direct, rm.wifi = on, wifi
	err := rm.saveLocked()
	if err != nil {
		rm.direct, rm.wifi = false, nil
		rm.code = pairCode{}
		rm.revokedLocked()
	}
	if !rm.direct {
		rm.closeLocked(func(d *Device) bool { return d.Direct && !d.scanned() })
	}
	rm.mu.Unlock()
	rm.syncDirect()
	return err
}

// syncDirect listens, while direct is on, for the devices' home and each
// installed app a device opened before (on the ports they had, so their links
// still work), and, whether it is on or not, for those that devices scan their
// way in to (scan.go). For nothing else. switching is held.
func (rm *remote) syncDirect() {
	if rm.next == nil || rm.ctx.Err() != nil {
		return
	}
	want := map[string]bool{}
	rm.mu.Lock()
	if rm.direct {
		want[deviceHome] = true
	}
	for key := range rm.ports {
		if app, scan := strings.CutPrefix(key, scanPrefix); scan && rm.scansLocked(app) || !scan && rm.direct {
			want[key] = true
		}
	}
	rm.mu.Unlock()
	for key := range want {
		if _, ok := rm.s.verifiedApp(strings.TrimPrefix(key, scanPrefix)); key != deviceHome && !ok {
			delete(want, key)
		}
	}
	for key, f := range rm.listeners {
		if !want[key] {
			_ = f.hs.Close()
			delete(rm.listeners, key)
		}
	}
	for key := range want {
		if rm.listeners[key] != nil {
			continue
		}
		f, err := rm.listenDirect(key, rm.wifi)
		if err != nil {
			slog.Warn("direct", "err", err)
			continue
		}
		rm.listeners[key] = f
	}
	rm.mu.Lock()
	if err := rm.saveLocked(); err != nil { // the ports given, and the person's view
		slog.Warn("direct", "err", err)
	}
	rm.mu.Unlock()
}

// listenerFor is the port key (an app, or deviceHome) listens on, listening now
// if it doesn't yet: 0 while direct is off, or if it can't.
func (rm *remote) listenerFor(key string) int {
	rm.switching.Lock()
	defer rm.switching.Unlock()
	if rm.next == nil || rm.ctx.Err() != nil {
		return 0
	}
	if f := rm.listeners[key]; f != nil {
		return f.port
	}
	rm.mu.Lock()
	on := rm.direct
	rm.mu.Unlock()
	if !on {
		return 0
	}
	f, err := rm.listenDirect(key, rm.wifi)
	if err != nil {
		slog.Warn("direct", "err", err)
		return 0
	}
	rm.listeners[key] = f
	rm.mu.Lock()
	if err := rm.saveLocked(); err != nil { // the port given
		slog.Warn("direct", "err", err)
	}
	rm.mu.Unlock()
	return f.port
}

// stopDirect closes every listener. switching is held.
func (rm *remote) stopDirect() {
	for key, f := range rm.listeners {
		_ = f.hs.Close()
		delete(rm.listeners, key)
	}
}

// listenDirect listens for key (an app, or deviceHome): on the port it had,
// so its links still work, else on the first free one from directFirstPort
// up, which it keeps.
func (rm *remote) listenDirect(key string, wifi *ownRoot) (*directListener, error) {
	rm.mu.Lock()
	port, taken := rm.ports[key], map[int]bool{}
	for _, p := range rm.retired {
		taken[p] = true
	}
	for k, p := range rm.ports {
		if k != key {
			taken[p] = true
		}
	}
	rm.mu.Unlock()
	listen := func(p int) (net.Listener, error) {
		return reach.Listen(rm.ctx, net.JoinHostPort(rm.directIP, strconv.Itoa(p)), directConnections, directPeer)
	}
	var ln net.Listener
	err := errors.New("no free port")
	if port != 0 && rm.ctx.Err() == nil {
		ln, err = listen(port)
	}
	first := directFirstPort
	if rm.directFirst != 0 {
		first = rm.directFirst
	}
	for p := first; ln == nil && p <= 65535 && rm.ctx.Err() == nil; p++ {
		if taken[p] {
			continue
		}
		if ln, err = listen(p); err == nil {
			port = p
		}
	}
	if err := rm.ctx.Err(); err != nil {
		if ln != nil {
			_ = ln.Close()
		}
		return nil, err
	}
	if ln == nil {
		return nil, err
	}
	rm.mu.Lock()
	if previous := rm.ports[key]; previous != 0 && previous != port {
		rm.retired = append(rm.retired, previous)
	}
	rm.ports[key] = port
	rm.mu.Unlock()
	handler := rm.directHandler(key, port, wifi)
	if app, scan := strings.CutPrefix(key, scanPrefix); scan {
		handler = rm.scanHandler(app, port)
	}
	hs := rm.deviceServer(rm.ctx, handler)
	if wifi != nil {
		ln = tls.NewListener(ln, &tls.Config{MinVersion: tls.VersionTLS13, GetCertificate: wifi.directCertificate})
	}
	rm.work.Go(func() {
		if err := hs.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Warn("direct", "err", err)
		}
	})
	return &directListener{port: port, hs: hs}, nil
}

// directHandler serves key (an app, or the devices' home) at port, to a
// device on this computer's network.
func (rm *remote) directHandler(key string, port int, wifi *ownRoot) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scheme, valid := "http://", false
		if wifi == nil {
			valid = directHost(r.Host, port)
		} else if r.TLS != nil {
			local, _ := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
			name := wifi.directName(local, r.TLS.ServerName)
			valid = name != "" && web.SameOrigin(r.Host, net.JoinHostPort(name, strconv.Itoa(port)))
			scheme = "https://"
		}
		if !valid || !strings.HasPrefix(r.RequestURI, "/") || strings.HasPrefix(r.RequestURI, "//") {
			http.Error(w, "not this computer's name", http.StatusForbidden)
			return
		}
		rm.mu.Lock()
		on := rm.direct && rm.wifi == wifi && rm.ports[key] == port
		rm.mu.Unlock()
		via := deviceRoute{origin: scheme + strings.ToLower(r.Host), direct: true}
		switch _, installed := rm.s.verifiedApp(key); {
		case !on:
			http.NotFound(w, r)
		case key == deviceHome:
			rm.serveHome(w, r, via)
		case !installed:
			http.NotFound(w, r)
		default:
			rm.serveApp(w, r, rm.next, key, via)
		}
	})
}
