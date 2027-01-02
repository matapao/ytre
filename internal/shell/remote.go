package shell

// Devices: another device's browser reaches the apps of this shell, one of two
// ways: directly, on this computer's own network or a VPN's (direct.go), or
// from anywhere through the relay (relay.go). The person shows a one-time code
// (a QR) for every app or the ones they choose, and approves each device that
// used one. A device pairs at its home here, an address of its own, which is
// the shell's own page with the apps it reaches (seat.go); it opens one with a
// one-time pass, which gives it the app's own address as the app's own page
// has it, and nothing else. A
// device is a device the way it paired alone. Nothing is kept anywhere but
// here and on the device.

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/matapao/indre/x/reach"
	"github.com/matapao/ytre/internal/gates"
	"github.com/matapao/ytre/internal/identity"
	"github.com/matapao/ytre/internal/jsonutil"
	"github.com/matapao/ytre/internal/web"
)

const (
	codeLife       = 5 * time.Minute
	codeLetters    = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // none that read as another; 32, so a byte picks one evenly
	codeLen        = 8                                  // 40 bits, for 5 minutes, once: no guessing reaches one
	deviceLife     = 30 * 24 * time.Hour
	pendingLife    = 10 * time.Minute // a device not approved by then goes, and pairs again
	hubCA          = "hub-ca.pem"     // the hub's own CA, when join was given one
	entryTokenLife = time.Minute
	deviceHome     = ":home"          // a device's home, where apps are: no app is named so
	keepAlive      = 25 * time.Second // a stream's comment, so no proxy on the way takes it for idle
)

// RemoteConf is how this shell is reached remotely, as `remote join` wrote it.
type RemoteConf struct {
	// Wrap is the page zone for a single pinned browser and MCP listener.
	Wrap       string `json:"wrap,omitempty"`
	GatewayPin string `json:"gatewayPin,omitempty"`
	// HostSigner pins the allowed issuer of scoped host credentials at enrollment.
	HostSigner string `json:"hostSigner,omitempty"`
	Hub        string `json:"hub"`  // the NATS hub's URL
	Host       string `json:"host"` // this shell's name at the hub (its credentials'), random
	// Zone: the domain the devices' random names are made under, ""
	// for none: <random>.<host>.<zone>. The gateway passes their TLS unread,
	// and it ends here, with a certificate of a root of this shell's own,
	// limited to <host>.<zone>, which each device installs once as it pairs.
	Zone   string `json:"zone,omitempty"`
	Pinned bool   `json:"pinned,omitempty"` // a saved hub CA is required
	// Public: served to anyone, with no device and no approval: the home (its
	// apps' icons, nothing of the person's) by its name, and each public app
	// by its own, as its files alone.
	Home   string            `json:"home,omitempty"`
	Public map[string]string `json:"public,omitempty"` // name -> app
	// Public names are granted to the installations selected at join.
	Installations map[string]string `json:"installations,omitempty"`
	// Alternate selects the second pair of credential and CA files.
	Alternate bool `json:"alternate,omitempty"`
	// GrantID changes when a join replaces a wrapped identity. Preserve
	// the boundary even if another join restores the old settings offline.
	GrantID string `json:"grantID,omitempty"`
	// Own goes with Zone. Without it, a zone is from an older version, whose
	// gateway ended the TLS, and isn't used.
	Own bool `json:"own,omitempty"`
	// Pair is the gateway's page a pairing code opens first.
	Pair string `json:"pair,omitempty"`
	// ConnZone: the domain the AI chats' connector is named under, when not
	// the one connectorZone gives.
	ConnZone string `json:"connZone,omitempty"`
	// Control: the connector is served on the hub's control channel alone, in
	// TLS from the control edge pinned to its name (control.go); ConnZone is
	// then the control edge's zone.
	Control bool `json:"control,omitempty"`
	// Door is where this computer goes in to the hub, when that isn't Hub
	// (hubdoor.go).
	Door string `json:"door,omitempty"`
}

// connectorZone is the domain the AI chats' connector is named under, one
// label below it. A chat in a browser, such as Claude's or ChatGPT's, reaches
// the connector from its provider's servers, which trust public roots alone,
// so its TLS ends at the gateway, with the gateway's public wildcard, under
// the zone's parent. The zone is one no public CA may issue for (CAA),
// wildcards included, so that no one but this shell's own root holds a certificate for its names.
func (c RemoteConf) connectorZone() string {
	if c.ConnZone != "" {
		return strings.ToLower(c.ConnZone)
	}
	if _, parent, ok := strings.Cut(c.Zone, "."); ok && strings.Contains(parent, ".") {
		return parent
	}
	return c.Zone
}

// Device is a device that used a one-time code.
type Device struct {
	ID       string `json:"id"`
	Revision uint64 `json:"revision"` // changes with what the person lets it do, and ends what it had open
	Label    string `json:"label"`    // what the person called it as it paired: how both ends know it
	// All: it reaches every app, those added later too; else Apps alone.
	All  bool     `json:"all,omitempty"`
	Apps []string `json:"apps,omitempty"`
	// Edit: it may manage versions, copies and locks, but never start a turn.
	Edit bool `json:"edit,omitempty"`
	// Serve: the apps whose operations its pages may serve, each one it
	// reaches. Its home keeps each one's page open (seat.go).
	Serve []string `json:"serve,omitempty"`
	// Keep: the apps whose files it keeps, to open while this computer is
	// away (keep.go), each one it reaches.
	Keep []string `json:"keep,omitempty"`
	// Manage: it stands in for this computer's own screen (managing.go), and
	// reaches every app. Only a computer set up from its card gives it.
	Manage bool `json:"manage,omitempty"`
	// A guest sees only one immutable View. Its title is filled in for
	// the owner's page only, never copied to the device state.
	GuestView  string `json:"guestView,omitempty"`
	GuestTitle string `json:"guestTitle,omitempty"`
	// Keys: the hash of its secret at each address it has (its home's,
	// deviceHome, and each app's it opened), and those of its home on its home
	// screen (homescreen.go); the secrets are the device's alone.
	Keys      map[string]string    `json:"keys,omitempty"`
	Added     time.Time            `json:"added"`
	Seen      time.Time            `json:"seen,omitzero"`
	savedSeen time.Time            // last value successfully written to state.json
	from      string               // on a snapshot: where the key it was read by is from (homescreen.go)
	renewed   map[string]time.Time // when a managing device was last given its cookie again, by where its key is from
	Approved  bool                 `json:"approved"`
	Direct    bool                 `json:"direct,omitempty"`     // paired directly, not through the relay, and reaches it that way alone
	Welcomed  bool                 `json:"welcomed,omitempty"`   // let in by an app's own code (welcome.go), to that app, for a day
	Live      bool                 `json:"connected,omitempty"`  // connected now: the person's view only, never kept
	OnScreen  bool                 `json:"homeScreen,omitempty"` // its home is on its home screen too: the person's view only
	Scanned   bool                 `json:"scanned,omitempty"`    // let in over HTTP on the same network (scan.go): the person's view only
	Seal      string               `json:"seal,omitempty"`       // what seals its pages' names there, as the code it scanned has it
	// App and Hash: a device of one app, as one was before devices reached
	// the computer: read as one that reaches that app, never written.
	App  string `json:"app,omitempty"`
	Hash string `json:"hash,omitempty"`
}

// reaches says whether the device may open app.
func (d *Device) reaches(app string) bool {
	return d.GuestView == "" && (d.All || slices.Contains(d.Apps, app))
}

// serves says whether the device's pages may serve app's operations.
func (d *Device) serves(app string) bool { return d.reaches(app) && slices.Contains(d.Serve, app) }

// snapshot is the device as it is now, to read once remote.mu is let go:
// without its secrets, and with lists of its own, which are changed in place.
func (d *Device) snapshot() *Device {
	cp := *d
	cp.Seal = ""
	cp.Keys, cp.Apps, cp.Serve, cp.Keep = nil, slices.Clone(d.Apps), slices.Clone(d.Serve), slices.Clone(d.Keep)
	return &cp
}

// remoteState is what the person and the devices change: state.json.
type remoteState struct {
	Channel string `json:"channel,omitempty"`
	PagePin string `json:"pagePin,omitempty"` // signing key pinned by browsers at these page origins
	Off     bool   `json:"off,omitempty"`     // the relay off: the shell isn't at the hub at all
	// Direct: devices reach this computer directly: their home and each app
	// on a port of its own, given as it is first opened and kept.
	Direct    bool           `json:"direct,omitempty"`    // legacy HTTP, only if previously on
	DirectTLS *bool          `json:"directTLS,omitempty"` // separate field so old versions cannot serve HTTPS pairings over HTTP
	Ports     map[string]int `json:"ports,omitempty"`
	// Welcome: the apps that let a device in as it scans their code, each
	// with the key of its invitations (welcome.go).
	Welcome map[string]string `json:"welcome,omitempty"`
	Retired []int             `json:"retired,omitempty"` // old browser origins cannot go to a different installation
	// Names: the devices' home's and each app's random name, made as it is
	// first needed and kept, so devices find it again; Salts: at the page host,
	// what an app's name is made with instead (channel.go), without which its
	// links open nothing; Connector: the AI chats' (assistants.go).
	Names     map[string]string `json:"names,omitempty"`
	Salts     map[string]string `json:"salts,omitempty"`
	Connector string            `json:"connector,omitempty"`
	Devices   []*Device         `json:"devices"`
	Cleanup   []string          `json:"cleanup,omitempty"`
	// Assistants: the AI chats the person added (assistants.go); Clients:
	// those chats' OAuth clients, registered (authserver.go).
	Assistants []*Assistant   `json:"assistants,omitempty"`
	Clients    []*oauthClient `json:"clients,omitempty"`
}

// pairCode is the one live one-time code, and what a device that uses it
// reaches and may do.
type pairCode struct {
	wrapped string // separate from any local network code
	code    string
	until   time.Time
	scope
}

// entryToken is what a device's home gives it to open an app: good once, for
// entryTokenLife, at the app's own address, as the URL parameter pass.
type entryToken struct {
	device, app string
	from        string // where the key it was asked with is from (homescreen.go)
	keep        bool   // to the page that keeps the app's files, not to the app
	until       time.Time
}

// use is what a connection carries: a device's requests to an app, or to its
// home (key).
type use struct{ device, key string }

type remote struct {
	wrapped     wrappedRelay
	s           *shell
	dir         string
	confMu      sync.RWMutex  // conf and joined: written under it and mu, read under either
	conf        RemoteConf    // as joined; changed only as the hub switch enrolls
	joined      bool          // `remote join` ran: the relay may be on
	reconnect   string        // binds confirmation to this startup's pending hub replacement
	tls         *tls.Config   // nil: certificates from Let's Encrypt
	own         *ownRoot      // the shell's own root, for the devices' names: nil without
	directIP    string        // the address apps' direct listeners listen on: "" for all of this computer's
	directFirst int           // the first port apps' direct listeners are given: 0 for directFirstPort
	steady      bool          // directly it is reached by its name, wherever its address changes to (setup.go)
	hubAgain    time.Duration // between two tries at a hub that refuses the shell

	switching sync.Mutex // one change of the relay or the direct listeners at a time
	ctx       context.Context
	done      chan struct{} // closed after startup, listeners, handlers and timers have ended
	work      sync.WaitGroup
	next      http.Handler
	listeners map[string]*directListener // the direct listeners, the home's and apps'; switching is held

	mu          sync.Mutex
	off         bool
	direct      bool
	directTLS   bool
	wifi        *ownRoot       // only while direct HTTPS is on, changes under switching and mu
	ports       map[string]int // app or deviceHome -> its direct port, kept once given
	retired     []int
	welcome     map[string]string // app -> the key of its invitations, while the person lets devices in as they scan
	names       map[string]string // app or deviceHome -> its random name
	salts       map[string]string // app -> what its name is made with, at the page host
	conn        string            // the connector's random name, "" until the first AI chat
	connPin     *connectorKey     // on the control channel, the key conn is made from
	devices     map[string]*Device
	code        pairCode              // the live one-time code, if any
	entryTokens map[string]entryToken // entry tokens given and not used yet
	relayConn                         // the way to the hub, while the relay is on
	expire      *time.Timer           // at the next device's end: it goes, and the person sees it go
	conns       map[net.Conn][]use    // devices' open connections, and what each carries
	ring        chan struct{}         // closed, and made anew, as anything the person sees changes

	cleanup       []string // saved views left to remove, including those of expired devices
	retry         *time.Timer
	persistFailed bool
	assistants    map[string]*Assistant   // the AI chats the person added, by id
	aiServers     map[string]*mcp.Server  // each one's MCP server, made as it first asks
	clients       map[string]*oauthClient // chats' OAuth clients, registered
	oauth         oauthState              // the connector's authorization server's, in memory alone
}

// gone says whether a device is no longer one: past its life, or not approved
// in time.
func gone(d *Device) bool { return time.Now().After(ends(d)) }

// wallNow is the time by this computer's clock alone. What is let in for a
// time counts it from here: time.Now also reads a clock that stands still
// while the computer sleeps, and an age goes by that one when it can.
func wallNow() time.Time { return time.Now().Round(0) }

// confirmCode is what a device that asks to connect shows, and the person
// enters on this computer to approve it: so the device approved is the one in
// front of them, not whoever else got hold of the one-time code.
func (rm *remote) confirmCode(id string) string { return rm.shownCode("confirm", id) }

// shownCode is the code shown for id, for purpose: six digits from the
// shell's token, the same each time.
func (rm *remote) shownCode(purpose, id string) string {
	m := hmac.New(sha256.New, []byte(rm.s.token))
	m.Write([]byte(purpose + ":" + id))
	return grouped(int64(binary.BigEndian.Uint32(m.Sum(nil)) % 1_000_000))
}

// grouped is n, below a million, as six digits in two groups of three.
func grouped(n int64) string { return fmt.Sprintf("%03d %03d", n/1000, n%1000) }

// sameCode says whether typed, its spaces aside, is the code shown.
func sameCode(typed, shown string) bool {
	digits := strings.Join(strings.Fields(typed), "")
	return subtle.ConstantTimeCompare([]byte(digits), []byte(strings.ReplaceAll(shown, " ", ""))) == 1
}

// changedLocked tells whoever waits on ring (a stream) that something changed,
// which may be what an AI chat is let do.
func (rm *remote) changedLocked() {
	close(rm.ring)
	rm.ring = make(chan struct{})
	rm.withdrawLocked()
}

// Refresh the device and AI chat pickers after a local app change.
// The set of choices changed without any change to the grants.
func (rm *remote) appsChanged() {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	rm.changedLocked()
}

// closeLocked closes the open connections of the devices which says (and of
// any no longer one), after the lock: closing a TLS connection writes to it.
func (rm *remote) closeLocked(which func(*Device) bool) {
	if rm.ctx != nil && rm.ctx.Err() != nil {
		return
	}
	if cs := rm.deviceConnsLocked(which); len(cs) > 0 {
		rm.work.Go(func() { closeDeviceConns(cs) })
	}
}

func closeDeviceConns(cs []net.Conn) {
	for _, c := range cs {
		_ = c.Close()
	}
}

func (rm *remote) deviceConnsLocked(which func(*Device) bool) []net.Conn {
	var cs []net.Conn
	for c, uses := range rm.conns {
		if slices.ContainsFunc(uses, func(u use) bool { d := rm.devices[u.device]; return d == nil || which(d) }) {
			cs = append(cs, c)
		}
	}
	return cs
}

// ends is when d is no longer a device (gone). One that manages this computer
// is one while it is used.
func ends(d *Device) time.Time {
	switch {
	case !d.Approved:
		return d.Added.Add(pendingLife)
	case d.Manage && d.Seen.After(d.Added):
		return d.Seen.Add(deviceLife)
	}
	if d.Welcomed {
		return d.Added.Add(welcomeLife)
	}
	return d.Added.Add(deviceLife)
}

// expireLocked sets the timer for the next device to go: then it goes, its
// connections close, and the person and a waiting device hear it.
func (rm *remote) expireLocked() {
	rm.stopTimerLocked(&rm.expire)
	if rm.ctx == nil || rm.ctx.Err() != nil {
		return
	}
	var next time.Time
	for _, d := range rm.devices {
		if t := ends(d); next.IsZero() || t.Before(next) {
			next = t
		}
	}
	if !next.IsZero() {
		rm.scheduleLocked(&rm.expire, time.Until(next)+time.Second)
	}
}

// Both timers retry a save. A callback already running may be waiting on mu
// when it is replaced or stopped, so check ownership before writing.
func (rm *remote) scheduleLocked(slot **time.Timer, delay time.Duration) {
	rm.work.Add(1)
	var timer *time.Timer
	timer = time.AfterFunc(delay, func() {
		defer rm.work.Done()
		rm.mu.Lock()
		defer rm.mu.Unlock()
		if *slot != timer || rm.ctx.Err() != nil {
			return
		}
		*slot = nil
		if err := rm.saveLocked(); err != nil {
			slog.Warn("remote devices", "err", err)
		}
	})
	*slot = timer
}

func (rm *remote) stopTimerLocked(slot **time.Timer) {
	if *slot != nil {
		if (*slot).Stop() {
			rm.work.Done()
		}
		*slot = nil
	}
}

func remoteDir(data string) string { return filepath.Join(data, "remote") }

// openRemote reads what `remote join` wrote, if it ran, and the state since.
func openRemote(s *shell) (*remote, error) {
	dir := remoteDir(s.data)
	rm := &remote{s: s, dir: dir, hubAgain: 10 * time.Second, done: make(chan struct{}), names: map[string]string{}, salts: map[string]string{}, devices: map[string]*Device{}, entryTokens: map[string]entryToken{},
		ports: map[string]int{}, welcome: map[string]string{}, listeners: map[string]*directListener{}, conns: map[net.Conn][]use{}, ring: make(chan struct{}),
		assistants: map[string]*Assistant{}, aiServers: map[string]*mcp.Server{}}
	rm.clients = map[string]*oauthClient{}
	rm.oauth = oauthState{requests: map[string]*authRequest{}, codes: map[string]*authCode{}, access: map[string]accessToken{},
		documents: map[string]documentEntry{}, fetch: documentFetcher()}
	b, err := readStored(filepath.Join(dir, "remote.json"), -1)
	switch {
	case err == nil:
		if err := json.Unmarshal(b, &rm.conf); err != nil {
			return nil, fmt.Errorf("remote.json: %w", err)
		}
		if err := rm.checkHub(); err != nil {
			return nil, err
		}
		rm.joined = true
	case !errors.Is(err, os.ErrNotExist):
		return nil, err
	}
	var st remoteState
	b, err = readProfileFile(filepath.Join(s.data, "remote-revoked.json"))
	if errors.Is(err, os.ErrNotExist) {
		b, err = readStored(filepath.Join(dir, "state.json"), -1)
	} else if err == nil {
		rm.persistFailed = true
	}
	hadState := err == nil
	switch {
	case err == nil:
		var saved *remoteState
		if err := json.Unmarshal(b, &saved); err != nil || saved == nil {
			return nil, errors.New("invalid remote state")
		}
		st = *saved
	case !errors.Is(err, os.ErrNotExist):
		return nil, fmt.Errorf("state.json: %w", err)
	}
	rm.cleanup, rm.retired = st.Cleanup, st.Retired
	rm.off, rm.direct = st.Off, st.Direct
	if st.DirectTLS != nil {
		if st.Direct {
			return nil, errors.New("conflicting direct access settings")
		}
		rm.direct, rm.directTLS = *st.DirectTLS, true
	} else if !st.Direct {
		rm.directTLS = !slices.ContainsFunc(st.Devices, func(d *Device) bool { return d != nil && d.Direct })
	}
	for app, p := range st.Ports {
		if p > 0 && p <= 65535 {
			rm.ports[app] = p
		}
	}
	for app, key := range st.Welcome {
		if key != "" {
			rm.welcome[app] = key
		}
	}
	if err := rm.loadNames(st.Names); err != nil {
		return nil, err
	}
	if name := strings.ToLower(st.Connector); rm.connectorOurs(name) {
		rm.conn = name
	}
	// Device cookies issued at another home's address must never authorize a
	// new one. Direct pairings have their own origin and trust.
	changed := hadState && st.Channel != rm.channelID()
	if changed {
		st.Assistants, st.Clients = nil, nil
	}
	// Each browser permanently pins both the endpoint and the page signer
	// at an origin. Never ask it to accept a replacement at an old address.
	// Changing just the page signer leaves the OAuth issuer intact.
	if rm.conf.Wrap != "" && len(rm.names) != 0 && !changed {
		if err := rm.ensureChannelKeyLocked(); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("reading browser identity: %w", err)
		}
	}
	hadPages := rm.conf.Wrap != "" && len(st.Names) != 0
	retirePages := hadPages &&
		(changed || rm.conn == "" || rm.names[deviceHome] == "" || st.PagePin == "" || st.PagePin != rm.wrapped.pin)
	if retirePages {
		clear(rm.names)
	} else if hadPages {
		if err := rm.loadSaltsLocked(st.Salts); err != nil {
			return nil, err
		}
	}
	rePair := changed || rm.joined && rm.names[deviceHome] == ""
	for _, d := range st.Devices {
		if d == nil || d.ID == "" || d.Added.IsZero() || rm.devices[d.ID] != nil {
			return nil, errors.New("invalid device in remote state")
		}
		if rePair && !d.Direct {
			rm.cleanup = append(rm.cleanup, d.ID)
			continue
		}
		if d.App != "" && d.Keys == nil { // of one app: it reaches that one, at its address
			d.Apps, d.Keys = []string{d.App}, map[string]string{d.App: d.Hash}
		}
		d.App, d.Hash = "", ""
		d.GuestTitle = ""
		if d.GuestView != "" && (d.All || len(d.Apps) != 0 || d.Edit || d.Direct && !rm.directTLS) {
			return nil, errors.New("invalid guest device in remote state")
		}
		if d.Revision == 0 {
			d.Revision = 1
		}
		d.savedSeen = d.Seen
		rm.devices[d.ID] = d
	}
	for _, a := range st.Assistants {
		if a == nil || a.ID == "" || (a.Hash == "") == (a.ClientID == "") || rm.assistants[a.ID] != nil {
			return nil, errors.New("invalid AI chat in remote state")
		}
		// A refresh grant belongs to its issuer. Losing the pinned key or
		// changing zones requires a new sign-in at the new address.
		if a.ClientID != "" && rm.conn == "" {
			continue
		}
		if a.Version == 0 {
			a.Version = 1
		}
		if !a.Approved {
			a.Manage, a.Create = nil, false
		}
		a.savedSeen = a.Seen
		rm.assistants[a.ID] = a
	}
	if rm.conn == "" {
		st.Clients = nil
	}
	for _, c := range st.Clients {
		if c == nil || c.ID == "" || len(c.Redirects) == 0 || rm.clients[c.ID] != nil {
			return nil, errors.New("invalid OAuth client in remote state")
		}
		rm.clients[c.ID] = c
	}
	// Commit retirement even when offline. A chat-only profile can change
	// channels without any page names. Restoring the previous settings
	// must not bring back a retired grant.
	if retirePages || changed {
		if err := rm.saveLocked(); err != nil {
			return nil, fmt.Errorf("retiring remote access: %w", err)
		}
	}
	rm.withdrawLocked() // of chats gone since the rules were saved
	return rm, nil
}

func (rm *remote) saveLocked() error {
	rm.changedLocked()
	for id, d := range rm.devices {
		if gone(d) {
			delete(rm.devices, id)
			rm.cleanup = append(rm.cleanup, id)
		}
	}
	rm.closeLocked(func(*Device) bool { return false }) // those of devices just gone
	rm.expireLocked()
	rm.cleanViewsLocked()
	err := rm.writeStateLocked(filepath.Join(rm.dir, "state.json"))
	if err == nil && rm.persistFailed {
		err = os.Remove(filepath.Join(rm.s.data, "remote-revoked.json"))
		if errors.Is(err, os.ErrNotExist) {
			err = nil
		}
	}
	if err == nil {
		for _, d := range rm.devices {
			d.savedSeen = d.Seen
		}
		for _, a := range rm.assistants {
			a.savedSeen = a.Seen
		}
	}
	rm.persistFailed = err != nil
	rm.retryLocked()
	return err
}

// flushSeen persists the final observations between hourly updates.
func (rm *remote) flushSeen() error {
	if rm == nil {
		return nil
	}
	rm.mu.Lock()
	defer rm.mu.Unlock()
	for _, d := range rm.devices {
		if !d.Seen.Equal(d.savedSeen) {
			return rm.saveLocked()
		}
	}
	for _, a := range rm.assistants {
		if !a.Seen.Equal(a.savedSeen) {
			return rm.saveLocked()
		}
	}
	return nil
}

// A failed settings write must never leave new grants live. Callers roll
// grants back under mu before recording any restrictions in this fallback.
func (rm *remote) revokedLocked() {
	if err := rm.writeStateLocked(filepath.Join(rm.s.data, "remote-revoked.json")); err != nil {
		slog.Warn("remote restrictions could not be saved", "err", err)
	}
}

func (rm *remote) retryLocked() {
	if !rm.persistFailed && len(rm.cleanup) == 0 {
		rm.stopTimerLocked(&rm.retry)
	} else if rm.retry == nil && rm.ctx != nil && rm.ctx.Err() == nil {
		rm.scheduleLocked(&rm.retry, 30*time.Second)
	}
}

func (rm *remote) cleanViewsLocked() {
	rm.cleanup = slices.DeleteFunc(rm.cleanup, func(id string) bool {
		if id == "" || rm.devices[id] != nil {
			return true
		}
		if err := rm.s.dropViews(id); err != nil {
			slog.Warn("could not remove a device's saved views", "err", err)
			return false
		}
		return true
	})
}

func (rm *remote) writeStateLocked(file string) error {
	names := maps.Clone(rm.names)
	for app := range rm.salts {
		delete(names, app)
	}
	st := remoteState{Cleanup: rm.cleanup, Off: rm.off, Ports: rm.ports, Welcome: rm.welcome, Retired: rm.retired, Names: names, Salts: rm.salts, Connector: rm.conn, Devices: make([]*Device, 0, len(rm.devices))}
	st.Channel = rm.channelID()
	if rm.conf.Wrap != "" && len(rm.names) != 0 {
		st.PagePin = rm.wrapped.pin
	}
	if rm.directTLS {
		st.DirectTLS = &rm.direct
	} else {
		st.Direct = rm.direct
	}
	for _, d := range rm.devices {
		st.Devices = append(st.Devices, d)
	}
	sort.Slice(st.Devices, func(i, j int) bool { return st.Devices[i].Added.Before(st.Devices[j].Added) })
	for _, a := range rm.assistants {
		st.Assistants = append(st.Assistants, a)
	}
	sort.Slice(st.Assistants, func(i, j int) bool { return st.Assistants[i].Added.Before(st.Assistants[j].Added) })
	for _, c := range rm.clients {
		st.Clients = append(st.Clients, c)
	}
	sort.Slice(st.Clients, func(i, j int) bool { return st.Clients[i].Added.Before(st.Clients[j].Added) })
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	return writeAtomic(file, b)
}

// An unrelated install ends outstanding entry tokens, selected grants and pending
// pairings. Devices granted every future app keep that choice but must return
// through their home, at a new origin, with a new cookie. What a device has
// open of other apps stays open.
func (rm *remote) forgetApp(id string) error {
	rm.switching.Lock()
	defer rm.switching.Unlock()
	rm.mu.Lock()
	if !rm.code.All && slices.Contains(rm.code.Apps, id) || slices.Contains(rm.code.Serve, id) || slices.Contains(rm.code.Keep, id) {
		rm.code = pairCode{}
	}
	// Pending OAuth grants have no chat yet. Used codes stay until expiry
	// so replay detection can still revoke the original chat.
	if c := rm.oauth.connect; c != nil && slices.Contains(c.manage, id) {
		rm.oauth.connect = nil
	}
	for h, c := range rm.oauth.codes {
		if c.chat == "" && slices.Contains(c.manage, id) {
			delete(rm.oauth.codes, h)
		}
	}
	for k, p := range rm.entryTokens {
		if p.app == id {
			delete(rm.entryTokens, k)
		}
	}
	delete(rm.names, id)
	delete(rm.salts, id)
	delete(rm.welcome, id)
	for _, key := range []string{id, scanKey(id)} {
		if port := rm.ports[key]; port != 0 {
			rm.retired = append(rm.retired, port)
			delete(rm.ports, key)
		}
	}
	for _, d := range rm.devices {
		if (!d.Approved || d.scanned()) && !d.All && d.reaches(id) {
			delete(rm.devices, d.ID)
			continue
		}
		for _, list := range []*[]string{&d.Apps, &d.Serve, &d.Keep} {
			*list = slices.DeleteFunc(*list, func(app string) bool { return app == id })
		}
		d.dropKeys(func(app string) bool { return app == id })
	}
	for _, a := range rm.assistants {
		a.Manage = slices.DeleteFunc(a.Manage, func(app string) bool { return app == id })
		a.Version++
	}
	var active []net.Conn
	for c, uses := range rm.conns {
		if slices.ContainsFunc(uses, func(u use) bool { return u.key == id }) {
			active = append(active, c)
		}
	}
	// Always persist restrictions, even on a retry with nothing left in
	// memory to remove. The fallback also protects a restart before retry.
	err := rm.saveLocked()
	if err != nil {
		rm.revokedLocked()
	}
	rm.mu.Unlock()
	for _, key := range []string{id, scanKey(id)} {
		if f := rm.listeners[key]; f != nil {
			_ = f.hs.Close()
			delete(rm.listeners, key)
		}
	}
	closeDeviceConns(active)
	return err
}

// ---------------------------------------------------------- serving ---

// start serves devices until ctx ends: directly, if the person turned that on,
// and at the hub, if joined and the person didn't turn it off.
func (rm *remote) start(ctx context.Context, next http.Handler) error {
	rm.switching.Lock()
	defer rm.switching.Unlock()
	rm.mu.Lock()
	rm.ctx, rm.next = ctx, next
	rm.expireLocked()
	rm.retryLocked()
	rm.mu.Unlock()
	context.AfterFunc(ctx, rm.shutdown)
	if rm.direct {
		if err := rm.setDirect(true); err != nil {
			slog.Warn("direct access is off", "err", err)
		}
	} else {
		rm.syncDirect()
	}
	rm.mu.Lock()
	relay := rm.joined && !rm.off
	rm.mu.Unlock()
	if !relay {
		return nil
	}
	return rm.connect(ctx)
}

// Shutdown joins startup through switching. Do not hold it while waiting
// for handlers, which may themselves be trying to open an app.
func (rm *remote) shutdown() {
	rm.switching.Lock()
	rm.mu.Lock()
	rm.stopTimerLocked(&rm.retry)
	rm.stopTimerLocked(&rm.expire)
	active := rm.deviceConnsLocked(func(d *Device) bool { return d.Direct })
	rm.mu.Unlock()
	rm.stopDirect()
	rm.disconnect()
	rm.switching.Unlock()
	closeDeviceConns(active)
	rm.work.Wait()
	close(rm.done)
}

// Use the local server's drain deadline for device requests as well.
func (rm *remote) waitShutdown(ctx context.Context) error {
	if rm == nil {
		return nil
	}
	select {
	case <-rm.done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("waiting for device requests: %w", ctx.Err())
	}
}

// Closing an HTTP server does not wait for active requests. Admit each
// handler under the same lock that shutdown acquires after cancellation.
func (rm *remote) deviceServer(ctx context.Context, next http.Handler) *http.Server {
	srv := reach.Server(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rm.mu.Lock()
		if ctx.Err() != nil {
			rm.mu.Unlock()
			http.Error(w, "stopping", http.StatusServiceUnavailable)
			return
		}
		rm.work.Add(1)
		rm.mu.Unlock()
		defer rm.work.Done()
		serveTimed(next, w, r)
	}))
	srv.HTTP2 = &http.HTTP2Config{WriteByteTimeout: turnWait} // for what all its requests write
	srv.BaseContext = func(net.Listener) context.Context { return ctx }
	srv.ErrorLog = log.New(io.Discard, "", 0) // it would name the device's address
	srv.ConnContext = func(ctx context.Context, c net.Conn) context.Context { return context.WithValue(ctx, connKey{}, c) }
	srv.ConnState = func(c net.Conn, st http.ConnState) {
		if st == http.StateClosed {
			rm.detach(c)
		}
	}
	return srv
}

// timed is a request of a device, an AI chat or a public page. Its other end has
// turnWait for each read of the body and each write of the answer, or the time
// the handler sets: nothing else tells that a gateway vanished. A handler with
// nothing to say for longer is left alone.
type timed struct {
	http.ResponseWriter
	conn        *http.ResponseController
	body        io.ReadCloser
	arrived     bool      // the body, to its end
	read, write time.Time // what the handler set
}

func serveTimed(next http.Handler, w http.ResponseWriter, r *http.Request) {
	t := &timed{ResponseWriter: w, conn: http.NewResponseController(w), body: r.Body}
	if r.Body != http.NoBody {
		r.Body = t
		_ = t.conn.SetReadDeadline(time.Now().Add(turnWait)) // for a body the handler doesn't read, too
	}
	next.ServeHTTP(t, r)
	_ = t.conn.SetWriteDeadline(t.writeBy()) // for what the server still has to send
}

func (t *timed) writeBy() time.Time { return cmp.Or(t.write, time.Now().Add(turnWait)) }

func (t *timed) Read(b []byte) (int, error) {
	if !t.arrived {
		_ = t.conn.SetReadDeadline(cmp.Or(t.read, time.Now().Add(turnWait)))
	}
	n, err := t.body.Read(b)
	t.arrived = t.arrived || errors.Is(err, io.EOF)
	return n, err
}

func (t *timed) Close() error { return t.body.Close() }

func (t *timed) Write(b []byte) (n int, err error) {
	defer func() { _ = t.conn.SetWriteDeadline(time.Time{}) }()
	for {
		_ = t.conn.SetWriteDeadline(t.writeBy())
		k, err := t.ResponseWriter.Write(b[n:min(len(b), n+64<<10)])
		if n += k; err != nil || n == len(b) {
			return n, err
		}
	}
}

func (t *timed) FlushError() error {
	defer func() { _ = t.conn.SetWriteDeadline(time.Time{}) }()
	_ = t.conn.SetWriteDeadline(t.writeBy())
	return t.conn.Flush()
}

func (t *timed) SetReadDeadline(at time.Time) error {
	t.read = at
	return nil
}

func (t *timed) SetWriteDeadline(at time.Time) error {
	t.write = at
	return nil
}

func (t *timed) Unwrap() http.ResponseWriter { return t.ResponseWriter } // for a WebSocket, which ends before its handler does

type connKey struct{}
type deviceKey struct{}

// fromDevice marks what is asked as d's: for the checks below the request's
// own, and for the record of what is decided.
func fromDevice(ctx context.Context, d *Device) context.Context {
	return gates.FromDevice(context.WithValue(ctx, deviceKey{}, d), d.ID)
}

// An app on a device uses the app's local credential after forwarding.
// Check the original device grant again after reading a potentially slow body.
func (s *shell) deviceCurrent(r *http.Request, app string) bool {
	d, _ := r.Context().Value(deviceKey{}).(*Device)
	return d == nil || s.remote != nil && r.Context().Err() == nil && s.remote.stillReaches(d, app)
}

// attach counts the request's connection as the device's, for key (an app, or
// deviceHome): it is connected, and closed when either goes. False when the
// device was forgotten, or no longer reaches key, since it was read: the
// request goes no further.
func (rm *remote) attach(r *http.Request, device *Device, key string) bool {
	c, _ := r.Context().Value(connKey{}).(net.Conn)
	rm.mu.Lock()
	defer rm.mu.Unlock()
	if !rm.reachesLocked(device, key) {
		return false
	}
	now, uses := use{device.ID, key}, rm.conns[c]
	if c == nil || slices.Contains(uses, now) {
		return true
	}
	if r.ProtoMajor < 2 {
		uses = nil // it carries one request at a time, so those before this are answered
	}
	rm.carriesLocked(c, append(uses, now))
	return true
}

// carriesLocked notes what c carries, nothing once it is closed, and tells
// the person's page when a device is connected by it, or no longer is.
func (rm *remote) carriesLocked(c net.Conn, uses []use) {
	before := rm.connectedLocked()
	if len(uses) == 0 {
		delete(rm.conns, c)
	} else {
		rm.conns[c] = uses
	}
	if !maps.Equal(before, rm.connectedLocked()) {
		rm.changedLocked()
	}
}

// connectedLocked are the devices with an open connection.
func (rm *remote) connectedLocked() map[string]bool {
	on := map[string]bool{}
	for _, uses := range rm.conns {
		for _, u := range uses {
			on[u.device] = true
		}
	}
	return on
}

// reachesLocked says whether device, as it was read, is still one, and still
// reaches key (an app, or deviceHome) the way it came. rm.mu is held.
func (rm *remote) reachesLocked(device *Device, key string) bool {
	d := rm.devices[device.ID]
	return d != nil && d.Revision == device.Revision && !gone(d) && d.Approved && (key == deviceHome || d.reaches(key)) &&
		(!d.Direct || rm.direct || d.scanned() && rm.scansLocked(key)) && (d.Direct || !rm.off) && (rm.ctx == nil || rm.ctx.Err() == nil)
}

// stillReaches is reachesLocked for what outlives the check its request
// began with: one whose body came slowly, or a live connection.
func (rm *remote) stillReaches(device *Device, key string) bool {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	return rm.reachesLocked(device, key)
}

func (rm *remote) detach(c net.Conn) {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	if len(rm.conns[c]) != 0 {
		rm.carriesLocked(c, nil)
	}
}

// deviceToken is the token the app's page on a device asks the API with, as
// the app's local page asks with the app's own: a link from another site,
// which the device's cookie goes with, has none.
func (rm *remote) deviceToken(id, app string, direct bool) string {
	key := rm.s.token
	if app != deviceHome {
		key = rm.s.appToken(app)
	}
	m := hmac.New(sha256.New, []byte(key))
	_, _ = fmt.Fprintf(m, "device:%t:%s:%s", direct, app, id)
	return hex.EncodeToString(m.Sum(nil))
}

// deviceRoute is how a device reached this computer: through the relay, at origin
// https://<a random name>, or directly, at https://<this computer's
// address>:<a port>. A device paired by one route is a device of that route alone.
// One that scanned an app's own code came to that app's plain address (scan.go).
type deviceRoute struct {
	proof   string // only after authenticating the browser key
	origin  string
	direct  bool
	scanned bool
}

// at is what this route has its port and its key for app by.
func (via deviceRoute) at(app string) string {
	if via.scanned {
		return scanKey(app)
	}
	return app
}

func (via deviceRoute) secure() bool { return strings.HasPrefix(via.origin, "https://") }

func (via deviceRoute) directOrigin(host string, port int) string {
	scheme := "http://"
	if via.secure() {
		scheme = "https://"
	}
	return scheme + net.JoinHostPort(host, strconv.Itoa(port))
}

// deviceCookie signs a device in over HTTPS.
var deviceCookie = "__Host-" + identity.This.Cookie

// Cookies are shared across ports, so direct apps need distinct names.
func (via deviceRoute) cookie(key string) string {
	name := deviceCookie
	if !via.secure() {
		name = identity.This.Cookie
	}
	if via.direct && key != deviceHome {
		name += "-" + key
	}
	return name
}

func (via deviceRoute) issueCookie(w http.ResponseWriter, key, id, secret string) {
	if via.proof != "" {
		return
	}
	//nolint:gosec // G124: only legacy direct HTTP requires an insecure cookie
	// nosemgrep: go.lang.security.audit.net.cookie-missing-secure.cookie-missing-secure
	http.SetCookie(w, &http.Cookie{Name: via.cookie(key), Value: id + "." + secret, Path: "/", MaxAge: int(deviceLife.Seconds()),
		Secure: via.secure(), HttpOnly: true, SameSite: http.SameSiteLaxMode})
}

// deviceHeaders are those of every answer to a device.
func deviceHeaders(w http.ResponseWriter) {
	h := w.Header()
	web.SameOriginReferrer(h)
	web.NoSniff(h)
	web.Unframed(h)
	h.Set("Cache-Control", "no-store")
}

// serveHome serves a device at its home, reached one way: pairing, waiting,
// and once approved, the apps it reaches, each to open.
func (rm *remote) serveHome(w http.ResponseWriter, r *http.Request, via deviceRoute) {
	deviceHeaders(w)
	if r.URL.Path == web.Pair {
		rm.pair(w, r, via)
		return
	}
	d := rm.deviceOf(r, deviceHome, via)
	if r.URL.Path == web.Wait {
		rm.wait(w, r, d)
		return
	}
	words := pageWords(r)
	switch {
	case d == nil:
		// What another site has a browser send here, a form of its, comes
		// without the cookie from a device that has one.
		script := ""
		if via.canKeep() && r.Method == http.MethodGet {
			script = dropScript
		}
		form := ""
		if via.proof == "" {
			if code := pairingCode(r.URL.Query().Get(web.Start)); len(code) == startLen && r.URL.Path == "/" {
				// From its home screen. The address is our own path, and pairingCode lets only the code's letters through.
				// nosemgrep: go.lang.security.injection.open-redirect.open-redirect
				http.Redirect(w, r, web.Pair+"?code="+code, http.StatusSeeOther)
				return
			}
			form = pairForm(words, "") // a page on a home screen can't be opened with a camera
		}
		devicePage(w, http.StatusUnauthorized, words.scan, form, script)
		return
	case !d.Approved:
		devicePage(w, http.StatusForbidden, rm.fill(words.waiting, d.Label),
			`<p class="confirm">`+rm.confirmCode(d.ID)+`</p>`, waitScript)
		return
	}
	if !rm.attach(r, d, deviceHome) {
		devicePage(w, http.StatusUnauthorized, words.cantOpen, "", "")
		return
	}
	rm.saw(d)
	rm.renew(w, r, d, via)
	if d.GuestView != "" {
		rm.seat(w, r, d, via)
		return
	}
	if app, ok := strings.CutPrefix(r.URL.Path, web.Open); ok {
		rm.open(w, r, d, app, via)
		return
	}
	if app, ok := strings.CutPrefix(r.URL.Path, web.Icon); ok {
		rm.icon(w, r, d, app)
		return
	}
	rm.seat(w, r, d, via)
}

// appOrigin is app's own address for a device that reached this computer at
// host: its port here, or its random name, given now if it has none. "" when
// it can't have one.
func (rm *remote) appOrigin(app, host string, via deviceRoute) string {
	if via.direct {
		port := rm.listenerFor(app)
		if port == 0 {
			return ""
		}
		host, _, _ = net.SplitHostPort(host) // the address it reached this computer at, which directHost checked
		return via.directOrigin(host, port)
	}
	rm.mu.Lock()
	defer rm.mu.Unlock()
	if rm.names[app] == "" || rm.persistFailed {
		rm.nameLocked(app)
		if rm.saveLocked() != nil {
			return ""
		}
	}
	if rm.names[app] == "" {
		return ""
	}
	return "https://" + rm.names[app]
}

// open gives the device a pass to app, at the app's own address. Asked with
// ?keep, the pass is to the page there that keeps the app's files.
func (rm *remote) open(w http.ResponseWriter, r *http.Request, d *Device, asked string, via deviceRoute) {
	web.FramedBy(w.Header())
	a, ok := rm.s.verifiedApp(asked)
	if !ok || !d.reaches(a.ID) {
		if r.Method == http.MethodHead {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, "/", http.StatusSeeOther) // its home, as it is now
		return
	}
	app := a.ID
	origin := rm.appOrigin(app, r.Host, via)
	if origin == "" {
		devicePage(w, http.StatusServiceUnavailable, pageWords(r).cantOpen, "", "")
		return
	}
	rm.mu.Lock()
	if !rm.reachesLocked(d, app) {
		rm.mu.Unlock()
		http.Error(w, "the device changed", http.StatusForbidden)
		return
	}
	// The device checks it can reach the app's separate TLS address with
	// HEAD. Only a real navigation needs a pass.
	if via.proof != "" && r.Method == http.MethodHead {
		rm.mu.Unlock()
		w.Header().Set("X-WebApps-Page", origin)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	target := web.Launch
	if r.Method != http.MethodHead {
		now := wallNow()
		for k, ps := range rm.entryTokens {
			if now.After(ps.until) {
				delete(rm.entryTokens, k)
			}
		}
		p := randID() + randID()
		rm.entryTokens[p] = entryToken{device: d.ID, app: app, from: d.from, keep: r.URL.RawQuery == "keep" && via.canKeep() && d.keeps(app),
			until: now.Add(entryTokenLife)}
		if via.proof != "" {
			fields := url.Values{"p": {p}, "o": {via.origin}, "b": {hashOf(d.ID + "\x00" + origin)}}
			if salt := rm.salts[app]; salt != "" {
				fields.Set("s", salt)
			}
			target = rm.wrapped.fragment(rm.conn, fields)
		} else {
			target = withPage(web.Enter+"?pass="+p, appPage(app, r.URL.Query().Get("page")))
		}
	}
	rm.mu.Unlock()
	//nolint:gosec // G710: the origin is this computer's own address, which directHost checked, or a random name of the shell's own
	// nosemgrep: go.lang.security.injection.open-redirect.open-redirect
	http.Redirect(w, r, origin+target, http.StatusSeeOther)
}

// lowerExt is a file's extension, in lower case.
func lowerExt(name string) string { return strings.ToLower(path.Ext(name)) }

// iconTypes are the files an icon may be: pictures, never a page.
var iconTypes = map[string]bool{".svg": true, ".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true, ".avif": true, ".ico": true}

// icon is an app's icon, one of its shots or its video, for a device's home to show: as the
// app's own page has it, as a picture alone. It is served on the home's address, so nothing
// in it runs there: not a page, and an SVG's script sandboxed.
func (rm *remote) icon(w http.ResponseWriter, r *http.Request, d *Device, which string) {
	app, part, more := strings.Cut(which, "/")
	revMu.RLock()
	a, ok := rm.s.verifiedApp(app)
	file := a.Icon
	if more {
		file = ""
		if i, err := strconv.Atoi(part); err == nil && i >= 0 && i < len(a.Shots) {
			file = a.Shots[i]
		}
	}
	picture := iconTypes[lowerExt(file)]
	if part == seatVideo {
		file, picture = a.Video, true // appFrom took no other kind of file
	}
	if !ok || !d.reaches(app) || file == "" || r.Method != http.MethodGet || !picture || !rm.stillReaches(d, app) {
		revMu.RUnlock()
		http.NotFound(w, r)
		return
	}

	q := r.Clone(r.Context())
	q.URL.Path, q.URL.RawPath, q.URL.RawQuery = file, "", ""
	q.Host, q.RemoteAddr, q.TLS = strings.TrimPrefix(rm.s.appOrigin(app), "http://"), "127.0.0.1:0", nil
	revMu.RUnlock()
	q.Header = http.Header{}
	if asked := r.Header.Get("Range"); asked != "" { // Safari plays no video without its parts
		q.Header.Set("Range", asked)
	}
	rm.next.ServeHTTP(pictureOnly{noStore{w}}, q)
}

// pictureOnly answers with a picture's headers, whatever the handler set:
// nothing in it runs, and it is never read as anything else.
type pictureOnly struct{ noStore }

func (p pictureOnly) set() {
	web.Picture(p.Header())
}

func (p pictureOnly) WriteHeader(code int) {
	p.set()
	p.noStore.WriteHeader(code)
}

func (p pictureOnly) Write(b []byte) (int, error) {
	p.set()
	return p.noStore.Write(b)
}

// enter takes a pass at app's own address: the device's secret there, as a
// cookie of that address, and the app.
func (rm *remote) enter(w http.ResponseWriter, r *http.Request, app string, via deviceRoute) {
	p := r.URL.Query().Get("pass")
	rm.mu.Lock()
	ps, ok := rm.entryTokens[p]
	delete(rm.entryTokens, p)
	d := rm.devices[ps.device]
	if !ok || r.Method != http.MethodGet || time.Now().After(ps.until) || ps.app != app || !rm.appHereLocked(app, via) ||
		d == nil || gone(d) || !d.Approved || d.Direct != via.direct || !d.reaches(app) ||
		via.proof != "" && !rm.bindAppLocked(via.proof, ps) {
		rm.mu.Unlock()
		devicePage(w, http.StatusForbidden, pageWords(r).scan, "", "")
		return
	}
	if via.proof != "" {
		rm.mu.Unlock()
		http.Redirect(w, r, web.Launch, http.StatusSeeOther)
		return
	}
	if d.Keys == nil {
		d.Keys = map[string]string{}
	}
	secret := randID() + randID()
	old := maps.Clone(d.Keys)
	d.Keys[ps.from+app] = hashOf(secret)
	id := d.ID
	err := rm.saveLocked()
	if err != nil {
		d.Keys = old
	}
	rm.mu.Unlock()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	via.issueCookie(w, app, id, secret)
	if ps.keep {
		http.Redirect(w, r, web.Keeping, http.StatusSeeOther)
		return
	}
	// Launch checks that the cookie came back, whichever page is next.
	//nolint:gosec // G710: appPage only passes a path under this app at its own address
	// nosemgrep: go.lang.security.injection.open-redirect.open-redirect
	http.Redirect(w, r, withPage(web.Launch, appPage(app, r.URL.Query().Get("page"))), http.StatusSeeOther)
}

// homeOf is the device's home's address, the way via reached this computer,
// as a device at host (directly) finds it: "" if it has none yet.
func (rm *remote) homeOf(host string, via deviceRoute) string {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	if !via.direct {
		if n := rm.names[deviceHome]; n != "" {
			return "https://" + n
		}
		return ""
	}
	port := rm.ports[deviceHome]
	h, _, err := net.SplitHostPort(host)
	if port == 0 || err != nil || via.scanned { // one that scanned a code has none
		return ""
	}
	return via.directOrigin(h, port)
}

// The listener or relay may have selected this app before a replacement
// retired the address. Check the binding again with the credentials.
func (rm *remote) appHereLocked(app string, via deviceRoute) bool {
	if via.scanned {
		return rm.scansLocked(app)
	}
	if !via.direct {
		return !rm.off && rm.names[app] != "" && via.origin == "https://"+rm.names[app]
	}
	_, addr, _ := strings.Cut(via.origin, "://")
	_, port, err := net.SplitHostPort(addr)
	return err == nil && rm.direct && rm.directTLS == via.secure() && rm.ports[app] != 0 && port == strconv.Itoa(rm.ports[app])
}

// serveApp serves a device at app's own address, reached one way: the pass
// its home gave it, and then the app as its own page is served here (next is
// the shell's own handler). A device without its cookie here goes home for
// one.
func (rm *remote) serveApp(w http.ResponseWriter, r *http.Request, next http.Handler, app string, via deviceRoute) {
	deviceHeaders(w)
	// Home frames the whole handoff, including any error during launch.
	home := rm.homeOf(r.Host, via)
	switch {
	case via.scanned:
		web.FramedBy(w.Header()) // its own pages, as one it steers from
	case home != "":
		web.FramedBy(w.Header(), home)
	}
	if r.URL.Path == web.Enter {
		web.NoReferrer(w.Header())
		rm.enter(w, r, app, via)
		return
	}
	// The worker that keeps an app's files answers web.Drop itself. Here, there is none.
	if r.Method == http.MethodHead && r.URL.Path == web.Launch || r.URL.Path == web.Drop {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	// Bind the address, cookie and both tokens to one installation. Release
	// the lease before dispatch: a live connection can last indefinitely, and the
	// shell rechecks the captured local host before serving it.
	lease := rm.s.appAccess(app)
	lease.RLock()
	rm.mu.Lock()
	here := rm.appHereLocked(app, via)
	rm.mu.Unlock()
	if !here {
		lease.RUnlock()
		http.NotFound(w, r)
		return
	}
	local, appToken := rm.s.appAddress(app, metaOf(rm.s.data, app))
	d := rm.deviceOf(r, app, via)
	if d == nil || !d.Approved {
		lease.RUnlock()
		// We just issued a cookie. If it did not come back, automatically
		// asking home for another pass would loop until the browser gave up.
		if r.URL.Path == web.Launch {
			words := pageWords(r)
			devicePage(w, http.StatusUnauthorized, words.noSession, `<a href="/">`+words.retry+`</a>`, "")
			return
		}
		if rm.letIn(w, r, app, via) {
			//nolint:gosec // G710: appPage only passes a path under this app at its own address
			// nosemgrep: go.lang.security.injection.open-redirect.open-redirect
			http.Redirect(w, r, withPage(web.Launch, appPage(app, r.URL.Path)), http.StatusSeeOther)
			return
		}
		again := home + web.Open + app
		if r.URL.Path == web.Keeping {
			again += "?keep"
		} else if via.proof == "" {
			again = withPage(again, appPage(app, r.URL.Path)) // the browser keeps its fragment
		}
		if home == "" || r.Method != http.MethodGet || r.Header.Get("Authorization") != "" || r.Header.Get("Upgrade") != "" {
			devicePage(w, http.StatusUnauthorized, pageWords(r).scan, "", "")
			return
		}
		//nolint:gosec // G710: home is this computer's own address, which directHost checked, or a random name of the shell's own
		// nosemgrep: go.lang.security.injection.open-redirect.open-redirect
		http.Redirect(w, r, again, http.StatusSeeOther)
		return
	}
	if !rm.attach(r, d, app) {
		lease.RUnlock()
		devicePage(w, http.StatusUnauthorized, pageWords(r).cantOpen, "", "")
		return
	}
	token := ""
	if !via.scanned {
		token = rm.deviceToken(d.ID, app, via.direct)
	}
	lease.RUnlock()
	rm.saw(d)
	rm.renew(w, r, d, via)
	if keeping(w, r, func() *keepList {
		if !via.canKeep() || !d.keeps(app) {
			return nil
		}
		revMu.RLock()
		defer revMu.RUnlock()
		if _, ok := rm.s.verifiedApp(app); !ok {
			return nil
		}
		l, _ := rm.s.keptFiles(app)
		return l
	}) {
		return
	}
	if page := appPage(app, r.URL.Query().Get("page")); page != "" && r.URL.Path == web.Launch {
		// nosemgrep: go.lang.security.injection.open-redirect.open-redirect
		http.Redirect(w, r, (&url.URL{Path: page}).EscapedPath(), http.StatusFound)
		return
	}
	if via.scanned && (r.URL.Path == "/" || r.URL.Path == web.Launch) {
		http.Redirect(w, r, "/apps/"+app+"/", http.StatusFound) // no token: what would need it isn't here
		return
	}
	if r.URL.Path == "/" || r.URL.Path == web.Launch {
		// The app's page, as the shell opens it, with the device's token.
		http.Redirect(w, r, "/apps/"+app+"/#token="+token, http.StatusFound)
		return
	}
	// Past the app's own files, the API: asked with the device's token
	// alone, which only the app's page on the device has. Its live
	// connections, which a browser opens with no token, from its page alone.
	p := pagePath(r)
	// Static imports carry the app's cookie but cannot set a bearer header.
	module := web.InstalledModule(p) && r.URL.EscapedPath() == p && (r.Method == http.MethodGet || r.Method == http.MethodHead)
	socket := livePath(p) // the live sockets a device's page opens
	page := appPageFile(app, p) || socket || module
	if !page && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
		w.Header().Set("X-Webapps-Shell", "refused") // and not by an outside address
		http.Error(w, "only the app's page asks this", http.StatusUnauthorized)
		return
	}
	if !web.OriginIsOrAbsent(r, via.origin) {
		http.Error(w, "origin not allowed", http.StatusForbidden)
		return
	}
	// On a device the person paired, its tasks too: what an app's page does
	// there is its maker's to choose, as on this computer. The device's own
	// home starts none (seat).
	if d.Welcomed && toldVisitor(w, r) {
		return
	}
	// As the app's own page asks, from this computer: every check after
	// this is the one its page gets.
	if socket && r.ProtoMajor == 1 {
		// HTTP hands the connection to the socket. Keep it revocable until the reader returns.
		if c, ok := r.Context().Value(connKey{}).(net.Conn); ok {
			defer rm.detach(c)
		}
	}
	ctx := context.WithValue(fromDevice(r.Context(), d), pageOriginKey{}, strings.ToLower(via.origin))
	if socket {
		ctx = context.WithValue(ctx, pageTokenKey{}, token) // its first message carries it
		if via.scanned {
			ctx = context.WithValue(ctx, pageSealKey{}, rm.sealOf(d.ID))
		}
	}
	q := r.Clone(context.WithValue(ctx, framerKey{}, home))
	q.Host, q.RemoteAddr, q.TLS = strings.TrimPrefix(local, "http://"), "127.0.0.1:0", nil
	q.Header.Del("Cookie")
	if page {
		q.URL.Path, q.URL.RawPath = p, ""
		q.Header.Del("Authorization")
	} else {
		q.Header.Set("Authorization", "Bearer "+appToken)
	}
	if web.FromPage(r) {
		q.Header.Set("Origin", local)
	}
	next.ServeHTTP(noStore{w}, q)
}

// wait tells a waiting device, as a server-sent event, the moment the person
// decides it (or it goes): its page then asks again.
func (rm *remote) wait(w http.ResponseWriter, r *http.Request, d *Device) {
	events(w, r, func() (string, <-chan struct{}, bool) {
		rm.mu.Lock()
		defer rm.mu.Unlock()
		if d == nil {
			return "decided", nil, true
		}
		if kept := rm.devices[d.ID]; kept == nil || gone(kept) || kept.Approved {
			return "decided", nil, true
		}
		return "", rm.ring, false
	})
}

// events writes server-sent events: each event() is the data to send now ("" for
// none), the ring to wait on for the next, and whether it was the last. A
// comment every keepAlive keeps a proxy on the way from taking it for idle.
func events(w http.ResponseWriter, r *http.Request, event func() (data string, ring <-chan struct{}, last bool)) {
	out := openEventStream(w, eventWait)
	defer out.end()
	tick := time.NewTicker(keepAlive)
	defer tick.Stop()
	for {
		data, ring, last := event()
		if data != "" {
			if _, err := fmt.Fprintf(out, "data: %s\n\n", data); err != nil {
				return
			}
		}
		if out.flush() != nil || last {
			return
		}
	wait:
		for {
			select {
			case <-ring:
				break wait
			case <-tick.C:
				if _, err := io.WriteString(out, ": keep-alive\n\n"); err != nil || out.flush() != nil {
					return
				}
			case <-r.Context().Done():
				return
			}
		}
	}
}

// noStore keeps what a device is sent out of its browser's cache: whatever
// the handler said of caching, the response is no-store. The files of an app
// the person chose to keep on it are stored apart, by the pages of keep.go.
type noStore struct{ http.ResponseWriter }

func (n noStore) WriteHeader(code int) {
	n.Header().Set("Cache-Control", "no-store")
	n.ResponseWriter.WriteHeader(code)
}

func (n noStore) Write(b []byte) (int, error) {
	n.Header().Set("Cache-Control", "no-store") // as Write's own WriteHeader(200) would
	return n.ResponseWriter.Write(b)
}

// FlushError passes a stream's events on as they come (the API's server-sent
// events), no-store too when it is what sends the header.
func (n noStore) FlushError() error {
	n.Header().Set("Cache-Control", "no-store")
	return http.NewResponseController(n.ResponseWriter).Flush()
}

func (n noStore) Flush() { _ = n.FlushError() }

func (n noStore) Unwrap() http.ResponseWriter { return n.ResponseWriter } // http.ResponseController's deadlines

// deviceOf is the device the request's cookie is, at key's address (an app's,
// or deviceHome's): nil if none, or if it no longer reaches that app.
func (rm *remote) deviceOf(r *http.Request, key string, via deviceRoute) *Device {
	if via.proof != "" {
		return rm.wrappedDevice(key, via)
	}
	c, err := r.Cookie(via.cookie(via.at(key)))
	if err != nil {
		return nil
	}
	id, secret, ok := strings.Cut(c.Value, ".")
	if !ok {
		return nil
	}
	hash := hashOf(secret)
	rm.mu.Lock()
	defer rm.mu.Unlock()
	d := rm.devices[id]
	if d == nil || d.Direct != via.direct || gone(d) || (d.GuestView != "" && !via.secure()) || (key != deviceHome && !d.reaches(key)) {
		return nil
	}
	from, ok := d.keyed(via.at(key), hash)
	if !ok {
		return nil
	}
	cp := d.snapshot()
	cp.from = from
	return cp
}

func (rm *remote) saw(d *Device) {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	kept := rm.devices[d.ID]
	if kept == nil {
		return
	}
	now := wallNow()
	// Kept on disk the first time, and hourly: not on every request.
	save := kept.savedSeen.IsZero() || now.Sub(kept.savedSeen) >= time.Hour
	kept.Seen = now
	if d.from == homeScreenNew {
		kept.arrived()
		d.from, save = homeScreen, true
	}
	if save {
		if err := rm.saveLocked(); err != nil {
			slog.Warn("remote devices", "err", err)
		}
	}
}

// pair shows the code's page (GET: a link's preview uses nothing) and takes
// the code (POST): a device, waiting for the person's approval.
func (rm *remote) pair(w http.ResponseWriter, r *http.Request, via deviceRoute) {
	words := pageWords(r)
	switch r.Method {
	case http.MethodGet:
		code := pairingCode(r.URL.Query().Get("code"))
		// This computer's name is for whoever has its live code: the page
		// itself is anyone's to ask for.
		text := words.pairPlain
		rm.mu.Lock()
		live := rm.code.accepts(code, via)
		ready, label, sc := live && rm.code.Approved, rm.code.Label, rm.code.scope
		starts := rm.startsLocked(code, via)
		if starts != nil {
			ready, label, sc = true, starts.Label, scope{All: starts.All, Apps: slices.Clone(starts.Apps)}
		}
		rm.mu.Unlock()
		if d := rm.deviceOf(r, deviceHome, via); !live && d != nil && d.Approved {
			// Paired already, as a device with no one at it that opens its
			// link again as it starts: its home.
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		if ready {
			// Approved as the person made it: the page sends it at once, as
			// no one may be at the device to.
			steps, script := rm.trustSteps(words, sc, r.Host, via, true)
			devicePage(w, 200, rm.fill(words.pairReady, label), readyForm(words, code)+steps, script)
			return
		}
		steps, script := "", ""
		if live {
			text = rm.fill(words.pair)
			steps, script = rm.trustSteps(words, sc, r.Host, via, false)
		}
		devicePage(w, 200, text, pairForm(words, code)+steps, script)
	case http.MethodPost:
		if !web.OriginIsOrAbsent(r, via.origin) {
			http.Error(w, "origin not allowed", http.StatusForbidden)
			return
		}
		code := pairingCode(r.PostFormValue("code"))
		label := deviceLabel(r.PostFormValue("name"))
		rm.mu.Lock()
		unnamed := rm.code.accepts(code, via) && !rm.code.Approved // by the person, as they approve one they make
		rm.mu.Unlock()
		if label == "" && unnamed { // asked again, the code still good: it is how both ends will know the device
			devicePage(w, http.StatusBadRequest, words.needName, pairForm(words, code), "")
			return
		}
		if rm.letInWrapped(code, words.visitor, via) { // it scanned an app's own code
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		id, secret, err := rm.redeem(code, label, via)
		if err != nil {
			form := ""
			if via.proof == "" {
				form = pairForm(words, "")
			}
			devicePage(w, http.StatusForbidden, words.badCode, form, "")
			return
		}
		via.issueCookie(w, deviceHome, id, secret)
		http.Redirect(w, r, "/", http.StatusSeeOther)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

// trustSteps is what a device that comes directly sees instead of the form
// while its browser doesn't trust this computer's certificate, and the script
// that finds out. A person can go on past the browser's warning at the home,
// but an app has an address of its own, and there a browser gives no warning
// and opens nothing. So the page asks for the address of an app the code
// reaches. send has the script send the form once it answers.
func (rm *remote) trustSteps(words deviceWords, sc scope, host string, via deviceRoute, send bool) (steps, script string) {
	origin := ""
	if via.direct && via.secure() && sc.GuestView == "" {
		for _, a := range rm.s.Apps() {
			if sc.All || slices.Contains(sc.Apps, a.ID) {
				origin = rm.appOrigin(a.ID, host, via)
				break
			}
		}
	}
	if origin == "" {
		if send {
			script = submitScript
		}
		return "", script
	}
	return `<div id="untrusted" hidden>` + words.untrusted + `<p><a href="">` + words.retry + `</a></p></div>`,
		fmt.Sprintf(trustScript, origin+web.Launch, send)
}

// newCode is the one-time code, in place of any before: good once, for
// codeLife, for a device that reaches apps or a guest that sees one View.
func (rm *remote) newCode(sc scope) pairCode {
	// An offline editor may still show an old app with this same id. Issue
	// a code only for the installation it chose, on one side of any swap.
	revMu.RLock()
	defer revMu.RUnlock()
	if !rm.s.asChosen(sc) {
		return pairCode{}
	}
	sc.Installations = nil
	pc := pairCode{code: freshCode(), until: wallNow().Add(codeLife), scope: sc}
	rm.mu.Lock()
	if rm.conf.Wrap != "" && !rm.off {
		pc.wrapped = freshCode()
		for pc.wrapped == pc.code {
			pc.wrapped = freshCode()
		}
	}
	rm.code = pc
	rm.changedLocked()
	rm.mu.Unlock()
	return pc
}

func freshCode() string {
	b := make([]byte, codeLen)
	_, _ = rand.Read(b)
	return codeOf(b)
}

// codeOf is random as a code: a letter for each byte.
func codeOf(random []byte) string {
	b := make([]byte, len(random))
	for i := range b {
		b[i] = codeLetters[int(random[i])%len(codeLetters)]
	}
	return string(b)
}

// A guest code is never previewed or redeemed over legacy direct HTTP.
func (pc pairCode) accepts(code string, via deviceRoute) bool {
	want := pc.code
	if via.proof != "" {
		want = pc.wrapped
	}
	return want != "" && (pc.GuestView == "" || via.secure()) && time.Now().Before(pc.until) &&
		subtle.ConstantTimeCompare([]byte(code), []byte(want)) == 1
}

// pairingCode is s as a one-time code, or that of a home screen, made of the code's own letters, or ""
// if it isn't one. Built from codeLetters rather than returning s, so gosec's
// taint check (G705) sees nothing of the request reach the page.
func pairingCode(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	if len(s) != codeLen && len(s) != startLen {
		return ""
	}
	b := make([]byte, 0, startLen)
	for i := range len(s) {
		at := strings.IndexByte(codeLetters, s[i])
		if at < 0 {
			return ""
		}
		b = append(b, codeLetters[at])
	}
	return string(b)
}

// deviceLabel is the name the person gave a device, on one line, at most 40
// characters; "" for none.
func deviceLabel(name string) string { return oneLine(name, 40) }

// oneLine is s on one line, its spaces single, at most n characters.
func oneLine(s string, n int) string {
	line := strings.Join(strings.Fields(s), " ")
	if r := []rune(line); len(r) > n {
		line = strings.TrimSpace(string(r[:n]))
	}
	return line
}

// readyForm sends a code the person approved as they made it: the device has
// the name they gave it then.
func readyForm(words deviceWords, code string) string {
	return `<form method="post" action="` + web.Pair + `"><input type="hidden" name="code" value="` + html.EscapeString(code) + `">` +
		`<button>` + words.pairButton + `</button></form>`
}

// pairForm is the form a device pairs with: its name, as the person gives it,
// and the code.
func pairForm(words deviceWords, code string) string {
	if len(code) != codeLen {
		code = "" // of a home screen, and used
	}
	return `<form method="post" action="` + web.Pair + `">` +
		`<label>` + words.label + ` <input name="name" maxlength="40" autocomplete="off" required></label>` +
		`<label>` + words.codeLabel + ` <input name="code" class="code" autocomplete="one-time-code" autocapitalize="characters" maxlength="8" value="` + html.EscapeString(code) + `"></label>` +
		`<button>` + words.pairButton + `</button></form>`
}

// redeem uses the code. One a home screen starts with gives that device keys
// there. Any other gives a new device by the name the person gave it,
// reaching what the code said, waiting unless the person approved it as they
// made the code, and its secret at its home. Nothing the browser says of
// itself is kept.
func (rm *remote) redeem(code, label string, via deviceRoute) (id, secret string, err error) {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	pc, starts := rm.code, rm.startsLocked(code, via)
	if via.direct && (!rm.direct || rm.directTLS != via.secure()) || starts == nil && !pc.accepts(code, via) ||
		via.proof != "" && rm.homeProofLocked(via.proof) != nil {
		return "", "", errors.New("no such code")
	}
	id, secret = randID(), randID()+randID()
	credential := hashOf(secret)
	if via.proof != "" {
		credential = via.proof
	}
	if starts != nil {
		old := maps.Clone(starts.Keys)
		starts.Keys[homeScreenNew+deviceHome] = credential
		if err := rm.saveLocked(); err != nil {
			starts.Keys = old
			return "", "", err
		}
		return starts.ID, secret, nil
	}
	if pc.GuestView != "" {
		if _, err := rm.s.webViewByID(pc.GuestView); err != nil {
			return "", "", err
		}
	}
	rm.code = pairCode{}
	if pc.Approved {
		label = pc.Label // the person named it as they approved it
	}
	rm.devices[id] = &Device{ID: id, Revision: 1, Label: label, All: pc.All, Apps: slices.Clone(pc.Apps), Edit: pc.Edit, GuestView: pc.GuestView,
		Serve: slices.Clone(pc.Serve), Keep: slices.Clone(pc.Keep), Keys: map[string]string{deviceHome: credential}, Added: wallNow(), Direct: via.direct,
		Manage: pc.manage, Approved: pc.manage || pc.Approved} // manage: it showed the password, and no one else could approve it
	if err := rm.saveLocked(); err != nil {
		delete(rm.devices, id)
		return "", "", err
	}
	return id, secret, nil
}

// ------------------------------------------------- the person's API ---

// remoteApp is an app as the person chooses it for a device.
type remoteApp struct {
	Installation string `json:"installation"`
	ID           string `json:"id"`
	Name         string `json:"name"`
	Answers      bool   `json:"answers,omitempty"` // it declares operations a device could serve
}

// remoteView is what the person's page shows, and the ring that rings when it
// changes (nil when there are no devices at all: the state couldn't be read).
func (s *shell) remoteView() (map[string]any, <-chan struct{}) {
	rm := s.remote
	if rm == nil {
		return map[string]any{"joined": false}, nil
	}
	// Keep the app list and the permissions of the devices and chats on
	// the same side of any replacement.
	revMu.RLock()
	apps := []remoteApp{}
	for _, a := range s.Apps() {
		apps = append(apps, remoteApp{ID: a.ID, Name: a.Name, Installation: metaOf(s.data, a.ID).Installation, Answers: len(a.operations) != 0})
	}
	rm.mu.Lock()
	on := rm.connectedLocked()
	devices := []*Device{}
	for _, d := range rm.devices {
		if gone(d) {
			continue
		}
		cp := d.snapshot()
		cp.Live = on[d.ID]
		cp.OnScreen = d.Keys[homeScreen+deviceHome] != ""
		cp.Scanned = d.scanned()
		devices = append(devices, cp)
	}
	sort.Slice(devices, func(i, j int) bool { return devices[i].Added.Before(devices[j].Added) })
	v := map[string]any{"joined": rm.joined, "on": rm.joined && !rm.off, "canJoin": !rm.joined && s.enroll != nil, "connected": rm.atHubLocked(), "direct": rm.direct, "directTLS": rm.directTLS,
		"apps": apps, "devices": devices, "welcome": slices.Sorted(maps.Keys(rm.welcome)), "ai": rm.joined && (rm.conf.Zone != "" || rm.conf.Wrap != ""), "assistants": rm.assistantsViewLocked()}
	if c := rm.connectViewLocked(); c != nil {
		v["connecting"] = c
	}
	if rm.reconnect != "" {
		v["reconnect"] = rm.reconnect
	}
	if rm.persistFailed || len(rm.cleanup) > 0 {
		v["saveFailed"] = true
	}
	if rm.code.code != "" && time.Now().Before(rm.code.until) {
		v["code"] = rm.code.code
	}
	if rm.joined {
		v["host"] = rm.conf.Host
		v["wrappedRelay"] = rm.conf.Wrap != ""
	}
	ring := rm.ring
	rm.mu.Unlock()
	revMu.RUnlock()
	// Resolve titles once, outside the remote lock. Deleted views have no title.
	var titles map[string]string
	for _, d := range devices {
		if d.GuestView == "" {
			continue
		}
		if titles == nil {
			views, _ := s.savedWebViews()
			titles = make(map[string]string, len(views))
			for _, view := range views {
				titles[view.ID] = view.Title
			}
		}
		d.GuestTitle = titles[d.GuestView]
	}
	return v, ring
}

// A guest scope names just one saved View and gives no app access.
type scope struct {
	GuestView string   `json:"guestView,omitempty"`
	All       bool     `json:"all"`
	Apps      []string `json:"apps"`
	Edit      bool     `json:"edit"`
	Serve     []string `json:"serve"`
	Keep      []string `json:"keep"`
	// Approved: the person approves the device as they make the code, for
	// one with no one at it, by the name they give it here.
	Approved      bool              `json:"approved,omitempty"`
	Label         string            `json:"label,omitempty"`
	Revision      uint64            `json:"revision,omitempty"`
	Installations map[string]string `json:"installations,omitempty"`
	manage        bool              // never asked for: the setup alone gives it
}

func (s *shell) readScope(w http.ResponseWriter, r *http.Request) (scope, bool) {
	var sc scope
	// A guest choice must stand alone, even when blank, null or sent
	// alongside an explicitly false flag. Never fall back to an app grant.
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<14))
	var fields map[string]json.RawMessage
	if err != nil || jsonutil.DecodeObject(raw, &fields, "guestView") != nil || json.Unmarshal(raw, &sc) != nil {
		writeJSON(w, 400, map[string]any{"error": "invalid device access"})
		return sc, false
	}
	if _, guest := fields["guestView"]; guest {
		if r.Method != http.MethodPost || len(fields) != 1 || sc.GuestView == "" {
			writeJSON(w, 400, map[string]any{"error": "choose one View alone"})
			return sc, false
		}
		if _, err := s.webViewByID(sc.GuestView); err != nil {
			writeJSON(w, 404, map[string]any{"error": "no such View"})
			return sc, false
		}
		return sc, true
	}
	sc.Label = deviceLabel(sc.Label)
	if sc.Approved != (sc.Label != "") || sc.Approved && r.Method != http.MethodPost {
		writeJSON(w, 400, map[string]any{"error": "a device approved now is new, and has a name"})
		return sc, false
	}
	if sc.All {
		sc.Apps = nil
	}
	for _, list := range []*[]string{&sc.Apps, &sc.Serve, &sc.Keep} {
		slices.Sort(*list)
		*list = slices.Compact(*list)
		for _, app := range *list {
			if _, ok := s.installed(app); !ok {
				writeJSON(w, 404, map[string]any{"error": "no such app: " + app})
				return sc, false
			}
		}
	}
	if !sc.All && len(sc.Apps) == 0 {
		writeJSON(w, 400, map[string]any{"error": "choose every app, or one at least"})
		return sc, false
	}
	for _, app := range slices.Concat(sc.Serve, sc.Keep) {
		if !sc.All && !slices.Contains(sc.Apps, app) {
			writeJSON(w, 400, map[string]any{"error": "a device serves and keeps only apps it opens: " + app})
			return sc, false
		}
	}
	for _, app := range sc.Keep {
		revMu.RLock()
		_, err := s.keptFiles(app)
		revMu.RUnlock()
		if errors.Is(err, errKeepLarge) {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"error": err.Error() + ": " + app})
			return sc, false
		}
	}
	return sc, true
}

// asChosen says whether each app sc names is the installation the person saw as
// they chose it, and not one that took its place since. revMu is held.
func (s *shell) asChosen(sc scope) bool {
	return !slices.ContainsFunc(slices.Concat(sc.Apps, sc.Serve, sc.Keep), func(app string) bool {
		return metaOf(s.data, app).Installation != sc.Installations[app]
	})
}

func readSwitch(w http.ResponseWriter, r *http.Request) (on bool, reconnect string, ok bool) {
	var body struct {
		On        *bool  `json:"on"`
		Reconnect string `json:"reconnect"`
	}
	if !readObject(w, r, 1<<10, &body) {
		return false, "", false
	}
	if body.On == nil {
		writeJSON(w, 400, map[string]any{"error": "expected on to be true or false"})
		return false, "", false
	}
	return *body.On, body.Reconnect, true
}

// setRelay turns the relay on or off: off, the shell leaves the hub. A first
// join, or a replacement confirmed by reconnect, enrolls before it connects.
func (rm *remote) setRelay(ctx context.Context, on bool, reconnect string) (status int, err error) {
	rm.switching.Lock()
	defer rm.switching.Unlock()
	rm.mu.Lock()
	joinedNow := rm.joined
	pending := rm.reconnect
	rm.mu.Unlock()
	if on && reconnect != pending || !on && reconnect != "" {
		return 409, errors.New("hub settings changed, confirm the connection again")
	}
	if !joinedNow {
		if !on {
			return 204, nil
		}
		if err := rm.enroll(ctx, rm.s.enroll); err != nil {
			status := 502
			if errors.Is(err, errNoEnroll) {
				status = 409
			}
			return status, errors.New("could not join the hub")
		}
	}
	rm.mu.Lock()
	before := rm.off
	rm.off = !on
	if before != rm.off {
		rm.code = pairCode{} // the routes shown at pairing changed
	}
	err = rm.saveLocked()
	if err != nil {
		if on {
			rm.off = before
		} else {
			rm.revokedLocked()
		}
	}
	rm.mu.Unlock()
	if err == nil && on {
		if err = rm.connect(rm.ctx); err != nil && rm.ctx.Err() == nil { //nolint:contextcheck // the hub's connection lasts as the shell does, not as this request
			// Not at the hub: the switch says so, to be tried again.
			rm.mu.Lock()
			rm.off = true
			if rm.saveLocked() != nil {
				rm.revokedLocked()
			}
			rm.mu.Unlock()
		}
	}
	if !on {
		rm.disconnect()
	}
	if err != nil {
		return 500, err
	}
	return 204, nil
}

// pairLink is a link with a one-time code, for one route a device reaches this
// computer.
type pairLink struct {
	Way  string `json:"way"` // direct or relay
	Link string `json:"link"`
	// Home: for a device approved as the code was made, its home that way,
	// which it opens once paired, with no code.
	Home string `json:"home,omitempty"`
}

// pairLinks is what a new device is connected with.
type pairLinks struct {
	Code  string     `json:"code"`
	Until time.Time  `json:"until"`
	Links []pairLink `json:"links"`
	Scope scope      `json:"scope"`
	Root  string     `json:"root,omitempty"` // the person compares it with the one the device shows
	// Direct HTTPS has a root of its own. Only its certificate is sent.
	DirectRoot string `json:"directRoot,omitempty"`
	DirectCert []byte `json:"directCert,omitempty"`
}

// pairing makes a one-time code for a device that reaches what sc says, and a
// link with it, and its QR, to the devices' home for each route a device reaches
// this computer now: directly at each of its addresses, and through the relay.
func (rm *remote) pairing(sc scope) (*pairLinks, int, error) {
	port := rm.listenerFor(deviceHome)
	var relay string
	rm.mu.Lock()
	wifi, conf, own := rm.wifi, rm.conf, rm.own
	direct := rm.direct && port != 0 && rm.ports[deviceHome] == port
	if rm.joined && !rm.off && (conf.Zone == "" || own != nil) {
		rm.nameLocked(deviceHome)
		if n := rm.names[deviceHome]; n != "" {
			relay = "https://" + n
		}
	}
	err := rm.saveLocked()
	rm.mu.Unlock()
	if err != nil {
		return nil, 500, err
	}
	var bases []string
	if direct && (sc.GuestView == "" || wifi != nil) {
		bases = rm.directLinks(port, wifi)
		if len(bases) == 0 && wifi != nil && relay == "" {
			return nil, 409, errors.New("The network changed. Turn direct access off and on to use its new addresses.") //nolint:staticcheck // ST1005: shown to the person as it is
		}
	}
	direct = len(bases) != 0
	if relay != "" {
		bases = append([]string{relay}, bases...)
	}
	if len(bases) == 0 {
		return nil, 409, errors.New("devices reach this computer no way now: turn directly or the relay on")
	}
	sc.Revision = 0
	pc := rm.newCode(sc)
	if pc.code == "" {
		return nil, http.StatusConflict, errAppsChanged
	}
	rm.mu.Lock()
	var wrappedLink string
	if conf.Wrap != "" && relay != "" && rm.wrapped.key != nil && rm.conn != "" && pc.wrapped != "" {
		wrappedLink = relay + rm.wrapped.fragment(rm.conn, url.Values{"c": {pc.wrapped}})
	}
	changed := conf.Wrap != "" && relay != "" && wrappedLink == "" || rm.code.code != pc.code || rm.wifi != wifi ||
		direct && !rm.direct || relay != "" && (rm.off || rm.own != own)
	if changed && rm.code.code == pc.code {
		rm.code = pairCode{}
		rm.changedLocked()
	}
	rm.mu.Unlock()
	if changed {
		return nil, 409, errors.New("Device access changed. Make a new code.") //nolint:staticcheck // ST1005: shown to the person as it is
	}
	out := &pairLinks{Code: pc.code, Until: pc.until, Links: []pairLink{}, Scope: pc.scope}
	for _, base := range bases {
		l := pairLink{Way: "direct", Link: base + web.Pair + "?code=" + pc.code}
		if pc.Approved {
			l.Home = base + "/"
		}
		if base == relay {
			l.Way = "relay"
			if conf.Wrap != "" {
				l.Link = wrappedLink
			}
			// The device trusts this shell's own root first. The
			// gateway's page has the root and the link in its fragment.
			if conf.Pair != "" && own != nil {
				out.Root = own.Fingerprint()
				l.Link = "https://" + conf.Pair + "/#r=" + base64.RawURLEncoding.EncodeToString(own.DER()) +
					"&n=" + url.QueryEscape(l.Link)
			}
		}
		out.Links = append(out.Links, l)
	}
	if direct && wifi != nil {
		out.DirectRoot, out.DirectCert = wifi.Fingerprint(), wifi.DER()
	}
	return out, 200, nil
}

func (s *shell) remoteRoutes(mux *http.ServeMux) {
	// devices: the routes of devices either way; joined: of the relay.
	devices := func(h http.HandlerFunc) http.HandlerFunc {
		return s.personal(func(w http.ResponseWriter, r *http.Request) {
			if s.remote == nil {
				writeJSON(w, 500, map[string]any{"error": "devices are off: the shell couldn't read their state"})
				return
			}
			h(w, r)
		})
	}
	joined := func(h http.HandlerFunc) http.HandlerFunc {
		return devices(func(w http.ResponseWriter, r *http.Request) {
			if _, joined := s.remote.confNow(); !joined {
				writeJSON(w, 409, map[string]any{"error": "not joined to a hub: " + identity.This.Program + " remote join"})
				return
			}
			h(w, r)
		})
	}
	mux.HandleFunc("GET /shell/remote", s.personal(func(w http.ResponseWriter, r *http.Request) {
		v, _ := s.remoteView()
		writeJSON(w, 200, v)
	}))
	// The same, as server-sent events: now, and again each time it changes
	// (once, when there are no devices at all).
	mux.HandleFunc("GET /shell/remote/events", s.personal(func(w http.ResponseWriter, r *http.Request) {
		events(w, r, func() (string, <-chan struct{}, bool) {
			v, ring := s.remoteView()
			b, _ := json.Marshal(v)
			return string(b), ring, ring == nil
		})
	}))
	// The relay's switch.
	mux.HandleFunc("PUT /shell/remote", devices(func(w http.ResponseWriter, r *http.Request) {
		on, reconnect, ok := readSwitch(w, r)
		if !ok {
			return
		}
		if status, err := s.remote.setRelay(r.Context(), on, reconnect); err != nil {
			writeJSON(w, status, map[string]any{"error": err.Error()})
			return
		}
		w.WriteHeader(204)
	}))
	// The direct switch: on, the devices' home listens on its port, and each
	// app opened before on its own; off, none.
	mux.HandleFunc("PUT /shell/remote/direct", devices(func(w http.ResponseWriter, r *http.Request) {
		on, _, ok := readSwitch(w, r)
		if !ok {
			return
		}
		rm := s.remote
		rm.switching.Lock()
		defer rm.switching.Unlock()
		if err := rm.setDirect(on); err != nil {
			writeJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		w.WriteHeader(204)
	}))
	// The app's switch for letting a device in as it scans the app's code.
	mux.HandleFunc("PUT /shell/remote/welcome/{app}", devices(s.welcomeRoute))
	// A one-time code for a device that reaches every app or the ones chosen.
	mux.HandleFunc("POST /shell/remote/code", devices(func(w http.ResponseWriter, r *http.Request) {
		sc, ok := s.readScope(w, r)
		if !ok {
			return
		}
		links, status, err := s.remote.pairing(sc)
		if err != nil {
			writeJSON(w, status, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, links)
	}))
	// What a device reaches, changed: its connections close, to open again where
	// it still may.
	mux.HandleFunc("PUT /shell/remote/devices/{d}", devices(func(w http.ResponseWriter, r *http.Request) {
		sc, ok := s.readScope(w, r)
		if !ok {
			return
		}
		change := func(rm *remote, d *Device) error {
			if d.GuestView != "" {
				return errors.New("pair a new device to change guest access")
			}
			if d.Manage {
				return errors.New("a device that manages this computer reaches every app")
			}
			if d.Welcomed {
				return errors.New("pair the device to give it other apps")
			}
			d.All, d.Apps, d.Edit, d.Serve, d.Keep = sc.All, sc.Apps, sc.Edit, sc.Serve, sc.Keep
			d.dropKeys(func(app string) bool { return !d.reaches(app) })
			rm.closeLocked(func(o *Device) bool { return o.ID == d.ID })
			return nil
		}
		// On one side of any replacement of an app the person chose.
		lockedReply(w, revMu.RLocker(), func() (int, any) {
			if !s.asChosen(sc) {
				return http.StatusConflict, errAppsChanged
			}
			s.remote.mu.Lock()
			defer s.remote.mu.Unlock()
			return s.remote.changeLocked(r.PathValue("d"), sc.Revision, change)
		})
	}))
	// Approved with the code the device shows: the person has it in front of them.
	mux.HandleFunc("POST /shell/remote/devices/{d}/approve", devices(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Code     string `json:"code"`
			Revision uint64 `json:"revision"`
		}
		if !readObject(w, r, 1<<10, &body) {
			return
		}
		rm, id := s.remote, r.PathValue("d")
		if !sameCode(body.Code, rm.confirmCode(id)) {
			writeJSON(w, 403, map[string]any{"error": "that isn't the code the device shows"})
			return
		}
		rm.change(w, id, body.Revision, func(rm *remote, d *Device) error {
			if d.GuestView != "" {
				if _, err := rm.s.webViewByID(d.GuestView); err != nil {
					return errors.New("the View is unavailable")
				}
			}
			d.Approved = true
			return nil
		})
	}))
	mux.HandleFunc("DELETE /shell/remote/devices/{d}", devices(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Revision uint64 `json:"revision"`
		}
		if !readObject(w, r, 1<<10, &body) {
			return
		}
		s.remote.change(w, r.PathValue("d"), body.Revision, func(rm *remote, d *Device) error {
			rm.closeLocked(func(o *Device) bool { return o.ID == d.ID })
			delete(rm.devices, d.ID)
			rm.cleanup = append(rm.cleanup, d.ID)
			return nil
		})
	}))
	s.assistantRoutes(mux, joined)
	s.connectRoutes(mux, joined)
}

var errAppsChanged = errors.New("the apps have changed")

// change makes one change of the person's to a device, if it is as the person
// saw it.
func (rm *remote) change(w http.ResponseWriter, id string, revision uint64, f func(*remote, *Device) error) {
	lockedReply(w, &rm.mu, func() (int, any) { return rm.changeLocked(id, revision, f) })
}

func (rm *remote) changeLocked(id string, revision uint64, f func(*remote, *Device) error) (int, any) {
	d := rm.devices[id]
	if d == nil || gone(d) {
		return 404, errors.New("no such device")
	}
	if revision == 0 || d.Revision != revision {
		return http.StatusConflict, errors.New("the device's permissions have changed")
	}
	before := *d
	if err := f(rm, d); err != nil {
		return http.StatusConflict, err
	}
	d.Revision++
	if err := rm.saveLocked(); err != nil {
		if rm.devices[id] != nil {
			d.Approved = d.Approved && before.Approved
			d.Edit = d.Edit && before.Edit
			d.Serve = slices.DeleteFunc(slices.Clone(d.Serve), func(app string) bool { return !before.serves(app) })
			d.Keep = slices.DeleteFunc(slices.Clone(d.Keep), func(app string) bool { return !before.keeps(app) })
			if !before.All {
				if d.All {
					d.Apps = before.Apps
				} else {
					d.Apps = slices.DeleteFunc(slices.Clone(d.Apps), func(app string) bool { return !before.reaches(app) })
				}
				d.All = false
			}
		}
		rm.revokedLocked()
		return 500, err
	}
	return 204, nil
}

// ------------------------------------------------- the device's pages ---

type deviceWords struct {
	scan, waiting, pair, pairPlain, pairReady, label, needName, codeLabel, pairButton, badCode, cantOpen string
	noSession, retry, visitor, untrusted                                                                 string
}

// fill puts this computer's and the device's names in words, as text.
func (rm *remote) fill(words string, device ...string) string {
	r := []string{"{shell}", html.EscapeString(rm.s.namer.Name())}
	if len(device) > 0 {
		r = append(r, "{device}", html.EscapeString(device[0]))
	}
	return strings.NewReplacer(r...).Replace(words)
}

// pageWords are the device's pages' words, in its browser's language:
// {shell} and {device} are filled in (fill).
func pageWords(r *http.Request) deviceWords {
	product := identity.This.Name
	if pageLanguage(r) == "nb" {
		return deviceWords{
			scan:       "Skann koden i " + product + " for å koble til denne enheten.",
			waiting:    "Dette er <strong>{device}</strong>. På <strong>{shell}</strong>: skriv inn denne koden for å godkjenne den. Kommer ikke koden fram der, så ikke godkjenn.",
			pair:       "Koble denne enheten til <strong>{shell}</strong>, med engangskoden derfra.",
			pairPlain:  "Koble til denne enheten, med engangskoden fra " + product + ".",
			pairReady:  "Kobler denne enheten til <strong>{shell}</strong> som <strong>{device}</strong>.",
			label:      "Hva kaller du enheten? Det er navnet den står med i " + product + ".",
			needName:   "Gi enheten et navn først: det er slik du kjenner den igjen i " + product + ".",
			codeLabel:  "Engangskode",
			pairButton: "Koble til",
			badCode:    "Koden virker ikke: den er brukt, utløpt eller feil. Lag en ny i " + product + ".",
			cantOpen:   "Appen kan ikke åpnes nå. Prøv igjen om litt.",
			noSession:  "Appen fikk ikke startet en økt. Sjekk at nettleseren tillater informasjonskapsler for " + product + ".",
			retry:      "Prøv igjen",
			visitor:    "Skannet enhet {n}",
			untrusted: "<p><strong>Enheten stoler ikke på sertifikatet fra datamaskinen ennå, så ingen web apper kan åpnes her.</strong></p><ol>" +
				"<li>Velg <em>Last ned sertifikat</em> på datamaskinen, og send filen til denne enheten, for eksempel med AirDrop.</li>" +
				"<li>Åpne filen her og installer sertifikatet, bare hvis hele fingeravtrykket er det samme som på datamaskinen. På iPhone og iPad: Innstillinger → Generelt → VPN og enhetsadministrering.</li>" +
				"<li>På iPhone og iPad slår du det så på under Innstillinger → Generelt → Om → Innstillinger for sertifikattillit.</li></ol>",
		}
	}
	return deviceWords{
		scan:       "Scan the code in " + product + " to connect this device.",
		waiting:    "This is <strong>{device}</strong>. On <strong>{shell}</strong>, enter this code to approve it. If it doesn't ask for one there, don't approve it.",
		pair:       "Connect this device to <strong>{shell}</strong>, with the one-time code from there.",
		pairPlain:  "Connect this device, with the one-time code from " + product + ".",
		pairReady:  "Connecting this device to <strong>{shell}</strong> as <strong>{device}</strong>.",
		label:      "What do you call this device? It's the name " + product + " lists it by.",
		needName:   "Give this device a name first: it's how you'll know it in " + product + ".",
		codeLabel:  "One-time code",
		pairButton: "Connect",
		badCode:    "That code doesn't work: it's used, expired or wrong. Make a new one in " + product + ".",
		cantOpen:   "That app can't be opened now. Try again in a moment.",
		noSession:  "The app couldn’t start a session. Check that the browser allows cookies for " + product + ".",
		retry:      "Retry",
		visitor:    "Scanned device {n}",
		untrusted: "<p><strong>This device doesn’t trust the computer’s certificate yet, so no web app can open here.</strong></p><ol>" +
			"<li>On the computer, choose <em>Download certificate</em>, and send the file to this device, for example with AirDrop.</li>" +
			"<li>Open the file here and install the certificate, only if its whole fingerprint is the one on the computer. On iPhone and iPad: Settings → General → VPN &amp; Device Management.</li>" +
			"<li>On iPhone and iPad, then turn it on under Settings → General → About → Certificate Trust Settings.</li></ol>",
	}
}

// The device's pages' scripts, at most one a page: waitScript asks again
// the moment the person decides (web.Wait), at the home's own address, which
// is what a home screen would open; submitScript sends the page's
// form once it is read; trustScript shows the form once the address given
// answers, or what to do when it doesn't. One that says nothing in 10
// seconds isn't refused for its certificate.
const (
	waitScript   = `history.replaceState(null, "", "/"); new EventSource("` + web.Wait + `").onmessage = () => location.reload();`
	submitScript = `addEventListener("DOMContentLoaded", () => document.forms[0].submit());`
	trustScript  = `const asked = Promise.race([fetch(%q, { method: "HEAD", mode: "no-cors", credentials: "omit", cache: "no-store" }).then(() => true, () => false),
new Promise((late) => setTimeout(() => late(true), 10000))]);
addEventListener("DOMContentLoaded", async () => {
const form = document.forms[0], untrusted = document.getElementById("untrusted");
form.hidden = true;
const trusted = await asked;
untrusted.hidden = trusted;
form.hidden = !trusted;
if (trusted && %t) form.submit();
});`
)

// devicePage is one of the device's own pages: fixed words, and more, the
// shell's own markup, and script, one of the scripts above or none.
func devicePage(w http.ResponseWriter, status int, text, more, script string) {
	// Keep the ancestor restriction set by deviceHeaders or the app launch.
	nonce, head := "", ""
	if script != "" {
		nonce = randID()
		head = `<script nonce="` + nonce + `">` + script + `</script>`
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	web.DevicePage(w.Header(), nonce)
	w.WriteHeader(status)
	// The fragments come from this file. fill and pairForm escape all supplied text.
	// nosemgrep: go.lang.security.audit.xss.no-fprintf-to-responsewriter.no-fprintf-to-responsewriter
	_, _ = fmt.Fprintf(w, `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="color-scheme" content="light dark">%s<title>`+identity.This.Name+`</title>
<style>
:root{color-scheme:light dark;--fg:#1d1f24;--muted:#5d6270;--bg:#eef0f4;--card:#fff;--line:#d7dbe3;--accent:#3557d6}
@media (prefers-color-scheme:dark){:root{--fg:#e9ebf0;--muted:#9aa0ad;--bg:#111317;--card:#1b1e25;--line:#2c313b;--accent:#8ea6ff}}
*{box-sizing:border-box}
[hidden]{display:none!important}
body{font:17px/1.5 system-ui,sans-serif;margin:0;padding:12vh 1.25rem 3rem;background:var(--bg);color:var(--fg)}
main{max-width:30rem;margin:0 auto}
p{margin:0 0 1.25rem}
.muted{color:var(--muted)}
input,button{font:inherit;padding:.6rem .8rem;border-radius:10px;border:1px solid var(--line);background:var(--card);color:var(--fg)}
button{background:var(--accent);border-color:var(--accent);color:#fff;font-weight:600;padding:.6rem 1.2rem}
form{display:flex;flex-direction:column;gap:1rem;align-items:stretch}
label{display:flex;flex-direction:column;gap:.35rem;font-weight:600;font-size:.95rem}
label input{font-weight:400}
.code{letter-spacing:.2em;text-transform:uppercase;font-family:ui-monospace,monospace}
.confirm{font:600 2.4rem/1.2 ui-monospace,monospace;letter-spacing:.12em;text-align:center;padding:1rem;border-radius:14px;background:var(--card);border:1px solid var(--line)}
</style></head>
<body><main><p>%s</p>%s</main></body></html>`, head, text, more)
}
