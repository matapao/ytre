package shell

// The plain way in to one app, for a device on this computer's network that
// scanned the app's own code (welcome.go): no certificate to trust first, and
// so nothing of the browser's that takes HTTPS. Whoever is on the network can
// see what goes here, and one who can change it can change the page as it
// loads. So it has the app's files and its pages' names alone, never the
// saved data, the tools or any token. The pages' names, and all that is sent on
// them, are sealed between the device and this computer with a key that is in
// the code and in no request (internal/names/seal.go).

import (
	"cmp"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/matapao/ytre/internal/web"
)

// scanPrefix is before an app's id in what this way has for it: its port, its
// listener, a device's key and the cookie. No id has a dot, so none of them is
// ever taken for one of HTTPS's.
const scanPrefix = "scan."

func scanKey(app string) string { return scanPrefix + app }

// scanned says whether d came this way.
func (d *Device) scanned() bool {
	for key := range d.Keys {
		if strings.HasPrefix(key, scanPrefix) {
			return true
		}
	}
	return false
}

// scansLocked says whether app has this way in: the person let devices in to
// it as they scan, and its code was shown.
func (rm *remote) scansLocked(app string) bool {
	return rm.welcome[app] != "" && rm.ports[scanKey(app)] != 0
}

// scannedPath is what a device gets here: the app's files, the modules they
// import and the pages' names.
func scannedPath(app, p string) bool {
	return p == "/" || p == web.Launch || p == web.Names || p == web.AESModule || appPageFile(app, p)
}

// pageSealKey is the key that seals a page's names, which serveApp found for
// one that came this way: there always, and no key where the device has none.
type pageSealKey struct{}

// scanSeal is what seals the names of the devices that one invitation let in:
// in the code beside it, where no request has it.
func scanSeal(key, invitation string) string {
	m := hmac.New(sha256.New, []byte(key))
	m.Write([]byte("seal:" + invitation))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (rm *remote) sealOf(id string) []byte {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	if d := rm.devices[id]; d != nil {
		if key, err := base64.RawURLEncoding.DecodeString(d.Seal); err == nil {
			return key
		}
	}
	return []byte{}
}

// scanHandler serves app at port, over HTTP.
func (rm *remote) scanHandler(app string, port int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !directHost(r.Host, port) || !strings.HasPrefix(r.RequestURI, "/") || strings.HasPrefix(r.RequestURI, "//") {
			http.Error(w, "not this computer's name", http.StatusForbidden)
			return
		}
		rm.mu.Lock()
		on := rm.scansLocked(app) && rm.ports[scanKey(app)] == port
		rm.mu.Unlock()
		if _, installed := rm.s.verifiedApp(app); !on || !installed {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead || !scannedPath(app, pagePath(r)) {
			w.Header().Set("X-Webapps-Shell", "refused") // and not by an outside address
			http.Error(w, "a device that scanned a code has the app's files and names alone", http.StatusForbidden)
			return
		}
		rm.serveApp(w, r, rm.next, app, deviceRoute{origin: "http://" + strings.ToLower(r.Host), direct: true, scanned: true})
	})
}

// scanLinks is where a device on the same network finds app, listening now if
// it doesn't yet: on each network this computer is on, the likeliest first.
func (rm *remote) scanLinks(app string) []string {
	rm.switching.Lock()
	defer rm.switching.Unlock()
	if rm.next == nil || rm.ctx.Err() != nil {
		return nil
	}
	at := rm.scanAddresses()
	rm.mu.Lock()
	on := rm.welcome[app] != "" && !rm.persistFailed
	rm.mu.Unlock()
	if !on || len(at) == 0 {
		return nil
	}
	f := rm.listeners[scanKey(app)]
	if f == nil {
		var err error
		if f, err = rm.listenDirect(scanKey(app), nil); err != nil {
			slog.Warn("direct", "err", err)
			return nil
		}
		rm.listeners[scanKey(app)] = f
		rm.mu.Lock()
		if err := rm.saveLocked(); err != nil { // the port given
			slog.Warn("direct", "err", err)
		}
		rm.mu.Unlock()
	}
	links := make([]string, len(at))
	for i, ip := range at {
		links[i] = "http://" + net.JoinHostPort(ip.String(), strconv.Itoa(f.port))
	}
	return links
}

// scanAddresses are this computer's own on the networks it is on now, as IPv4:
// those of its Wi-Fi and cable before a VPN's, and a home's usual network
// before those that virtual machines and containers also make.
func (rm *remote) scanAddresses() []netip.Addr {
	tunnels := tunnelled()
	usual := netip.MustParsePrefix("192.168.0.0/16")
	least := netip.MustParsePrefix("172.16.0.0/12")
	rank := func(ip netip.Addr) int {
		switch {
		case sharedSpace.Contains(ip) || slices.Contains(tunnels, ip):
			return 3
		case usual.Contains(ip):
			return 0
		case least.Contains(ip):
			return 2
		}
		return 1
	}
	at := slices.DeleteFunc(rm.directAddresses(), func(ip netip.Addr) bool {
		return !ip.Is4() || rm.steady && !slices.Contains(ownAddresses(), ip) // its own hotspot is off
	})
	slices.SortStableFunc(at, func(a, b netip.Addr) int { return cmp.Compare(rank(a), rank(b)) })
	return at
}

// tunnelled are this computer's addresses that lead to one other end, as a
// VPN's do.
func tunnelled() []netip.Addr {
	ifs, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []netip.Addr
	for _, i := range ifs {
		if i.Flags&net.FlagPointToPoint == 0 {
			continue
		}
		addrs, err := i.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok {
				if ip, ok := netip.AddrFromSlice(n.IP); ok {
					out = append(out, ip.Unmap())
				}
			}
		}
	}
	return out
}
