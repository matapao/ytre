package shell

// Setting up a computer that runs the shell and nothing else, such as a
// Raspberry Pi. No one signs in to it and it may have no screen, so it opens a
// hotspot, and any phone on it finds the setup page. The page joins the
// computer to a Wi-Fi network, or leaves it with its own hotspot alone.
//
// Afterwards the same address lets the first device that has the hotspot's
// password manage the computer. What the page sends is sealed to a key this run
// of the shell made: the form with a new password in it, and later, instead of
// the password itself, something sealed with it.

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/mlkem"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/matapao/indre/x/reach"
	"github.com/matapao/ytre/internal/identity"
	"github.com/matapao/ytre/internal/jsonutil"
	"github.com/matapao/ytre/internal/network"
	"github.com/matapao/ytre/internal/web"
)

// hostNetwork is what the setup asks of the computer's network.
type hostNetwork interface {
	Status(ctx context.Context) (network.Status, error)
	Scan(ctx context.Context) ([]network.Wifi, error)
	Join(ctx context.Context, h network.Home) error
	Rejoin(ctx context.Context) error
	Forget(ctx context.Context) error
	Share(ctx context.Context, h network.Hotspot) error
	Unshare(ctx context.Context) error
}

// setupTimes are how long the setup waits for each thing.
type setupTimes struct {
	answer time.Duration // an answer has reached the phone, before the hotspot it came over closes
	look   time.Duration // how often it looks at the network
	lost   time.Duration // a router that restarts is back, or the hotspot opens
	again  time.Duration // a network it lost is tried again, which closes the hotspot
	idle   time.Duration // ...and only once no one has used the page for this long
	chats  time.Duration // between two tries to turn the relay on
}

var setupWaits = setupTimes{answer: 2 * time.Second, look: 10 * time.Second, lost: time.Minute,
	again: 5 * time.Minute, idle: 2 * time.Minute, chats: time.Minute}

const (
	setupConnections = 64      // a few phones, each with a few at once
	setupBytes       = 4 << 10 // a form is a few names and passwords
	setupGuesses     = 5       // wrong passwords in a minute from one address
	setupAllGuesses  = 20      // and from everyone together
	setupLabel       = "ytre setup v2"
	setupRounds      = 100_000 // for one who posed as this computer, each guess at a password costs this much
)

// setupState is what the setup keeps, in setup.json.
type setupState struct {
	Done     bool   `json:"done"`
	Wifi     string `json:"wifi,omitempty"`  // the network it joins
	Alone    bool   `json:"alone,omitempty"` // it stays on its own hotspot
	Hotspot  string `json:"hotspot"`         // its own network's name
	Password string `json:"password"`        // and its password, which the first device that manages shows it knows
	Chats    bool   `json:"chats,omitempty"` // AI chats are to reach it, once it is on the internet
}

// setupForm is what the person chose.
type setupForm struct {
	Wifi     string `json:"wifi"` // the network to join, or "" for none
	Key      string `json:"key"`  // its password
	Alone    bool   `json:"alone"`
	Password string `json:"password"` // for its own hotspot
	Chats    bool   `json:"chats"`
	Country  string `json:"country"`
	Zone     string `json:"zone"`
	Language string `json:"language"`
	Now      int64  `json:"now"` // the time where the person is, in seconds since 1970
}

type setup struct {
	s      *shell
	net    hostNetwork
	times  setupTimes
	file   string                                                      // setup.json
	local  func(ctx context.Context, country, zone, lang string) error // gives the computer where it is, and its language
	clock  func(ctx context.Context, now int64) error                  // gives the computer the time
	screen func() bool                                                 // a screen is connected
	over   string                                                      // a file that says to start over, left by the card
	key    *setupKey
	asked  chan setupForm

	mu      sync.Mutex
	st      setupState
	now     network.Status
	near    []network.Wifi
	open    *network.Hotspot // the hotspot it made, while it is on
	joining string           // what it is trying now: a network's name, or its own hotspot's
	problem string           // why the last try failed: password, unseen, failed
	tried   string           // the network of that try
	lost    time.Time        // since when it is on no network
	retried time.Time
	used    time.Time // when the page was last asked for
	chats   time.Time // when the relay was last tried
	wrong   []guess
	opened  map[[32]byte]bool // what came sealed with the password, each by its hash
}

// guess is a password from an address that isn't known to be right.
type guess struct {
	from string
	at   time.Time
}

func newSetup(s *shell, n hostNetwork) (*setup, error) {
	if s.remote == nil {
		return nil, errors.New("the devices' settings aren't read, so this computer can't be set up")
	}
	// Devices find it by its name, because no one is at hand to renew a
	// certificate as its address changes.
	s.remote.steady = true
	key, err := newSetupKey()
	if err != nil {
		return nil, err
	}
	u := &setup{s: s, net: n, times: setupWaits, file: filepath.Join(s.data, "setup.json"), local: localise, clock: setClock, screen: screenConnected,
		key: key, asked: make(chan setupForm, 1), lost: time.Now(), opened: map[[32]byte]bool{}}
	if dir := os.Getenv("RUNTIME_DIRECTORY"); dir != "" {
		u.over = filepath.Join(dir, "start-over")
	}
	b, err := readProfileFile(u.file)
	if errors.Is(err, fs.ErrNotExist) {
		err = u.fresh()
		return u, err
	}
	if err == nil {
		err = json.Unmarshal(b, &u.st)
	}
	if err == nil && (u.st.Hotspot == "" || network.CheckPassword(u.st.Password) != nil) {
		err = errors.New("it has no hotspot")
	}
	if err != nil { // one cut off as it was written: better set up again than out of reach
		slog.Warn("setup.json isn't read, so this computer is set up again", "err", err)
		err = u.fresh()
	}
	return u, err
}

// fresh begins with nothing set up, and a hotspot and password of its own.
func (u *setup) fresh() error {
	name := identity.This.Name
	if suffix := network.Suffix(); suffix != "" {
		name += " " + suffix
	}
	return u.save(setupState{Hotspot: name, Password: newHotspotPassword()})
}

// newHotspotPassword is twelve letters and digits in groups of four, none of
// which reads as another: 59 bits that can be read aloud and typed on a phone.
func newHotspotPassword() string {
	const letters = "23456789abcdefghjkmnpqrstuvwxyz"
	b := make([]byte, 0, 14)
	for len(b) < 14 {
		if len(b) == 4 || len(b) == 9 {
			b = append(b, '-')
		}
		var one [1]byte
		_, _ = rand.Read(one[:])
		if int(one[0]) < len(letters)*8 { // so that each is as likely
			b = append(b, letters[int(one[0])%len(letters)])
		}
	}
	return string(b)
}

func (u *setup) save(st setupState) error {
	b, err := json.Marshal(st) //nolint:gosec // for setup.json, which the person's account alone reads
	if err != nil {
		return err
	}
	if err := writeAtomic(u.file, b); err != nil {
		return err
	}
	u.mu.Lock()
	u.st = st
	u.mu.Unlock()
	return nil
}

func (u *setup) state() setupState {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.st
}

// screenConnected says whether a screen is connected to the computer.
func screenConnected() bool {
	files, _ := filepath.Glob("/sys/class/drm/card*-*/status")
	return slices.ContainsFunc(files, func(file string) bool {
		b, err := os.ReadFile(file) //nolint:gosec // the kernel's own file
		return err == nil && strings.TrimSpace(string(b)) == "connected"
	})
}

// ------------------------------------------------------- the network ---

// run keeps the computer reachable until ctx ends: on the network the person
// chose, or else on its own hotspot.
func (u *setup) run(ctx context.Context) {
	if u.over != "" {
		if _, err := os.Stat(u.over); err == nil {
			u.startOver(ctx)
		}
	}
	tick := time.NewTicker(u.times.look)
	defer tick.Stop()
	for ctx.Err() == nil {
		u.look(ctx)
		select {
		case <-ctx.Done():
		case f := <-u.asked:
			u.apply(ctx, f)
		case <-tick.C:
		}
	}
}

// startOver forgets the network, the password, and every device and AI chat,
// at the word of someone who had the card in their hand: the computer may
// have another owner now. Its apps stay.
func (u *setup) startOver(ctx context.Context) {
	if err := errors.Join(u.net.Forget(ctx), u.net.Unshare(ctx), u.fresh(), u.s.remote.forgetAll()); err != nil {
		slog.Warn("starting over", "err", err)
		return
	}
	if err := os.Remove(u.over); err != nil {
		slog.Warn("starting over", "err", err)
	}
}

// look sees what the computer is on, and opens or closes its hotspot.
func (u *setup) look(ctx context.Context) {
	now, err := u.net.Status(ctx)
	if err != nil {
		slog.Warn("the network isn't known", "err", err)
		return
	}
	u.mu.Lock()
	u.now = now
	st, open, lost, retried, used := u.st, u.open, u.lost, u.retried, u.used
	on := now.Wifi != "" || now.Cable
	if on {
		u.lost = time.Time{}
	} else if lost.IsZero() {
		u.lost = time.Now()
		lost = u.lost
	}
	u.mu.Unlock()
	switch {
	case !st.Done:
		if now.Radio && (open == nil || !now.Hotspot) {
			u.openSetup(ctx)
		}
	case st.Alone:
		if now.Radio && !now.Hotspot {
			u.share(ctx, network.Hotspot{Name: st.Hotspot, Password: st.Password})
		}
	case on:
		if now.Hotspot { // the network came back by itself
			u.unshare(ctx)
		}
	case now.Hotspot:
		if st.Wifi != "" && time.Since(retried) >= u.times.again && time.Since(used) >= u.times.idle {
			u.unshare(ctx)
			if err := u.net.Rejoin(ctx); err != nil && ctx.Err() == nil {
				slog.Info("the network isn't back", "err", err)
				u.reopen(ctx, st)
			}
		}
	case now.Radio && time.Since(lost) >= u.times.lost:
		u.reopen(ctx, st)
	}
	u.relay(ctx, st, on)
}

// reopen opens the hotspot of a computer that lost its network, for changing
// the Wi-Fi. Its password is the one the person has.
func (u *setup) reopen(ctx context.Context, st setupState) {
	u.scan(ctx)
	u.share(ctx, network.Hotspot{Name: st.Hotspot, Password: st.Password})
	u.mu.Lock()
	u.retried = time.Now()
	u.mu.Unlock()
}

// openSetup opens the hotspot for setting up. With a screen, its password is
// shown there. Without one there is nowhere to read it, so it is open.
func (u *setup) openSetup(ctx context.Context) {
	u.scan(ctx)
	st := u.state()
	h := network.Hotspot{Name: st.Hotspot, Setup: true}
	if u.screen() {
		h.Password = st.Password
	}
	u.share(ctx, h)
}

// scan keeps what is near, looked for before the hotspot opens: the radio
// can't do both.
func (u *setup) scan(ctx context.Context) {
	near, err := u.net.Scan(ctx)
	if err != nil {
		slog.Warn("the networks in reach aren't known", "err", err)
		return
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	u.near = near
}

func (u *setup) share(ctx context.Context, h network.Hotspot) {
	if err := u.net.Share(ctx, h); err != nil {
		if ctx.Err() == nil {
			slog.Warn("the hotspot didn't open, and is tried again", "err", err)
		}
		u.unshare(ctx)
		return
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	u.open = &h
	u.now.Hotspot = true
}

func (u *setup) unshare(ctx context.Context) {
	if err := u.net.Unshare(ctx); err != nil && ctx.Err() == nil {
		slog.Warn("the hotspot didn't close", "err", err)
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	u.open = nil
	u.now.Hotspot = false
}

// apply does what the person chose, once the answer has reached their phone.
// What can't be done leaves everything as it was, and the page says why.
func (u *setup) apply(ctx context.Context, f setupForm) {
	select {
	case <-ctx.Done():
		return
	case <-time.After(u.times.answer):
	}
	if f.Country != "" {
		if err := u.local(ctx, f.Country, f.Zone, f.Language); err != nil {
			slog.Warn("the country, time zone and language aren't set", "err", err)
		}
	}
	if f.Alone {
		u.tell(ctx, f.Now)
	}
	st := u.state()
	st.Wifi, st.Alone = f.Wifi, f.Alone
	if !st.Done { // from then on it is the switch in the settings
		st.Chats = f.Chats
	}
	if f.Password != "" {
		st.Password = f.Password
	}
	var err error
	var open *network.Hotspot // the hotspot left open, which a QR code joins
	switch {
	case f.Wifi != "":
		err = u.net.Join(ctx, u.home(f))
	case f.Alone:
		h := network.Hotspot{Name: st.Hotspot, Password: st.Password}
		if err = u.net.Share(ctx, h); err == nil {
			open = &h
			err = u.net.Forget(ctx)
		}
	default: // the cable alone
		err = errors.Join(u.net.Unshare(ctx), u.net.Forget(ctx))
	}
	if err == nil {
		if e := u.s.remote.turnDirect(); e != nil {
			slog.Warn("devices on this network don't reach this computer", "err", e)
		}
		st.Done = true
		err = u.save(st)
		// The person may well pull the plug now, to move it.
		if e := settle(u.file); e != nil {
			slog.Warn("setup.json", "err", e)
		}
	}
	u.mu.Lock()
	u.joining, u.problem, u.tried, u.open = "", "", "", open
	if err != nil {
		u.tried = f.Wifi
		switch {
		case errors.Is(err, network.ErrPassword):
			u.problem = "password"
		case errors.Is(err, network.ErrNotFound):
			u.problem = "unseen"
		default:
			u.problem = "failed"
		}
	}
	u.lost, u.retried = time.Now(), time.Now()
	before := u.st
	u.mu.Unlock()
	if err != nil {
		slog.Warn("the network wasn't joined", "err", err)
		if before.Done {
			u.reopen(ctx, before)
		}
		// One not set up yet opens its hotspot as it looks next.
	}
}

// settle puts file on the disk, and with it what the network's own files got
// before it: the card's file system writes in the order things were done.
func settle(file string) error {
	f, err := os.OpenFile(file, os.O_RDWR, 0) //nolint:gosec // setup.json
	if err != nil {
		return err
	}
	return errors.Join(f.Sync(), f.Close())
}

// tell gives a computer that is on its own hotspot alone the time, from the
// device of a person who may set it up or manage it. Any other asks the
// internet.
func (u *setup) tell(ctx context.Context, now int64) {
	if err := u.clock(ctx, now); err != nil {
		slog.Warn("the clock isn't set", "err", err)
	}
}

// home is the network in f, with what was seen of it.
func (u *setup) home(f setupForm) network.Home {
	u.mu.Lock()
	defer u.mu.Unlock()
	h := network.Home{Name: f.Wifi, Password: f.Key}
	if i := slices.IndexFunc(u.near, func(n network.Wifi) bool { return n.Name == f.Wifi }); i >= 0 {
		h.Security = u.near[i].Security
		return h
	}
	h.Hidden = true
	if f.Key != "" {
		h.Security = network.WPA2
	}
	return h
}

// relay turns the relay on for a person who wants AI chats to reach the
// computer, as soon as there is a way out.
func (u *setup) relay(ctx context.Context, st setupState, on bool) {
	if !st.Done || !st.Chats || !on || time.Since(u.chats) < u.times.chats {
		return
	}
	u.chats = time.Now()
	_, err := u.s.remote.setRelay(ctx, true, "")
	if err != nil {
		slog.Info("the hub isn't reached yet, and is tried again", "err", err)
		return
	}
	st.Chats = false // from here on it is the switch in the settings
	if err := u.save(st); err != nil {
		slog.Warn("setup.json", "err", err)
	}
}

// ---------------------------------------------------------- the page ---

// setupView is what the setup page shows.
type setupView struct {
	Step    string         `json:"step"` // setup, wifi (its network is gone), claim (no device manages it yet) or done
	Key     []byte         `json:"key"`  // what the page seals to
	Near    []network.Wifi `json:"near"`
	Wifi    string         `json:"wifi,omitempty"` // the network it joins
	Alone   bool           `json:"alone,omitempty"`
	Hotspot string         `json:"hotspot"`
	Radio   bool           `json:"radio"`
	Cable   bool           `json:"cable"`
	Chats   bool           `json:"chats"` // AI chats can be let in here
	Joining string         `json:"joining,omitempty"`
	Problem string         `json:"problem,omitempty"`
	Tried   string         `json:"tried,omitempty"`
	Address string         `json:"address"` // its name on the network
	// The country of the page's time zone, and every country there is to choose from.
	Country   string   `json:"country,omitempty"`
	Countries []string `json:"countries"`
	// For the person alone: on the computer's own screen, and a device that manages it.
	Password string `json:"password,omitempty"`
	JoinCode string `json:"joinCode,omitempty"` // what a QR code that joins the hotspot says
}

func (u *setup) view(zone string) setupView {
	st := u.state()
	step := "done"
	switch {
	case !st.Done:
		step = "setup"
	case !u.managed():
		step = "claim"
	}
	countries, of := systemZones()
	u.mu.Lock()
	defer u.mu.Unlock()
	v := setupView{Step: step, Key: u.key.public(), Near: u.near, Wifi: st.Wifi, Alone: st.Alone, Hotspot: st.Hotspot,
		Radio: u.now.Radio, Cable: u.now.Cable, Chats: u.s.enroll != nil, Joining: u.joining, Problem: u.problem, Tried: u.tried,
		Address: localLabel() + ".local", Country: of[zone], Countries: append([]string{}, countries...)}
	if v.Near == nil {
		v.Near = []network.Wifi{}
	}
	return v
}

// out says whether the computer has a way to the internet: on its own
// hotspot alone, only by cable.
func (u *setup) out() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return !u.st.Alone || u.now.Cable
}

// managed says whether a device manages the computer.
func (u *setup) managed() bool { return u.s.remote.managed(u.out()) }

// overHotspot is the hotspot r came over, or nil.
func (u *setup) overHotspot(r *http.Request) *network.Hotspot {
	local, _ := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	if a, ok := local.(*net.TCPAddr); !ok || a.IP.String() != network.Address {
		return nil
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.open
}

// cut says whether r came over the hotspot of a computer whose network is
// gone: that person has its password, and may change the Wi-Fi.
func (u *setup) cut(r *http.Request) bool {
	st := u.state()
	return st.Done && !st.Alone && u.overHotspot(r) != nil
}

// setupHandler serves the setup page to anyone who reaches this computer.
func (u *setup) setupHandler() http.Handler {
	page, _ := fs.Sub(pageFiles, "page") // "page" is a folder of pageFiles
	files := http.FileServer(http.FS(page))
	assets := servePage("/shell/", files)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /setup/state", func(w http.ResponseWriter, r *http.Request) {
		v := u.view(r.URL.Query().Get("zone"))
		if u.cut(r) {
			v.Step = "wifi"
		}
		writeJSON(w, 200, v)
	})
	mux.HandleFunc("POST /setup", func(w http.ResponseWriter, r *http.Request) {
		var f setupForm
		if st := u.state(); st.Done && !u.cut(r) {
			writeJSON(w, http.StatusConflict, map[string]any{"error": "this computer is set up"})
			return
		}
		if _, ok := u.unseal(w, r, "", &f); ok {
			u.take(w, f)
		}
	})
	mux.HandleFunc("POST /setup/claim", u.claim)
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if homeFile(r.URL.Path) && r.URL.Path != "/" {
			assets.ServeHTTP(w, r)
			return
		}
		// Any other address is the page itself: a phone that looks for the
		// internet on the hotspot is shown it.
		w.Header().Set("Cache-Control", "no-store")
		web.OwnFiles(w.Header())
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		// The page is embedded in the program.
		// nosemgrep: go.lang.security.audit.xss.no-direct-write-to-responsewriter.no-direct-write-to-responsewriter
		_, _ = w.Write(namedPages["setup.html"])
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		web.NoSniff(w.Header())
		web.NoReferrer(w.Header())
		u.mu.Lock()
		u.used = time.Now()
		u.mu.Unlock()
		// On the hotspot for setting up every name leads here. Otherwise this
		// computer answers to its own, so no other site can pose as it.
		h := u.overHotspot(r)
		if (h == nil || !h.Setup) && !ownHost(r.Host) || !web.OriginIsOrAbsent(r, "http://"+r.Host) {
			http.Error(w, "not this computer's name", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// ownHost says whether host is this computer: one of its addresses, or its
// name with or without .local, as many routers know it.
func ownHost(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.ToLower(strings.Trim(host, "[]"))
	if name := localLabel(); host == name || host == name+".local" {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && (ip.IsLoopback() || slices.Contains(ownAddresses(), ip.Unmap()))
}

// setupRoutes are the setup's for the person: on the computer's own screen,
// and on a device that manages it.
func (u *setup) setupRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /shell/setup", u.s.personal(func(w http.ResponseWriter, r *http.Request) {
		v := u.view(r.URL.Query().Get("zone"))
		v.Password = u.state().Password
		u.mu.Lock()
		open := u.open
		u.mu.Unlock()
		if open != nil {
			v.JoinCode = wifiCode(open.Name, open.Password)
		}
		writeJSON(w, 200, v)
	}))
	mux.HandleFunc("PUT /shell/setup", u.s.personal(func(w http.ResponseWriter, r *http.Request) {
		var f setupForm
		if readObject(w, r, setupBytes, &f) {
			u.take(w, f)
		}
	}))
}

// wifiCode is what a phone's camera joins a network with.
func wifiCode(name, password string) string {
	escape := strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, ":", `\:`, `"`, `\"`).Replace
	if password == "" {
		return "WIFI:T:nopass;S:" + escape(name) + ";;"
	}
	return "WIFI:T:WPA;S:" + escape(name) + ";P:" + escape(password) + ";;"
}

// take checks what the person chose, and leaves it to run.
func (u *setup) take(w http.ResponseWriter, f setupForm) {
	if err := u.check(f); err != nil {
		writeJSON(w, 400, map[string]any{"error": err.Error()})
		return
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.joining != "" {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "it is joining a network already"})
		return
	}
	select {
	case u.asked <- f:
	default:
		writeJSON(w, http.StatusConflict, map[string]any{"error": "it is joining a network already"})
		return
	}
	u.joining = f.Wifi
	if f.Wifi == "" {
		u.joining = u.st.Hotspot
	}
	u.problem, u.tried = "", ""
	w.WriteHeader(http.StatusAccepted)
}

func (u *setup) check(f setupForm) error {
	st := u.state()
	u.mu.Lock()
	cable, radio := u.now.Cable, u.now.Radio
	u.mu.Unlock()
	switch {
	case f.Wifi != "" && f.Alone:
		return errors.New("a network to join, or its own hotspot alone")
	case f.Wifi == "" && !f.Alone && !cable:
		return errors.New("choose a network, or its own hotspot alone")
	case (f.Wifi != "" || f.Alone) && !radio:
		return network.ErrNoWifi
	case !st.Done && f.Password == "":
		return errors.New("its own hotspot needs a password")
	}
	if f.Password != "" {
		if err := network.CheckPassword(f.Password); err != nil {
			return err
		}
		if strings.TrimSpace(f.Password) != f.Password {
			return errors.New("the computer's password has no spaces at its ends")
		}
	}
	if f.Wifi != "" {
		if err := u.home(f).Check(); err != nil {
			return err
		}
	}
	if f.Country == "" && st.Done {
		return nil
	}
	return checkPlace(f.Country, f.Zone, f.Language)
}

// ---------------------------------------------------------- sealing ---

// sealed is a message between the setup page and this computer, on a network
// anyone near may listen to.
type sealed struct {
	From []byte `json:"from,omitempty"` // the page's own key, and what it sends to the computer's ML-KEM one
	Box  []byte `json:"box"`
}

// setupKey is what the page seals to: a P-256 key and an ML-KEM-768 one, so
// who recorded a message has to break both.
type setupKey struct {
	point *ecdh.PrivateKey
	kem   *mlkem.DecapsulationKey768
}

func newSetupKey() (*setupKey, error) {
	point, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	kem, err := mlkem.GenerateKey768()
	return &setupKey{point, kem}, err
}

func (k *setupKey) public() []byte {
	return slices.Concat(k.point.PublicKey().Bytes(), k.kem.EncapsulationKey().Bytes())
}

// shared is the secret of both keys, with from, what the page sent to them.
func (k *setupKey) shared(from []byte) ([]byte, error) {
	const point = 65
	if len(from) != point+mlkem.CiphertextSize768 {
		return nil, errors.New("not sent to this key")
	}
	theirs, err := ecdh.P256().NewPublicKey(from[:point])
	if err != nil {
		return nil, err
	}
	first, err := k.point.ECDH(theirs)
	if err != nil {
		return nil, err
	}
	second, err := k.kem.Decapsulate(from[point:])
	return append(first, second...), err
}

// unseal opens what the page sent into dst. secret is what both must know, and
// what was sealed with one opens once. The key for the answer comes back.
func (u *setup) unseal(w http.ResponseWriter, r *http.Request, secret string, dst any) (reply cipher.AEAD, ok bool) {
	var in sealed
	if !readObject(w, r, 3*setupBytes, &in) {
		return nil, false
	}
	plain, reply, err := openPassword(u.key, in, secret)
	if err == nil && secret != "" {
		// Who recorded it doesn't know the password by sending it again.
		sum := sha256.Sum256(in.From)
		u.mu.Lock()
		if u.opened[sum] {
			err = errors.New("it was opened before")
		}
		u.opened[sum] = true
		u.mu.Unlock()
	}
	if err != nil {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "that password doesn't work"})
		return nil, false
	}
	if jsonutil.DecodeObject(plain, dst) != nil {
		writeJSON(w, 400, map[string]any{"error": "expected one JSON object"})
		return nil, false
	}
	return reply, true
}

// openPassword is openSealed with secret without the spaces at its ends, as
// the page sends it, leaving off those a phone's keyboard may add; or with
// secret as it is. A password set before may have them.
func openPassword(key *setupKey, in sealed, secret string) ([]byte, cipher.AEAD, error) {
	if trimmed := strings.TrimSpace(secret); trimmed != secret && trimmed != "" {
		if plain, reply, err := openSealed(key, in, trimmed); err == nil {
			return plain, reply, nil
		}
	}
	return openSealed(key, in, secret)
}

func openSealed(key *setupKey, in sealed, secret string) ([]byte, cipher.AEAD, error) {
	shared, err := key.shared(in.From)
	if err != nil {
		return nil, nil, err
	}
	salt := sha256.Sum256(slices.Concat(in.From, key.public()))
	if secret != "" {
		stretched, err := pbkdf2.Key(sha256.New, secret, salt[:], setupRounds, 32)
		if err != nil {
			return nil, nil, err
		}
		shared = append(shared, stretched...)
	}
	aead := func(way string) (cipher.AEAD, error) {
		k, err := hkdf.Key(sha256.New, shared, salt[:], setupLabel+" "+way, 32)
		if err != nil {
			return nil, err
		}
		block, err := aes.NewCipher(k)
		if err != nil {
			return nil, err
		}
		return cipher.NewGCM(block)
	}
	theirs, err := aead("to the computer")
	if err != nil {
		return nil, nil, err
	}
	ours, err := aead("to the page")
	if err != nil {
		return nil, nil, err
	}
	if len(in.Box) < theirs.NonceSize() {
		return nil, nil, errors.New("nothing in it")
	}
	plain, err := theirs.Open(nil, in.Box[:theirs.NonceSize()], in.Box[theirs.NonceSize():], nil)
	return plain, ours, err
}

// claim gives the first device that is to manage this computer its way in, for
// the hotspot's password, which the person has. It is asked for while no device
// manages the computer.
func (u *setup) claim(w http.ResponseWriter, r *http.Request) {
	st, now := u.state(), time.Now()
	if !st.Done || u.managed() {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "a device manages this computer already"})
		return
	}
	from, _, _ := net.SplitHostPort(r.RemoteAddr)
	u.mu.Lock()
	u.wrong = slices.DeleteFunc(u.wrong, func(g guess) bool { return now.Sub(g.at) > time.Minute })
	own := 0
	for _, g := range u.wrong {
		if g.from == from {
			own++
		}
	}
	many := own >= setupGuesses || len(u.wrong) >= setupAllGuesses
	if !many {
		u.wrong = append(u.wrong, guess{from, now}) // taken back when it is right
	}
	u.mu.Unlock()
	if many {
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "too many wrong passwords, wait a minute"})
		return
	}
	var in struct {
		Now int64 `json:"now"`
	}
	reply, ok := u.unseal(w, r, st.Password, &in)
	if !ok {
		return
	}
	if st.Alone {
		u.tell(r.Context(), in.Now)
	}
	u.mu.Lock()
	u.wrong = slices.DeleteFunc(u.wrong, func(g guess) bool { return g.from == from })
	u.mu.Unlock()
	links, status, err := u.s.remote.pairing(scope{All: true, Edit: true, manage: true})
	if err != nil {
		writeJSON(w, status, map[string]any{"error": err.Error()})
		return
	}
	// The hub's link is first, and is for a computer that is at the hub.
	link := links.Links[0]
	if i := slices.IndexFunc(links.Links, func(l pairLink) bool { return l.Way == "direct" }); i > 0 && (!u.out() || !u.s.remote.atHub()) {
		link = links.Links[i]
	}
	out := struct {
		Link string `json:"link"`
		Root []byte `json:"root,omitempty"` // a certificate to install first, for a link on this network
	}{Link: link.Link}
	if link.Way == "direct" {
		out.Root = links.DirectCert
	}
	b, err := json.Marshal(out)
	if err != nil {
		writeJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	nonce := make([]byte, reply.NonceSize())
	_, _ = rand.Read(nonce)
	writeJSON(w, 200, sealed{Box: reply.Seal(nonce, nonce, b, nil)})
}

// serveSetup serves the setup page at address until ctx ends.
func (u *setup) serveSetup(ctx context.Context, address string) (*http.Server, error) {
	ln, err := reach.Listen(ctx, address, setupConnections, directPeer)
	if err != nil {
		return nil, fmt.Errorf("the setup page: %w", err)
	}
	hs := reach.Server(u.setupHandler())
	go func() {
		if err := hs.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Warn("the setup page", "err", err)
		}
	}()
	return hs, nil
}
