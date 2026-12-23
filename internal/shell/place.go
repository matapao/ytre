package shell

// Where the computer is and which language its person reads, for one that runs
// the shell and nothing else. They are in a file the computer's own units
// read: the radio is given the country, whose rules it follows, and the
// screen's browser the language, the keyboard and the time zone.

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/matapao/ytre/internal/network"
)

// placeUnit is the system's own unit, started as the file changes.
const placeUnit = "ytre-place.service"

var countryCode = regexp.MustCompile(`^[A-Z]{2}$`)

// zones are the countries of the computer's time zones (zone.tab): each
// country's code, and the country of each zone.
func zones(file string) (countries []string, of map[string]string) {
	of = map[string]string{}
	b, err := os.ReadFile(file) //nolint:gosec // the system's own list
	if err != nil {
		return nil, of
	}
	for line := range strings.Lines(string(b)) {
		f := strings.Split(strings.TrimSpace(line), "\t")
		if len(f) < 3 || !countryCode.MatchString(f[0]) {
			continue
		}
		of[f[2]] = f[0]
		countries = append(countries, f[0])
	}
	slices.Sort(countries)
	return slices.Compact(countries), of
}

// systemZones are those of the computer itself, read once.
var systemZones = sync.OnceValues(func() ([]string, map[string]string) { return zones("/usr/share/zoneinfo/zone.tab") })

// keyboards are the countries whose keyboard is named after them, and types
// what a password and an address are made of.
const keyboards = " AT BE BR CH CZ DE DK EE ES FI FR GB HR HU IE IS IT LT LV NL NO PL PT RO SE SI SK TR "

// checkPlace says what is wrong with a country, time zone and language.
func checkPlace(country, zone, language string) error {
	if !countryCode.MatchString(country) || language != "nb" && language != "en" {
		return errors.New("choose a country and a language")
	}
	if _, err := time.LoadLocation(zone); err != nil || zone == "" || zone == "Local" {
		return errors.New("no such time zone")
	}
	return nil
}

// localise keeps where the computer is, and has its units take it.
func localise(ctx context.Context, country, zone, language string) error {
	if err := checkPlace(country, zone, language); err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	keyboard := "us"
	if strings.Contains(keyboards, " "+country+" ") {
		keyboard = strings.ToLower(country)
	}
	file := filepath.Join(home, ".config", "ytre-host.env")
	b := []byte("COUNTRY=" + country + "\nTZ=" + zone + "\nSCREEN_LANGUAGE=" + language + "\nXKB_DEFAULT_LAYOUT=" + keyboard + "\n")
	if before, err := os.ReadFile(file); err == nil && bytes.Equal(before, b) { //nolint:gosec // this computer's own file
		return nil
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	if err := writeAtomic(file, b); err != nil {
		return err
	}
	return network.Systemctl(ctx, "restart", placeUnit)
}

// setClock gives the computer the time now, in seconds since 1970, if its own
// clock is behind it.
func setClock(ctx context.Context, now int64) error {
	if at := time.Unix(now, 0); !at.After(time.Now()) || at.Year() >= 2100 {
		return nil
	}
	return network.Systemctl(ctx, "start", "ytre-clock@"+strconv.FormatInt(now, 10)+".service")
}
