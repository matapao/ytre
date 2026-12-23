package network

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// fake stands in for NetworkManager: one Wi-Fi device and one by cable, the
// connections added to it, and the passwords that open the networks near it.
type fake struct {
	t          *testing.T
	near       map[string]string // name -> its key or password, "" for an open one
	conns      []map[string]string
	on         string // the uuid of the connection the Wi-Fi device is on
	calls      []string
	stdin      []string
	n          int
	noWifi     bool
	firewalled bool // those on the hotspot reach the setup page alone
	unseen     int  // how many times a network isn't seen, though it is there
}

func (f *fake) find(by, value string) map[string]string {
	for _, c := range f.conns {
		if c[by] == value {
			return c
		}
	}
	return nil
}

func (f *fake) run(_ context.Context, stdin, program string, args ...string) (string, error) {
	f.calls, f.stdin = append(f.calls, strings.Join(args, " ")), append(f.stdin, stdin)
	after := func(key string) string {
		if i := slices.Index(args, key); i >= 0 && i+1 < len(args) {
			return args[i+1]
		}
		return ""
	}
	if program == "systemctl" {
		if args[0] == "stop" && f.find("id", hotspotName) != nil {
			f.t.Error("the firewall went before the hotspot")
		}
		f.firewalled = args[0] == "start"
		return "", nil
	}
	switch joined := strings.Join(args, " "); {
	case strings.HasSuffix(joined, "device status"):
		out := "lo:loopback:connected (externally):lo\neth0:ethernet:unavailable:\n"
		if f.noWifi {
			return out, nil
		}
		if c := f.find("uuid", f.on); f.on != "" && c != nil {
			return "wlan0:wifi:connected:" + c["id"] + "\n" + out, nil
		}
		return "wlan0:wifi:disconnected:\n" + out, nil
	case strings.Contains(joined, "device wifi list"):
		// Someone near has given an open network the name Home, twice.
		return "Home:95:\nHome:40:WPA2\nHome:80:WPA2 WPA3\nHome:90:\nCaf\\:e \\\\ 1:30:\nNew:20:WPA3\nWork:90:WPA2 802.1X\nOld:70:WEP\n:60:WPA2\n", nil
	case joined == "radio wifi on":
		return "", nil
	case joined == "-t -f UUID,NAME connection show":
		var b strings.Builder
		for _, c := range f.conns {
			fmt.Fprintf(&b, "%s:%s\n", c["uuid"], c["id"])
		}
		return b.String(), nil
	case strings.HasPrefix(joined, "connection add"):
		f.n++
		f.conns = append(f.conns, map[string]string{"uuid": fmt.Sprint("u", f.n), "id": after("con-name"), "ssid": after("ssid"),
			"saved": map[bool]string{true: "no", false: "yes"}[after("save") == "no"], "mode": after("802-11-wireless.mode")})
		return "", nil
	case strings.HasPrefix(joined, "connection edit"):
		c := f.find("id", args[2])
		for line := range strings.Lines(stdin) {
			if strings.HasPrefix(line, "save") && line != "save temporary\n" {
				c["saved"] = "yes"
			}
			for _, setting := range []string{"psk", "pmf"} {
				if _, value, ok := strings.Cut(strings.TrimRight(line, "\n"), "."+setting+" "); ok {
					c[setting] = value
				}
			}
		}
		return "", nil
	case strings.HasPrefix(joined, "connection delete uuid"):
		f.conns = slices.DeleteFunc(f.conns, func(c map[string]string) bool { return c["uuid"] == args[3] })
		return "", nil
	case strings.HasPrefix(joined, "connection modify uuid"):
		c := f.find("uuid", args[3])
		c["id"], c["saved"] = after("connection.id"), "yes"
		return "", nil
	case strings.Contains(joined, "connection up id"):
		c := f.find("id", args[len(args)-1])
		if c == nil {
			return "", errors.New("Error: unknown connection")
		}
		if c["mode"] != "ap" {
			if f.firewalled {
				f.t.Error("joined a network behind the hotspot's firewall")
			}
			if c["id"] != homeName && c["saved"] != "no" {
				f.t.Error("saved a network before it worked")
			}
			want, near := f.near[c["ssid"]]
			if f.unseen > 0 {
				f.unseen--
				near = false
			}
			switch {
			case !near:
				return "", errors.New("Error: Connection activation failed: The Wi-Fi network could not be found")
			case want != c["psk"]:
				return "", errors.New("Error: Connection activation failed: Secrets were required, but not provided")
			}
		}
		f.on = c["uuid"]
		return "", nil
	case strings.HasPrefix(joined, "-g connection.uuid"):
		return f.find("id", args[len(args)-1])["uuid"] + "\n", nil
	case strings.HasPrefix(joined, "-g 802-11-wireless.ssid"):
		return strings.NewReplacer(`\`, `\\`, ":", `\:`).Replace(f.find("id", args[len(args)-1])["ssid"]) + "\n", nil
	}
	f.t.Fatalf("nmcli %q", args)
	return "", nil
}

func fakeManager(t *testing.T) (*Manager, *fake) {
	t.Helper()
	k, err := key("Home", "the password")
	if err != nil {
		t.Fatal(err)
	}
	f := &fake{t: t, near: map[string]string{"Home": k, "Caf:e \\ 1": "", "New": "as it is typed"}}
	return &Manager{run: f.run}, f
}

func TestKey(t *testing.T) {
	// The first test vector of IEEE 802.11i, annex H.4.
	got, err := key("IEEE", "password")
	if want := "f42c6fc52df0ebef9ebb4b90b38a5f902e83fe1b135a70e23aed762e9710a12e"; err != nil || got != want {
		t.Fatalf("%s, %v, want %s", got, err, want)
	}
}

func TestScan(t *testing.T) {
	m, _ := fakeManager(t)
	got, err := m.Scan(t.Context())
	want := []Wifi{{"Home", 80, WPA2}, {"Caf:e \\ 1", 30, Open}, {"New", 20, WPA3}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("%v, %v, want %v", got, err, want)
	}
	m.run = (&fake{t: t, noWifi: true}).run
	if _, err := m.Scan(t.Context()); !errors.Is(err, ErrNoWifi) {
		t.Fatalf("without Wi-Fi: %v", err)
	}
}

const typed = "as it is typed" // a network's password

func TestJoin(t *testing.T) {
	ctx := t.Context()
	m, f := fakeManager(t)
	for _, bad := range []Home{{}, {Name: strings.Repeat("x", 33)}, {Name: "a\nb"}, {Name: "Home", Security: WPA2, Password: "short"},
		{Name: "Home", Security: WPA3, Password: typed + "\nsave persistent"}, {Name: "Home", Password: typed}, {Name: "Home", Security: "wep"}} {
		if m.Join(ctx, bad) == nil {
			t.Errorf("joined %+v", bad)
		}
	}
	if len(f.calls) != 0 {
		t.Fatalf("asked for what can't be: %q", f.calls)
	}
	if err := m.Join(ctx, Home{Name: "Home", Password: "the password", Security: WPA2}); err != nil {
		t.Fatal(err)
	}
	if st, err := m.Status(ctx); err != nil || st != (Status{Wifi: "Home", Radio: true}) {
		t.Fatalf("%+v, %v", st, err)
	}
	if f.conns[0]["pmf"] != "disable" {
		t.Error("a network that takes WPA2 and WPA3 may be joined with WPA3")
	}
	// One that can't be joined leaves the one before as it was.
	for _, c := range []struct {
		home Home
		want error
	}{
		{Home{Name: "Home", Password: "another one", Security: WPA2}, ErrPassword},
		{Home{Name: "Gone", Password: "the password", Security: WPA2}, ErrNotFound},
	} {
		if err := m.Join(ctx, c.home); !errors.Is(err, c.want) {
			t.Errorf("%+v: %v, want %v", c.home, err, c.want)
		}
		if len(f.conns) != 1 || f.conns[0]["id"] != homeName || f.conns[0]["saved"] != "yes" || f.conns[0]["ssid"] != "Home" {
			t.Fatalf("after %v: %v", c.want, f.conns)
		}
	}
	if err := m.Rejoin(ctx); err != nil {
		t.Fatal(err)
	}
	// Just after the hotspot, the radio may not have seen it yet.
	f.unseen = tries - 1
	if err := m.Join(ctx, Home{Name: "Home", Password: "the password", Security: WPA2}); err != nil {
		t.Fatalf("not looked for again: %v", err)
	}
	// Another takes its place.
	if err := m.Join(ctx, Home{Name: "New", Password: typed, Security: WPA3}); err != nil {
		t.Fatal(err)
	}
	if len(f.conns) != 1 || f.conns[0]["ssid"] != "New" || f.conns[0]["saved"] != "yes" {
		t.Fatalf("%v", f.conns)
	}
	if err := m.Join(ctx, Home{Name: "Caf:e \\ 1", Hidden: true}); err != nil {
		t.Fatal(err)
	}
	if st, err := m.Status(ctx); err != nil || st.Wifi != "Caf:e \\ 1" {
		t.Fatalf("%+v, %v", st, err)
	}
	if err := m.Forget(ctx); err != nil || len(f.conns) != 0 {
		t.Fatalf("%v, %v", f.conns, err)
	}
}

func TestShare(t *testing.T) {
	ctx := t.Context()
	m, f := fakeManager(t)
	for range 2 { // again takes the place of the first
		if err := m.Share(ctx, Hotspot{Name: "WebApps", Password: "for the hotspot"}); err != nil {
			t.Fatal(err)
		}
	}
	if st, err := m.Status(ctx); err != nil || st != (Status{Hotspot: true, Radio: true}) {
		t.Fatalf("%+v, %v", st, err)
	}
	if len(f.conns) != 1 || f.conns[0]["saved"] != "no" || len(f.conns[0]["psk"]) != 64 {
		t.Fatalf("%v", f.conns)
	}
	if f.firewalled {
		t.Fatal("a hotspot with a password is firewalled")
	}
	if err := m.Share(ctx, Hotspot{Name: "WebApps", Setup: true}); err != nil || f.conns[0]["psk"] != "" || !f.firewalled {
		t.Fatalf("open: %v, firewalled %v, %v", f.conns, f.firewalled, err)
	}
	if err := m.Join(ctx, Home{Name: "Home", Password: "the password", Security: WPA2}); err != nil || len(f.conns) != 1 {
		t.Fatalf("from the hotspot: %v, %v", f.conns, err)
	}
	if err := m.Share(ctx, Hotspot{Name: "WebApps", Setup: true}); err != nil {
		t.Fatal(err)
	}
	if err := m.Rejoin(ctx); err != nil || f.firewalled || len(f.conns) != 1 {
		t.Fatalf("back from the hotspot: %v, firewalled %v, %v", f.conns, f.firewalled, err)
	}
	if err := m.Forget(ctx); err != nil {
		t.Fatal(err)
	}
	if err := m.Unshare(ctx); err != nil || len(f.conns) != 0 || f.firewalled {
		t.Fatalf("%v, firewalled %v, %v", f.conns, f.firewalled, err)
	}
	for _, bad := range []Hotspot{{Name: "WebApps", Password: "short"}, {Name: "WebApps"}, {Password: "for the hotspot"}} {
		if m.Share(ctx, bad) == nil {
			t.Errorf("shared %+v", bad)
		}
	}
}

// A password is never an argument: those are read by any program here.
func TestPasswordsAreNotArguments(t *testing.T) {
	ctx := t.Context()
	m, f := fakeManager(t)
	_ = m.Join(ctx, Home{Name: "New", Password: typed, Security: WPA3})
	_ = m.Join(ctx, Home{Name: "Home", Password: "the password", Security: WPA2})
	_ = m.Share(ctx, Hotspot{Name: "WebApps", Password: "for the hotspot"})
	calls := strings.Join(f.calls, "\n")
	for _, secret := range []string{"as it is typed", "the password", "for the hotspot", f.near["Home"]} {
		if strings.Contains(calls, secret) {
			t.Errorf("%q is in the arguments", secret)
		}
	}
	if strings.Contains(strings.Join(f.stdin, "\n"), "the password") {
		t.Error("a WPA2 password is kept, where its key would do")
	}
}
