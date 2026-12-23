package shell

// Letting a device in as it scans an app's own code. The person chooses, for
// each app, that a device directly on their network need not be paired first:
// the link the app's page on this computer offers (reachable.go) then carries
// an invitation, good for minutes, and the device that opens it reaches that
// one app for a day. No app can turn it on, and through the hub every device
// is still paired.
//
// Such a device has nothing of this computer's, so no certificate either: the
// app has a second door for it, on HTTP and a port of its own. What passes
// there can be read and changed by others on the network, so it gives them
// no more than they could have by scanning: a device let in there is known
// there alone, and one that is paired never is.

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	welcomeParam = "webapps.welcome"
	welcomeTurn  = 5 * time.Minute // a new invitation as often; the one before still works
	welcomeLife  = 24 * time.Hour
	welcomeMost  = 32 // devices let in to one app at a time

	plainDoor = ":http" // after an app's name: its door for them, among the direct ports
)

// plainLocked says whether app has its plain door open: it lets devices in, or
// has some it let in.
func (rm *remote) plainLocked(app string) bool {
	if !rm.directTLS {
		return false // everything is on HTTP already
	}
	if rm.welcome[app] != "" {
		return true
	}
	for _, d := range rm.devices {
		if d.Plain && d.reaches(app) && !gone(d) {
			return true
		}
	}
	return false
}

// invitation is the one key gives at now, for back turns ago.
func invitation(key string, now time.Time, back int64) string {
	turn := now.Unix()/int64(welcomeTurn/time.Second) - back
	m := hmac.New(sha256.New, []byte(key))
	_ = binary.Write(m, binary.BigEndian, turn)
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil)[:16])
}

// invited says whether got is an invitation of key's that still works.
func invited(key, got string, now time.Time) bool {
	return key != "" && (hmac.Equal([]byte(got), []byte(invitation(key, now, 0))) ||
		hmac.Equal([]byte(got), []byte(invitation(key, now, 1))))
}

// setWelcome turns it on or off for app. On again, earlier invitations are
// void. Off, the devices already let in stay until their day ends or the
// person forgets them.
func (rm *remote) setWelcome(app, installation string, on bool) (int, error) {
	// On one side of any replacement of the app, as a pairing code is.
	revMu.RLock()
	defer revMu.RUnlock()
	if _, ok := rm.s.verifiedApp(app); !ok {
		return http.StatusNotFound, errors.New("no such app")
	}
	if metaOf(rm.s.data, app).Installation != installation {
		return http.StatusConflict, errors.New("the app has been replaced")
	}
	rm.mu.Lock()
	defer rm.mu.Unlock()
	if on == (rm.welcome[app] != "") {
		return http.StatusNoContent, nil
	}
	if on {
		rm.welcome[app] = randID() + randID()
	} else {
		delete(rm.welcome, app)
	}
	if err := rm.saveLocked(); err != nil {
		delete(rm.welcome, app)
		rm.revokedLocked()
		return http.StatusInternalServerError, err
	}
	return http.StatusNoContent, nil
}

// letIn makes the device that opened app's page with an invitation one that
// reaches app, and nothing else. False: it is to be paired, as any other.
func (rm *remote) letIn(w http.ResponseWriter, r *http.Request, app string, via deviceRoute) bool {
	got := r.URL.Query().Get(welcomeParam)
	mode := r.Header.Get("Sec-Fetch-Mode") // a browser that opens the page, not a page that fetches it
	if got == "" || !via.plain || r.Method != http.MethodGet || mode != "" && mode != "navigate" ||
		r.Header.Get("Authorization") != "" || r.Header.Get("Upgrade") != "" {
		return false
	}
	id, secret := randID(), randID()+randID()
	rm.mu.Lock()
	defer rm.mu.Unlock()
	if rm.persistFailed || !rm.appHereLocked(app, via) || !invited(rm.welcome[app], got, time.Now()) || !rm.roomLocked(app) {
		return false
	}
	rm.devices[id] = &Device{
		ID: id, Revision: 1, Label: rm.visitorLocked(pageWords(r).visitor), Apps: []string{app},
		Keys: map[string]string{app: hashOf(secret)}, Added: time.Now(), Approved: true, Direct: true, Welcomed: true, Plain: true,
	}
	if err := rm.saveLocked(); err != nil {
		delete(rm.devices, id)
		slog.Warn("remote devices", "err", err)
		return false
	}
	via.issueCookie(w, app, id, secret)
	return true
}

// roomLocked makes room for one more device let in to app, in place of the
// oldest that isn't connected. False: every one is.
func (rm *remote) roomLocked(app string) bool {
	n, oldest, on := 0, (*Device)(nil), rm.connectedLocked()
	for _, d := range rm.devices {
		if !d.Welcomed || !d.reaches(app) || gone(d) {
			continue
		}
		n++
		if !on[d.ID] && (oldest == nil || d.Added.Before(oldest.Added)) {
			oldest = d
		}
	}
	if n < welcomeMost {
		return true
	}
	if oldest == nil {
		return false
	}
	delete(rm.devices, oldest.ID)
	rm.cleanup = append(rm.cleanup, oldest.ID)
	return true
}

// visitorLocked is words with the first number that names no device yet.
func (rm *remote) visitorLocked(words string) string {
	taken := map[string]bool{}
	for _, d := range rm.devices {
		taken[d.Label] = true
	}
	for n := 1; ; n++ {
		if label := strings.ReplaceAll(words, "{n}", strconv.Itoa(n)); !taken[label] {
			return label
		}
	}
}

// welcomeRoute is the person's switch for one app.
func (s *shell) welcomeRoute(w http.ResponseWriter, r *http.Request) {
	var body struct {
		On           *bool  `json:"on"`
		Installation string `json:"installation"`
	}
	if !readObject(w, r, 1<<10, &body) {
		return
	}
	if body.On == nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "expected on to be true or false"})
		return
	}
	if status, err := s.remote.setWelcome(r.PathValue("app"), body.Installation, *body.On); err != nil {
		writeJSON(w, status, map[string]any{"error": err.Error()})
		return
	}
	s.remote.switching.Lock()
	s.remote.syncDirect() // off, its plain door closes, unless some let in are left
	s.remote.switching.Unlock()
	w.WriteHeader(http.StatusNoContent)
}
