// Package network joins this computer to a Wi-Fi network, or makes one of its
// own, through NetworkManager. It is for a computer that runs the shell and
// nothing else, such as a Raspberry Pi started from its card.
package network

import (
	"bytes"
	"context"
	"crypto/pbkdf2"
	"crypto/sha1" //nolint:gosec // WPA2 derives its key with it
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Address is this computer's address on its own hotspot, always the same.
const Address = "10.42.0.1"

// The connections as NetworkManager lists them. The hotspot is never saved:
// the shell makes it again each time it is needed. The firewall is the system's
// own unit for setting up: while it is on, those on the hotspot reach the
// setup page alone, and every name leads there.
const (
	homeName    = "ytre-wifi"
	tryName     = "ytre-wifi-new"
	hotspotName = "ytre-hotspot"
	firewall    = "ytre-fence.service"
)

// tries is how often a network that isn't seen is looked for. Just after the
// hotspot, the radio hasn't looked around as a client yet.
const tries = 3

// Why a network wasn't joined.
var (
	ErrPassword = errors.New("the password is wrong")
	ErrNotFound = errors.New("the network isn't in reach")
	ErrNoWifi   = errors.New("there is no Wi-Fi in this computer")
	ErrFailed   = errors.New("the network couldn't be joined")
)

// Security is what a Wi-Fi network asks for.
type Security string

// Open asks for nothing. WPA3 networks that take nothing older are apart,
// because their password has to be kept as it is typed.
const (
	Open Security = ""
	WPA2 Security = "wpa2"
	WPA3 Security = "wpa3"
)

// Wifi is a network in reach.
type Wifi struct {
	Name     string   `json:"name"`
	Signal   int      `json:"signal"` // 0 to 100
	Security Security `json:"security,omitempty"`
}

// Home is the network to join.
type Home struct {
	Name     string   `json:"name"`
	Password string   `json:"password,omitempty"`
	Security Security `json:"security,omitempty"`
	Hidden   bool     `json:"hidden,omitempty"` // it doesn't tell its name
}

// Check says what is wrong with h, before anything is changed.
func (h Home) Check() error {
	if h.Name == "" || len(h.Name) > 32 || !utf8.ValidString(h.Name) || strings.ContainsFunc(h.Name, control) {
		return errors.New("a Wi-Fi network's name is 1 to 32 bytes")
	}
	switch h.Security {
	case Open:
		if h.Password != "" {
			return errors.New("an open network has no password")
		}
		return nil
	case WPA2, WPA3:
		return CheckPassword(h.Password)
	}
	return errors.New("no such security")
}

// CheckPassword says whether password can be a Wi-Fi network's.
func CheckPassword(password string) error {
	if len(password) < 8 || len(password) > 63 || strings.ContainsFunc(password, func(r rune) bool { return r < ' ' || r > '~' }) {
		return errors.New("a Wi-Fi password is 8 to 63 letters, digits and signs")
	}
	return nil
}

func control(r rune) bool { return r < ' ' || r == 0x7f }

// Status is what this computer is on now.
type Status struct {
	Wifi    string // the Wi-Fi network it is on, or "" for none
	Hotspot bool   // its own is on
	Cable   bool   // it is on a network by cable
	Radio   bool   // it has Wi-Fi
}

// Manager is this computer's network.
type Manager struct {
	// run starts a program with args and gives it stdin. A password is only
	// ever in stdin, which no other program on the computer reads.
	run func(ctx context.Context, stdin, program string, args ...string) (string, error)
}

// New is the network NetworkManager runs here.
func New() *Manager { return &Manager{run: run} }

func (m *Manager) nmcli(ctx context.Context, args ...string) (string, error) {
	return m.run(ctx, "", "nmcli", args...)
}

func run(ctx context.Context, stdin, program string, args ...string) (string, error) {
	// The program is nmcli or systemctl, never one a request names, and no shell reads the arguments.
	// nosemgrep: go.lang.security.audit.dangerous-exec-command.dangerous-exec-command
	cmd := exec.CommandContext(ctx, program, args...) //nolint:gosec // nmcli or systemctl, the arguments apart
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "LC_ALL=C.UTF-8"}
	cmd.Stdin = strings.NewReader(stdin)
	var out, problem bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &problem
	cmd.WaitDelay = 5 * time.Second
	if err := cmd.Run(); err != nil {
		if stdin != "" { // what it says may repeat what it was given
			return "", fmt.Errorf("%s: %w", program, err)
		}
		return "", fmt.Errorf("%s: %w: %s", program, err, strings.TrimSpace(problem.String()))
	}
	return out.String(), nil
}

// Systemctl asks systemd here to do what args say, as the network's own
// changes do: a plain environment, and what it says when it fails.
func Systemctl(ctx context.Context, args ...string) error {
	_, err := run(ctx, "", "systemctl", args...)
	return err
}

// fields takes a line of nmcli's terse output apart.
func fields(line string) []string {
	out, b := []string{}, strings.Builder{}
	for i := 0; i < len(line); i++ {
		switch c := line[i]; {
		case c == '\\' && i+1 < len(line):
			i++
			b.WriteByte(line[i])
		case c == ':':
			out = append(out, b.String())
			b.Reset()
		default:
			b.WriteByte(c)
		}
	}
	return append(out, b.String())
}

func lines(out string, want int) [][]string {
	var rows [][]string
	for line := range strings.Lines(out) {
		if f := fields(strings.TrimRight(line, "\n")); len(f) == want {
			rows = append(rows, f)
		}
	}
	return rows
}

// device is the first Wi-Fi device, and what each device is on.
func (m *Manager) device(ctx context.Context) (string, Status, error) {
	out, err := m.nmcli(ctx, "-t", "-f", "DEVICE,TYPE,STATE,CONNECTION", "device", "status")
	if err != nil {
		return "", Status{}, err
	}
	var wifi string
	var st Status
	for _, f := range lines(out, 4) {
		on := strings.HasPrefix(f[2], "connected")
		switch f[1] {
		case "ethernet":
			st.Cable = st.Cable || on
		case "wifi":
			if wifi != "" {
				continue
			}
			wifi, st.Radio = f[0], true
			if on {
				st.Hotspot, st.Wifi = f[3] == hotspotName, f[3]
			}
		}
	}
	if st.Hotspot {
		st.Wifi = ""
	}
	return wifi, st, nil
}

// Suffix tells this computer's networks from another's: the end of the Wi-Fi's
// own address, which stays the same. It is "" without Wi-Fi.
func Suffix() string {
	files, _ := filepath.Glob("/sys/class/ieee80211/*/macaddress")
	for _, file := range files {
		b, err := os.ReadFile(file) //nolint:gosec // the kernel's own file
		if digits := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(string(b)), ":", "")); err == nil && len(digits) == 12 {
			return digits[8:]
		}
	}
	return ""
}

// Status says what this computer is on now. The network's own name is asked
// for only while it is on one.
func (m *Manager) Status(ctx context.Context) (Status, error) {
	_, st, err := m.device(ctx)
	if err != nil || st.Wifi == "" {
		return st, err
	}
	if out, err := m.nmcli(ctx, "-g", "802-11-wireless.ssid", "connection", "show", st.Wifi); err == nil {
		st.Wifi = strings.Join(fields(strings.TrimRight(out, "\n")), ":")
	}
	return st, nil
}

// Scan looks for networks, the strongest first. It leaves out those that need
// more than a password, and those with protection so old that it is none. Of
// those with one name it has the strongest, and an open one only when no other
// has a password: anyone near can give theirs a name.
func (m *Manager) Scan(ctx context.Context) ([]Wifi, error) {
	dev, _, err := m.device(ctx)
	if err != nil {
		return nil, err
	}
	if dev == "" {
		return nil, ErrNoWifi
	}
	if _, err := m.nmcli(ctx, "radio", "wifi", "on"); err != nil {
		return nil, err
	}
	out, err := m.look(ctx, dev, "yes")
	if err != nil { // asked again too soon: what was seen last will do
		if out, err = m.look(ctx, dev, "no"); err != nil {
			return nil, err
		}
	}
	best := map[string]Wifi{}
	for _, f := range lines(out, 3) {
		sec, ok := securityOf(f[2])
		if !ok || (Home{Name: f[0]}).Check() != nil {
			continue
		}
		signal, _ := strconv.Atoi(f[1])
		had, seen := best[f[0]]
		open, was := sec == Open, had.Security == Open
		if !seen || was && !open || was == open && signal > had.Signal {
			best[f[0]] = Wifi{Name: f[0], Signal: signal, Security: sec}
		}
	}
	found := make([]Wifi, 0, len(best))
	for _, n := range best {
		found = append(found, n)
	}
	slices.SortFunc(found, func(a, b Wifi) int {
		if a.Signal != b.Signal {
			return b.Signal - a.Signal
		}
		return strings.Compare(a.Name, b.Name)
	})
	return found[:min(len(found), 40)], nil
}

func (m *Manager) look(ctx context.Context, dev, again string) (string, error) {
	return m.nmcli(ctx, "-t", "-f", "SSID,SIGNAL,SECURITY", "device", "wifi", "list", "ifname", dev, "--rescan", again)
}

func securityOf(words string) (Security, bool) {
	has := func(w string) bool { return slices.Contains(strings.Fields(words), w) }
	switch {
	case has("802.1X") || has("WEP"):
		return "", false
	case has("WPA1") || has("WPA2"):
		return WPA2, true
	case has("WPA3"):
		return WPA3, true
	case words == "" || words == "--":
		return Open, true
	}
	return "", false
}

// key is a WPA2 network's key from its password: what is kept in place of it.
func key(name, password string) (string, error) {
	k, err := pbkdf2.Key(sha1.New, password, []byte(name), 4096, 32)
	return hex.EncodeToString(k), err
}

// protect gives a connection its security, and the password or its key.
func (m *Manager) protect(ctx context.Context, conn, name, password string, sec Security) error {
	if sec == Open {
		return nil
	}
	settings := "set 802-11-wireless-security.key-mgmt sae\nset 802-11-wireless-security.psk " + password + "\n"
	if sec == WPA2 {
		k, err := key(name, password)
		if err != nil {
			return err
		}
		// Without protected management frames there is no WPA3. On a network
		// that takes both, a Raspberry Pi may settle on WPA3 and then get no
		// traffic, and older phones can't join a hotspot that has them.
		settings = "set 802-11-wireless-security.key-mgmt wpa-psk\nset 802-11-wireless-security.pmf disable\n" +
			"set 802-11-wireless-security.psk " + k + "\n"
	}
	_, err := m.run(ctx, settings+"save temporary\nquit\n",
		"nmcli", "connection", "edit", conn)
	return err
}

// forget removes each connection of a name, but not the one kept.
func (m *Manager) forget(ctx context.Context, name, kept string) error {
	out, err := m.nmcli(ctx, "-t", "-f", "UUID,NAME", "connection", "show")
	if err != nil {
		return err
	}
	for _, f := range lines(out, 2) {
		if f[1] == name && f[0] != kept {
			if _, err := m.nmcli(ctx, "connection", "delete", "uuid", f[0]); err != nil {
				return err
			}
		}
	}
	return nil
}

// Join joins h, in place of the network it had, and joins it again at each
// start. One that can't be joined changes nothing that is saved.
func (m *Manager) Join(ctx context.Context, h Home) error {
	if err := h.Check(); err != nil {
		return err
	}
	dev, _, err := m.device(ctx)
	if err != nil {
		return err
	}
	if dev == "" {
		return ErrNoWifi
	}
	if err := m.forget(ctx, tryName, ""); err != nil {
		return err
	}
	add := []string{"connection", "add", "save", "no", "type", "wifi", "con-name", tryName, "ifname", dev, "ssid", h.Name, "autoconnect", "no"}
	if h.Hidden {
		add = append(add, "802-11-wireless.hidden", "yes")
	}
	if _, err := m.nmcli(ctx, add...); err != nil {
		return err
	}
	done := false
	defer func() {
		if !done {
			_ = m.forget(context.WithoutCancel(ctx), tryName, "")
		}
	}()
	if err := m.protect(ctx, tryName, h.Name, h.Password, h.Security); err != nil {
		return err
	}
	if err := m.Unshare(ctx); err != nil { // the radio does one or the other
		return err
	}
	for n := 1; ; n++ {
		err := m.up(ctx, tryName)
		if err == nil {
			break
		}
		if n == tries || !errors.Is(err, ErrNotFound) {
			return err
		}
		_, _ = m.look(ctx, dev, "yes")
	}
	id, err := m.nmcli(ctx, "-g", "connection.uuid", "connection", "show", tryName)
	if err != nil {
		return err
	}
	id = strings.TrimSpace(id)
	// Saved now, under its name, before the one it replaces goes.
	if _, err := m.nmcli(ctx, "connection", "modify", "uuid", id, "connection.id", homeName,
		"connection.autoconnect", "yes", "connection.autoconnect-retries", "0"); err != nil {
		return err
	}
	done = true
	return m.forget(ctx, homeName, id)
}

// Rejoin joins the network Join kept.
func (m *Manager) Rejoin(ctx context.Context) error {
	if err := m.Unshare(ctx); err != nil {
		return err
	}
	return m.up(ctx, homeName)
}

// Forget takes away the network Join kept.
func (m *Manager) Forget(ctx context.Context) error { return m.forget(ctx, homeName, "") }

func (m *Manager) up(ctx context.Context, conn string) error {
	_, err := m.nmcli(ctx, "--wait", "45", "connection", "up", "id", conn)
	switch {
	case err == nil:
		return nil
	case strings.Contains(err.Error(), "Secrets were required"), strings.Contains(err.Error(), "secrets were required"):
		return ErrPassword
	case strings.Contains(err.Error(), "could not be found"):
		return ErrNotFound
	}
	return fmt.Errorf("%w: %w", ErrFailed, err)
}

// Unshare takes this computer's own network away: the network before its
// firewall, so that no one on it is let further as it closes.
func (m *Manager) Unshare(ctx context.Context) error {
	if err := m.forget(ctx, hotspotName, ""); err != nil {
		return err
	}
	_, err := m.run(ctx, "", "systemctl", "stop", firewall)
	return err
}

// Hotspot is a network of this computer's own.
type Hotspot struct {
	Name     string
	Password string // "" for an open one
	// Setup: it leads to the setup page and no further. Any other shares the
	// network of a cable.
	Setup bool
}

// Share makes h, in place of the Wi-Fi this computer is on.
func (m *Manager) Share(ctx context.Context, h Hotspot) error {
	sec := WPA2
	if h.Password == "" {
		sec = Open
	}
	if err := (Home{Name: h.Name, Password: h.Password, Security: sec}).Check(); err != nil {
		return err
	}
	if sec == Open && !h.Setup {
		return errors.New("only the hotspot for setting up may be open")
	}
	dev, _, err := m.device(ctx)
	if err != nil {
		return err
	}
	if dev == "" {
		return ErrNoWifi
	}
	if _, err := m.nmcli(ctx, "radio", "wifi", "on"); err != nil {
		return err
	}
	if err := m.Unshare(ctx); err != nil {
		return err
	}
	if h.Setup {
		if _, err := m.run(ctx, "", "systemctl", "start", firewall); err != nil {
			return err
		}
	}
	if _, err := m.nmcli(ctx, "connection", "add", "save", "no", "type", "wifi", "con-name", hotspotName, "ifname", dev, "ssid", h.Name,
		"autoconnect", "no", "802-11-wireless.mode", "ap", "802-11-wireless.band", "bg",
		"ipv4.method", "shared", "ipv4.addresses", Address+"/24", "ipv6.method", "disabled"); err != nil {
		return err
	}
	if err := m.protect(ctx, hotspotName, h.Name, h.Password, sec); err != nil {
		return err
	}
	return m.up(ctx, hotspotName)
}
