package shell

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/matapao/indre/transport"
	"github.com/matapao/ytre/internal/pairpage"
	"github.com/matapao/ytre/internal/web"
)

// Every request here goes to the same listener. Devices' names pass through,
// one host's public name passes and the other's ends at the edge. Both hosts
// deliberately have the same app IDs.
func TestTwoHostsAtOneGateway(t *testing.T) {
	const firstHost, secondHost = "h1testhost", "h2testhost"
	const otherPublic = "second." + zone
	h := newOperatorHub(t)
	first := newRemoteOn(t, h, firstHost, RemoteConf{Pair: pairName})
	second := newRemoteOn(t, h, secondHost, RemoteConf{Pair: pairName, Control: true, Public: map[string]string{otherPublic: "other"}})
	common := first.dataEdge(transport.GatewayConf{
		Zone: deviceZone, ConnZone: zone, Local: map[string]http.Handler{pairName: pairpage.Handler(deviceZone)},
		Routes: map[string]string{pubName: firstHost},
		Edge:   map[string]string{otherPublic: secondHost},
	})
	tr, ok := common.Transport.(*http.Transport)
	if !ok {
		t.Fatal("no gateway transport")
	}
	for _, r := range []*remoteEnv{first, second} {
		r.device.Transport = tr.Clone()
		t.Cleanup(r.device.CloseIdleConnections)
		r.pairSealed(t, map[string]string{})
	}
	for _, r := range []*remoteEnv{first, second} {
		if apps := r.seatApps(); len(apps) != 1 || apps[0] != "demo" {
			t.Fatal("unexpected device scope")
		}
	}
	// A public app for each host, whose page invites others. An invitation on
	// one host is none on the other, even when the app and path are identical.
	open := func(r *remoteEnv, name, key string) *namesPage {
		if st, _, _ := r.at(name, "GET", "/apps/other/", "", nil); st != 200 {
			t.Fatalf("public page: %d", st)
		}
		c := *r.device
		c.Timeout = 0
		return pageAt(t, &c, "wss://"+name+web.Names, "https://"+name, key, "")
	}
	left, right := open(first, pubName, "host"), open(second, otherPublic, "host")
	if left.id != right.id {
		t.Fatal("one key makes two pages")
	}
	invitation := fields{"at": "~" + left.id + ".wall", "invite": pageKey("ticket")}
	left.ask("invite", invitation)
	open(first, pubName, "guest").ask("enter", invitation)
	open(second, otherPublic, "guest").refused("gone", "enter", invitation)
	_, address := first.addAssistant("Chat")
	cs := first.chat(address)
	if _, bad := call(t, cs, "app_api", nil); bad {
		t.Fatal("no connector on the data channel")
	}
	second.privateChat(t, h, map[string]string{})
	if _, bad := call(t, cs, "app_api", nil); bad {
		t.Fatal("the first connector was lost after the other's sign-in")
	}
	_ = cs.Close()
}

// An older profile, whose gateway ended the TLS of its devices' names, has no
// such name any more, nor the devices that had one. What was paired directly
// and the public names stay, and joining again gives names whose TLS ends here.
func TestZoneWithoutOwnRoot(t *testing.T) {
	const old = "ccccccccccccccccccccccccch1testhost." + zone
	h := newOperatorHub(t)
	r := newRemoteOn(t, h, "h1testhost", RemoteConf{})
	rm := r.s.remote
	rm.switching.Lock()
	rm.disconnect()
	rm.switching.Unlock()
	rm.mu.Lock()
	rm.names = map[string]string{deviceHome: old}
	for _, id := range []string{"direct", "phone"} {
		rm.devices[id] = &Device{ID: id, Revision: 1, Label: id, Direct: id == "direct", Added: time.Now(), Approved: true, All: true}
	}
	err := rm.saveLocked()
	conf := rm.conf
	rm.mu.Unlock()
	checkHubOperation(t, err)
	conf.Zone, conf.Own = zone, false
	b, err := json.Marshal(conf)
	checkHubOperation(t, err)
	checkHubOperation(t, writeAtomic(filepath.Join(rm.dir, "remote.json"), b))

	after, err := openRemote(r.s)
	checkHubOperation(t, err)
	if !after.joined || len(after.names) != 0 || after.devices["phone"] != nil {
		t.Fatal("kept a name the gateway could read, or a device that had it")
	}
	if d := after.devices["direct"]; d == nil || !d.Direct || !d.Approved {
		t.Fatal("a direct pairing was lost")
	}
	after.tls = rm.tls
	r.s.remote = after
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(func() { cancel(); <-after.done })
	checkHubOperation(t, after.start(ctx, r.h))
	if _, code, err := after.pairing(scope{All: true}); err == nil || code != 409 {
		t.Fatalf("a code for a device with no way here: %d %v", code, err)
	}
	if st, _, _ := r.at(pubName, "GET", "/apps/other/", "", nil); st != 200 {
		t.Fatalf("the public app: %d", st)
	}
	if _, err := RemoteJoin(t.TempDir(), RemoteConf{Hub: h.url, Zone: zone}, h.hostCreds(t, "h1testhost"), h.caFile, ""); err == nil {
		t.Fatal("joined with names the gateway could read")
	}
}

// The relay must check its own transport policy. A data edge that wrongly
// ends a sealed name's TLS cannot vouch for the connection to that name.
func TestSealedDeviceRequiresTLS(t *testing.T) {
	h := newOperatorHub(t)
	const host = "h1testhost"
	r := newRemoteOn(t, h, host, RemoteConf{Pair: pairName, Control: true})
	gw := h.connect(t, "gateway")
	c := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return transport.DialName(ctx, gw, host, r.homeHost)
	}}}
	defer c.CloseIdleConnections()
	req, _ := http.NewRequestWithContext(t.Context(), "GET", "http://"+r.homeHost+"/", nil)
	res, err := c.Do(req)
	checkHubOperation(t, err)
	_ = res.Body.Close()
	if res.StatusCode != 404 {
		t.Fatalf("gateway-ended connection reached a sealed device name: %d", res.StatusCode)
	}
}

// Only assigned names may add a leaf to the shell's certificate cache.
func TestSealedDeviceRequiresAssignedName(t *testing.T) {
	r := newRemoteOn(t, newOperatorHub(t), "h1testhost", RemoteConf{Pair: pairName})
	r.pairSealed(t, map[string]string{})
	rm := r.s.remote
	conf, _ := rm.confNow()
	unknown := transport.NewSealedName(conf.Host, conf.Zone)
	req, err := http.NewRequestWithContext(t.Context(), "GET", "https://"+unknown+"/", nil)
	checkHubOperation(t, err)
	if res, err := r.device.Do(req); err == nil {
		_ = res.Body.Close()
		t.Error("the handshake accepted an unassigned device name")
	}
	rm.own.mu.Lock()
	defer rm.own.mu.Unlock()
	if rm.own.leaves[unknown] != nil {
		t.Error("cached a certificate for an unassigned device name")
	}
}
