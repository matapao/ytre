package shell

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/matapao/indre/x/reach"
	"github.com/matapao/ytre/internal/gates"
	"github.com/matapao/ytre/internal/identity"
	"github.com/matapao/ytre/internal/web"
)

// Launchers prove possession of this profile's token. The open page
// (openpage.go) and approved local browsers get one-use tickets without a
// token in a URL.
type launches struct {
	mu      sync.Mutex
	tickets map[string]time.Time // a one-use ticket, until when it holds
	pending []browserPair
	page    string     // the open page's secret
	then    url.Values // what the open page's next opening opens on
}

// The caller holds mu, expires old tickets and checks capacity first.
func (l *launches) issue(now time.Time) string {
	if l.tickets == nil {
		l.tickets = make(map[string]time.Time)
	}
	ticket := randID() + randID()
	l.tickets[ticket] = now.Add(time.Minute)
	return ticket
}

func (l *launches) expire(now time.Time) {
	for k, until := range l.tickets {
		if !until.After(now) {
			delete(l.tickets, k)
		}
	}
}

func localAddr(addr string) bool {
	host, port, err := net.SplitHostPort(addr)
	n, errPort := strconv.ParseUint(port, 10, 16)
	sub, local := gates.LocalName(host)
	return err == nil && errPort == nil && n != 0 && net.JoinHostPort(host, port) == addr && local && sub == ""
}

func launchMAC(token, data, kind, nonce string) string {
	// Separate profiles even if an administrator supplied the same token.
	profile, err := filepath.Abs(data)
	if err != nil {
		return ""
	}
	profile, err = filepath.EvalSymlinks(profile)
	if err != nil {
		return ""
	}
	h := hmac.New(sha256.New, []byte(token))
	h.Write([]byte("launch:" + profile + "\x00" + kind + ":" + nonce))
	return hex.EncodeToString(h.Sum(nil))
}

func (s *shell) launch(w http.ResponseWriter, r *http.Request) {
	if !gates.LocalOnly(w, r) {
		return
	}
	app, ok := s.origin(r)
	if !ok || app != "" || !strings.EqualFold(r.Host, s.addr) || !web.OriginIsOrAbsent(r, "http://"+r.Host) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	s.launches.mu.Lock()
	defer s.launches.mu.Unlock()
	now := time.Now()
	s.launches.expire(now)
	nonce := r.Header.Get("X-WebApps-Nonce")
	if nonce != "" {
		proof := launchMAC(s.token, s.data, "request", nonce)
		if proof == "" || len(nonce) > 128 || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-WebApps-Proof")), []byte(proof)) != 1 || len(s.launches.tickets) >= 64 {
			http.NotFound(w, r)
			return
		}
		if s.handsOver(r) {
			// The launcher starts its own program once this one has let the profile go.
			writeJSON(w, http.StatusConflict, map[string]string{"handover": launchMAC(s.token, s.data, "handover", nonce)})
			_ = http.NewResponseController(w).Flush()
			s.stepDown()
			return
		}
		if opens := r.Header.Values("X-WebApps-Open"); opens != nil {
			then, err := openingOf(opens)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			s.launches.then = then
			if err := s.writeOpenPageLocked(); err != nil {
				http.Error(w, "the open page isn't written", http.StatusInternalServerError)
				return
			}
			if len(then) > 0 {
				slog.Info("the open page's next opening", "on", strings.Join(slices.Sorted(maps.Keys(then)), ","))
			}
		}
		writeJSON(w, 200, map[string]string{"proof": launchMAC(s.token, s.data, "response", nonce)})
		return
	}
	ticket, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	page := ok && s.launches.page != "" && subtle.ConstantTimeCompare([]byte(ticket), []byte(s.launches.page)) == 1
	if !page && (!ok || !s.launches.tickets[ticket].After(now)) {
		http.Error(w, "expired browser ticket", http.StatusUnauthorized)
		return
	}
	if page {
		// Spent: the next opening reads a new one, and opens on what it is given.
		s.launches.then = nil
		if err := s.writeOpenPageLocked(); err != nil {
			s.launches.page = ""
			slog.Warn("the open page isn't written", "err", err)
		}
	}
	delete(s.launches.tickets, ticket)
	// Only a launcher's window comes with the page's secret, and only on a Mac
	// does the launcher open the app installed from it: elsewhere the window
	// has the page's icon already.
	writeJSON(w, 200, map[string]any{"token": s.token, "installs": page && runtime.GOOS == "darwin"})
}

// openingOf is what a launcher says the next opening opens on: an installed
// app's id, a link or address to add, an offer of a file it gave.
func openingOf(header []string) (url.Values, error) {
	if len(header) != 1 || len(header[0]) > 8<<10 {
		return nil, errors.New("one opening at a time")
	}
	then, err := url.ParseQuery(header[0])
	if err != nil {
		return nil, err
	}
	for key, values := range then {
		v := values[0]
		ok := len(values) == 1
		switch key {
		case "app":
			ok = ok && appID.MatchString(v) && v != "shell"
		case "offer":
			ok = ok && offerID.MatchString(v)
		case "add":
			ok = ok && v != "" && !strings.ContainsFunc(v, unicode.IsControl)
		default:
			ok = false
		}
		if !ok {
			return nil, fmt.Errorf("an opening can't be on %s=%q", key, v)
		}
	}
	return then, nil
}

// offerID is an offer's id (rand.Text).
var offerID = regexp.MustCompile(`^[A-Z2-7]{26}$`)

// handsOver says whether this shell steps down for the launcher asking: one
// that carries app updates for this data folder, or the program that has
// since replaced the file this shell started from. Not while a turn works:
// then the launcher opens this shell, and the update waits for its next start.
func (s *shell) handsOver(r *http.Request) bool {
	program := r.Header.Get("X-WebApps-Program")
	replaced := program != "" && program != s.program && s.exe != "" && programPrint(s.namer.whereNow(s.exe)) == program
	if s.stepDown == nil || !replaced && r.Header.Get("X-WebApps-Update") != "1" {
		return false
	}
	return s.closeTurns()
}

// closeTurns says whether no turn works, and lets none start after.
func (s *shell) closeTurns() bool {
	ts := s.turns
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if ts.stopping {
		return false
	}
	for _, t := range ts.byID {
		if !t.ended() {
			return false
		}
	}
	ts.stopping = true
	return true
}

// programPrint is a fingerprint of the program file at path, empty when it
// can't be read.
func programPrint(path string) string {
	f, err := os.Open(path) //nolint:gosec // this process's own program file
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

// thisProgram is the file this process runs from, and its fingerprint.
func thisProgram() (string, string) {
	exe, err := os.Executable()
	if err != nil {
		return "", ""
	}
	return exe, programPrint(exe)
}

// awaitProfile waits until no shell holds the data folder, as one that
// stepped down lets it go once its work is saved.
func awaitProfile(ctx context.Context, data string) error {
	wait, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	for {
		if f, err := lockProfile(data); err == nil {
			return f.Close()
		}
		if wait.Err() != nil {
			return errors.New(identity.Say("the {product} that was running didn't close: open {product} again in a moment"))
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// askToStepDown has the shell that runs on data step down, and waits until it
// has let the folder go. One that has work to finish goes on.
func askToStepDown(ctx context.Context, addr, data string) error {
	if tok, err := storedToken(data); err == nil {
		client := launcherClient()
		defer client.CloseIdleConnections()
		if err := reachShell(ctx, client, addr, tok, data, launcher{update: true}); errors.Is(err, errHandedOver) {
			return awaitProfile(ctx, data)
		}
	}
	return nil
}

var (
	errWrongShell  = errors.New(identity.Say("the address is in use by a different program or {product} profile"))
	errHandedOver  = errors.New(identity.Say("the {product} that was running steps down for this one"))
	errOlderWebApp = errors.New(identity.Say("another {product} is already running, perhaps an older one: restart the computer, then open {product} again"))
)

type launcher struct {
	program string
	update  bool       // the launcher carries app updates
	opens   url.Values // what the open page is to open on next, when not nil
}

// Keep the verified connection for the optional upload. Never retry an
// upload on a different connection, including after an HTTP redirect.
func launcherClient() *http.Client {
	var once sync.Once
	t := reach.Loopback.Transport()
	t.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		var conn net.Conn
		err := errWrongShell
		once.Do(func() { conn, err = reach.Loopback.Dial(ctx, network, addr) })
		return conn, err
	}
	return reach.Client(t, time.Minute)
}

// reachShell proves to the shell at addr that this launcher holds data's
// token, and that the shell is data's: errWrongShell otherwise, and
// errHandedOver when it steps down for this launcher.
func reachShell(ctx context.Context, c *http.Client, addr, token, data string, me launcher) error {
	if !localAddr(addr) {
		return errWrongShell
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "POST", "http://"+addr+"/shell/launch", nil)
	if err != nil {
		return err
	}
	nonce := randID() + randID()
	req.Header.Set("X-WebApps-Nonce", nonce)
	if me.opens != nil {
		req.Header.Set("X-WebApps-Open", me.opens.Encode())
	}
	req.Header.Set("X-WebApps-Proof", launchMAC(token, data, "request", nonce))
	if me.program != "" {
		req.Header.Set("X-WebApps-Program", me.program)
	}
	if me.update {
		req.Header.Set("X-WebApps-Update", "1")
	}
	res, err := c.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	var got struct{ Proof, Handover string }
	body, err := readLimit(res.Body, 2048)
	if res.StatusCode == http.StatusConflict && err == nil && json.Unmarshal(body, &got) == nil && got.Handover != "" &&
		hmac.Equal([]byte(got.Handover), []byte(launchMAC(token, data, "handover", nonce))) {
		return errHandedOver
	}
	if res.StatusCode != 200 || err != nil || json.Unmarshal(body, &got) != nil || got.Proof == "" ||
		!hmac.Equal([]byte(got.Proof), []byte(launchMAC(token, data, "response", nonce))) {
		return errWrongShell
	}
	return nil
}

// Each nonempty line is one local MCP principal. Removing a credential
// takes effect on the next request without restarting the shell.
func (s *shell) mcpAuth(r *http.Request) (string, bool) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || len(token) < 32 || len(r.Header.Values("Origin")) != 0 {
		return "", false
	}
	b, err := readProfileFile(filepath.Join(s.data, "mcp-tokens"))
	if err != nil {
		return "", false
	}
	for line := range strings.Lines(string(b)) {
		if hmac.Equal([]byte(strings.TrimSpace(line)), []byte(token)) {
			id := sha256.Sum256([]byte(token))
			return hex.EncodeToString(id[:]), true
		}
	}
	return "", false
}

func initMCPTokens(data string) error {
	f, err := os.OpenFile(filepath.Join(data, "mcp-tokens"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600) //nolint:gosec // exclusive creation of the private credential file under the chosen data folder
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = f.WriteString(randID() + randID() + "\n")
	return errors.Join(err, f.Close())
}
