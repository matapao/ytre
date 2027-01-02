package shell

// A device's home on that device's home screen. On some systems what is added
// there has storage of its own, with nothing of the browser's, so it would
// have to pair anew. It starts instead with a code that only this device's
// home is given, and gets keys of its own with it: the same device, by one
// more way in. It reaches what the device reaches, and ends with it.

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"strings"

	"github.com/matapao/ytre/internal/web"
)

// Where a key in Device.Keys is from, before its address: the browser the
// device paired with (nothing), or its home screen. The key of one added there
// is new until it has opened the home, so that an answer lost on the way
// leaves its code good.
const (
	homeScreen    = "home-screen:"
	homeScreenNew = "home-screen-new:"
)

const startLen = 26 // 130 bits: the code of a home screen is good for as long as the device is one, until it is used

// startCode is what d's home starts with from its home screen. It is made from
// what the shell has already, so none is kept: the same each time it is asked
// for, and another once one added has opened its home.
func (rm *remote) startCode(d *Device) string {
	m := hmac.New(sha256.New, []byte(rm.s.token))
	m.Write([]byte(homeScreen + d.ID + ":" + d.Keys[homeScreen+deviceHome]))
	return codeOf(m.Sum(nil)[:startLen])
}

// startsLocked is the device that code starts from its home screen, the way
// via came; nil if none.
func (rm *remote) startsLocked(code string, via deviceRoute) *Device {
	if len(code) != startLen {
		return nil
	}
	for _, d := range rm.devices {
		if d.Approved && !gone(d) && d.Direct == via.direct && (d.GuestView == "" || via.secure()) &&
			subtle.ConstantTimeCompare([]byte(code), []byte(rm.startCode(d))) == 1 {
			return d
		}
	}
	return nil
}

// keyed says whether hash is the device's at key's address, and where from.
func (d *Device) keyed(key, hash string) (from string, ok bool) {
	for _, from := range []string{"", homeScreen, homeScreenNew} {
		if want := d.Keys[from+key]; want != "" && subtle.ConstantTimeCompare([]byte(hash), []byte(want)) == 1 {
			return from, true
		}
	}
	return "", false
}

// dropKeys ends the device's keys of the apps which says.
func (d *Device) dropKeys(which func(app string) bool) {
	maps.DeleteFunc(d.Keys, func(k, _ string) bool {
		app := strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(k, homeScreenNew), homeScreen), scanPrefix)
		return app != deviceHome && which(app)
	})
}

// arrived ends the code that a page on the home screen came with, and the keys
// of one added before it. The caller saves the state.
func (d *Device) arrived() {
	key := d.Keys[homeScreenNew+deviceHome]
	if key == "" {
		return
	}
	maps.DeleteFunc(d.Keys, func(k, _ string) bool {
		return strings.HasPrefix(k, homeScreen) || strings.HasPrefix(k, homeScreenNew)
	})
	d.Keys[homeScreen+deviceHome] = key
}

// startManifest is the page's manifest with a start address of d's own. A page
// asks for it only where its home screen has storage of its own (ui/shell.ts).
func (rm *remote) startManifest(w http.ResponseWriter, d *Device, via deviceRoute) {
	var manifest map[string]any
	if err := json.Unmarshal(namedPages["manifest.json"], &manifest); err != nil {
		slog.Error("the page's manifest", "err", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	rm.mu.Lock()
	kept := rm.devices[d.ID]
	if kept == nil {
		rm.mu.Unlock()
		w.WriteHeader(http.StatusNotFound)
		return
	}
	code := rm.startCode(kept)
	if via.proof != "" {
		manifest["start_url"] = rm.wrapped.fragment(rm.conn, url.Values{"c": {code}})
	} else {
		manifest["start_url"] = "/?" + url.Values{web.Start: {code}}.Encode()
	}
	rm.mu.Unlock()
	manifest["id"] = "/" // the same app whatever it starts with
	web.SameOriginOnly(w.Header())
	writeJSON(w, http.StatusOK, manifest)
}
