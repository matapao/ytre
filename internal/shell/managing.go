package shell

// A device that manages the computer. One that runs the shell and nothing
// else may have no screen, so the first device that shows it has the
// computer's password (setup.go) stands in for it, for as long as it is used:
// it adds and removes apps, answers what waits for the person, pairs devices
// and AI chats, and changes the settings. Its home still starts no turn and no
// program, and adds no connector.

import (
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// managing matches the person's routes that a device which manages the
// computer is given, beside those of any device.
var managing = func() *http.ServeMux {
	mux := http.NewServeMux()
	for _, route := range []string{
		"GET /shell/setup", "PUT /shell/setup", "PUT /shell/name",
		"GET /shell/catalogue", "GET /shell/updates", "GET /shell/activity",
		"POST /shell/offers", "GET /shell/offers/{id}", "POST /shell/offers/{id}", "DELETE /shell/offers/{id}",
		"DELETE /shell/apps/{id}", "GET /shell/apps/{id}/package",
		"GET /boxes", "GET /boxes/{id}", "POST /boxes/{id}/approve", "POST /boxes/{id}/reject", "POST /boxes/{id}/always", "GET /shell/held/{id}/changes",
		"GET /rules", "DELETE /rules/{id}", "GET /shell/choices", "GET /shell/apps/{id}/choices", "PUT /shell/apps/{id}/choices",
		"GET /shell/remote", "GET /shell/remote/events", "PUT /shell/remote", "POST /shell/remote/code",
		"PUT /shell/remote/devices/{d}", "DELETE /shell/remote/devices/{d}", "POST /shell/remote/devices/{d}/approve",
		"POST /shell/remote/assistants", "DELETE /shell/remote/assistants/{a}",
		"POST /shell/remote/assistants/{a}/approve", "POST /shell/remote/assistants/{a}/apps",
		"POST /shell/remote/assistants/connect", "DELETE /shell/remote/assistants/connect",
	} {
		mux.HandleFunc(route, http.NotFound)
	}
	return mux
}()

// managed says whether method and the cleaned path p are one of managing's.
func managed(method, p string) bool {
	_, pattern := managing.Handler(&http.Request{Method: method, URL: &url.URL{Path: p}})
	return pattern != "" && method != http.MethodHead
}

// managed says whether a device manages this computer: one that has a way in
// now. out is whether the computer has a way to a hub.
func (rm *remote) managed(out bool) bool {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	for _, d := range rm.devices {
		if d.Manage && !gone(d) && (d.Direct && rm.direct || !d.Direct && !rm.off && out) {
			return true
		}
	}
	return false
}

// renew gives a device that manages this computer its home's cookie again,
// once a day, as it is a device for as long as it is used (ends). An app's
// own address gets that cookie too, but not where it has a name of its own.
func (rm *remote) renew(w http.ResponseWriter, r *http.Request, d *Device, via deviceRoute) {
	c, err := r.Cookie(via.cookie(deviceHome))
	if err != nil || !d.Manage {
		return
	}
	rm.mu.Lock()
	kept := rm.devices[d.ID]
	due := kept != nil && time.Since(kept.renewed[d.from]) >= 24*time.Hour
	if due {
		if kept.renewed == nil {
			kept.renewed = map[string]time.Time{}
		}
		kept.renewed[d.from] = wallNow()
	}
	rm.mu.Unlock()
	if id, secret, ok := strings.Cut(c.Value, "."); ok && due {
		via.issueCookie(w, deviceHome, id, secret)
	}
}

// forgetAll forgets every device and every AI chat.
func (rm *remote) forgetAll() error {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	rm.closeLocked(func(*Device) bool { return true })
	rm.cleanup = slices.AppendSeq(rm.cleanup, maps.Keys(rm.devices))
	clear(rm.devices)
	clear(rm.assistants)
	clear(rm.aiServers)
	clear(rm.clients)
	err := rm.saveLocked()
	if err != nil {
		rm.revokedLocked()
	}
	return err
}

// turnDirect lets devices on this computer's network reach it, if they don't.
func (rm *remote) turnDirect() error {
	rm.switching.Lock()
	defer rm.switching.Unlock()
	rm.mu.Lock()
	on := rm.direct
	rm.mu.Unlock()
	if on {
		return nil
	}
	return rm.setDirect(true)
}

// atHub is atHubLocked, for a caller without the lock.
func (rm *remote) atHub() bool {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	return rm.atHubLocked()
}
