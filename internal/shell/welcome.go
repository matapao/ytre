package shell

// Letting a device in as it scans an app's own code. The person chooses, for
// each app, that a device need not be paired first: the link the app's page on
// this computer offers (reachable.go) then carries an invitation, good for
// minutes, and the device that opens it reaches that app for a day, but has no
// part in its tasks (toldVisitor). No app can turn it on: its page can only
// have the shell's page ask the person (ui/joining.ts). On this computer's
// network the device comes over HTTP, with nothing to trust first (scan.go,
// letIn). Through the hub it comes as a paired one does, encrypted all the way
// with a key its browser makes (letInWrapped).

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"log/slog"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	welcomeParam = "webapps.welcome"
	welcomeTurn  = 5 * time.Minute // a new invitation as often; the one before still works
	welcomeLife  = 24 * time.Hour
	welcomeMost  = 32 // devices let in to one app at a time
)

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

// hubInvitation is the invitation as a code of the letters and length the page
// host takes. Of another purpose, so neither tells the other.
func hubInvitation(key string, now time.Time, back int64) string {
	m := hmac.New(sha256.New, []byte(key))
	m.Write([]byte("hub:" + invitation(key, now, back)))
	return codeOf(m.Sum(nil)[:startLen])
}

// welcomesLocked is the app that code, sent through the hub, lets a device in to.
func (rm *remote) welcomesLocked(code string, now time.Time) string {
	if len(code) != startLen {
		return ""
	}
	for app, key := range rm.welcome {
		for back := range int64(2) {
			if hmac.Equal([]byte(code), []byte(hubInvitation(key, now, back))) {
				return app
			}
		}
	}
	return ""
}

// letInWrapped lets the device whose key via proved in to the app code
// invites to. One that reaches the app already stays as it is, and one let in
// to another app reaches both, for a day from now. A device the person paired
// gets no app by scanning: which it reaches is theirs to say.
func (rm *remote) letInWrapped(code, visitor string, via deviceRoute) bool {
	if via.proof == "" {
		return false
	}
	rm.mu.Lock()
	defer rm.mu.Unlock()
	app := rm.welcomesLocked(code, time.Now())
	if app == "" || rm.persistFailed || rm.off || rm.conf.Wrap == "" || via.origin != "https://"+rm.names[deviceHome] || rm.names[app] == "" {
		return false
	}
	known := rm.homeProofLocked(via.proof)
	if known != nil && !known.Welcomed {
		return known.Approved && known.GuestView == "" && known.reaches(app)
	}
	if (known == nil || !known.reaches(app)) && !rm.roomLocked(app) {
		return false
	}
	var d *Device
	if known != nil {
		d = rm.devices[known.ID] // nil when it made room itself
	}
	if d == nil {
		d = &Device{ID: randID(), Label: rm.visitorLocked(visitor), Keys: map[string]string{deviceHome: via.proof}, Approved: true, Welcomed: true}
	}
	old := rm.devices[d.ID]
	next := d.snapshot()
	next.Keys = d.Keys
	next.Revision++
	next.Added = wallNow()
	if !next.reaches(app) {
		next.Apps = append(slices.Clone(next.Apps), app)
	}
	rm.devices[d.ID] = next
	if err := rm.saveLocked(); err != nil {
		if old == nil {
			delete(rm.devices, d.ID)
		} else {
			rm.devices[d.ID] = old
		}
		slog.Warn("remote devices", "err", err)
		return false
	}
	return true
}

// setWelcome turns it on or off for app. On again, earlier invitations are
// void. Off, those on this network have no way in any more and go. One that
// came through the hub stays until its day ends or the person forgets it.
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
		rm.closeLocked(func(d *Device) bool { return d.scanned() && d.reaches(app) })
		for id, d := range rm.devices {
			if d.scanned() && d.reaches(app) {
				delete(rm.devices, id)
				rm.cleanup = append(rm.cleanup, id)
			}
		}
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
	if got == "" || !via.scanned || r.Method != http.MethodGet || mode != "" && mode != "navigate" ||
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
		Keys: map[string]string{via.at(app): hashOf(secret)}, Added: wallNow(), Approved: true, Direct: true, Welcomed: true,
		Seal: scanSeal(rm.welcome[app], got),
	}
	if err := rm.saveLocked(); err != nil {
		delete(rm.devices, id)
		slog.Warn("remote devices", "err", err)
		return false
	}
	via.issueCookie(w, via.at(app), id, secret)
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

// toldVisitor answers what the app's page on a device let in as it scanned
// asks of the app's tasks and of what waits for an answer. Nobody said who
// holds the device, so it starts no task, sees none, decides nothing and calls
// no service. What it reads is empty, for the page to work without them.
func toldVisitor(w http.ResponseWriter, r *http.Request) bool {
	p := path.Clean("/" + r.URL.Path)
	calls := strings.HasPrefix(p, "/shell/connections/") && strings.HasSuffix(p, "/call")
	if !calls && !slices.ContainsFunc([]string{"/shell/work", "/shell/turns", "/shell/held", "/boxes"}, func(of string) bool {
		return p == of || strings.HasPrefix(p, of+"/")
	}) {
		return false
	}
	reads := r.Method == http.MethodGet || r.Method == http.MethodHead
	switch {
	case !reads:
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "this device was let in as it scanned: pair it to use the app's tasks"})
	case p == "/shell/work":
		writeJSON(w, http.StatusOK, map[string]any{"available": false})
	case p == "/shell/turns" && !r.URL.Query().Has("turn"):
		writeJSON(w, http.StatusOK, map[string]any{"turns": []any{}})
	case p == "/boxes":
		writeJSON(w, http.StatusOK, []any{})
	default:
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "no such item"})
	}
	return true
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
	s.remote.syncDirect()
	s.remote.switching.Unlock()
	w.WriteHeader(http.StatusNoContent)
}
