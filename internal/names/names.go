// Package names carries messages between an app's pages by the names the pages
// use, and knows which pages are here. A page listens to names and sends on
// them, and what it sends reaches every page that listens then. A namespace is
// the names that begin with the same words. A page can say that it is here in
// one, and follow who is. The app's own pages have all its names. Any page has
// those that begin with its own number, and the namespaces it was invited to.
// Nothing is kept past the pages, and the package knows no app: what a name, a
// message or a page's words about itself mean is the app's.
package names

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/matapao/ytre/internal/stream"
	"github.com/matapao/ytre/internal/textutil"
)

// Protocol is the WebSocket subprotocol a page's socket asks for.
const Protocol = "webapps.names.v1"

// Close codes: RFC 6455's, and one of ytre's own.
const (
	CloseNormal   = websocket.StatusNormalClosure
	ClosePolicy   = websocket.StatusPolicyViolation // a message that breaks the protocol
	CloseTooBig   = websocket.StatusMessageTooBig
	CloseBusy     = websocket.StatusTryAgainLater // a limit that passes
	CloseReplaced = websocket.StatusCode(4001)    // the same page connected again
)

// Pages at a public address share the manager with the person's own. Each
// message is bounded, and so is what stays: who is here, also while away, and
// invitations.
const (
	unused    = 2 * time.Minute // an invitation that no page gives or came by for this long is over
	comesBack = 5 * time.Second // how long a page that connected again has to say that it is still here
	longest   = 24 * time.Hour  // a page's place is kept, at most
	queued    = 512             // messages waiting for a slow reader, past which it goes
	behind    = 32              // messages waiting, past which a droppable one isn't sent

	maxName                          = 255
	maxData                          = 5 << 20
	maxFrame                         = header + maxName + maxData
	maxText                          = 128 << 10
	maxAbout                         = 12 << 10 // what a page says of itself
	pageNames, pagePatterns          = 256, 32  // what one page listens to
	pageLists                        = 64       // the namespaces one page is here in, and those it follows
	pageInvitations                  = 16       // those one page gives and came by
	appPatterns                      = 512
	appClients, totalClients         = 128, 384
	appInvitations, totalInvitations = 64, 256
	appPlaces, totalPlaces           = 1536, 6144
	appAbouts, totalAbouts           = 6 << 20, 24 << 20
)

// Access is what the shell admits a page's connection with.
type Access struct {
	App     string
	Own     func(token string) bool // whether it may use the app's own names, by the token it says it has. nil: it may not
	Current func() bool             // whether the app is still the one it asked for. nil: it is
	Seal    []byte                  // the key of 32 bytes that seals its socket, which takes no other. nil: what carries it does that
}

// Manager holds every app's names, in memory alone.
type Manager struct {
	mu                  sync.Mutex
	apps                map[string]*app
	clients             map[*client]struct{}
	closed              bool
	invitations, places int
	abouts              int // bytes of what pages say of themselves
	stop                chan struct{}
	once                sync.Once
	flowMu              sync.Mutex // shared byte and rate counters, independent of who is where
	traffic             traffic
	streams             stream.Set
}

type app struct {
	clients     int
	pages       map[pageID]*page // connected, or with a place kept
	names       map[string]map[*client]struct{}
	patterns    map[*client][]pattern
	lists       map[string]*list
	invitations map[[sha256.Size]byte]*invitation
	found       int // patterns in all
	places      int
	abouts      int
	traffic     traffic
}

// pageID is a page's number, by which the others know it: the start of its
// key's hash.
type pageID [12]byte

func (id pageID) String() string { return base64.RawURLEncoding.EncodeToString(id[:]) }

// page is one page, across its connections. Its key says that it is the same.
type page struct {
	id     pageID
	key    [sha256.Size]byte
	c      *client // its connection now, or nil while it is away
	places map[*list]*place
}

// New is a manager of names.
func New() *Manager {
	m := &Manager{clients: map[*client]struct{}{}, apps: map[string]*app{}, stop: make(chan struct{}),
		streams: stream.Set{MaxFrame: maxFrame}}
	go m.sweep()
	return m
}

// Close closes every page's socket at once.
func (m *Manager) Close() {
	m.once.Do(func() {
		close(m.stop)
		var sockets []stream.Socket
		m.mu.Lock()
		m.closed = true
		for c := range m.clients {
			if c.sock != nil {
				sockets = append(sockets, c.sock)
			}
		}
		m.mu.Unlock()
		for _, s := range sockets {
			_ = s.CloseNow()
		}
	})
}

// Forget ends what an app has here and closes its pages' sockets, once each has
// been told why. It waits for none of them.
func (m *Manager) Forget(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a := m.apps[id]
	if a == nil {
		return
	}
	for c := range m.clients {
		// A socket still opening finds its app gone.
		if c.app == a && c.sock != nil {
			c.closeAfter(websocket.StatusGoingAway, "app replaced")
		}
	}
	for _, inv := range a.invitations {
		m.overLocked(a, inv)
	}
	for _, l := range a.lists {
		for _, pl := range l.places {
			m.removeLocked(a, pl)
		}
	}
	delete(m.apps, id)
}

func (m *Manager) appLocked(id string) *app {
	a := m.apps[id]
	if a == nil {
		a = &app{pages: map[pageID]*page{}, names: map[string]map[*client]struct{}{}, patterns: map[*client][]pattern{},
			lists: map[string]*list{}, invitations: map[[sha256.Size]byte]*invitation{}}
		m.apps[id] = a
	}
	return a
}

func (m *Manager) admit(w http.ResponseWriter, access Access) *client {
	m.mu.Lock()
	defer m.mu.Unlock()
	a := m.appLocked(access.App)
	if m.closed || access.Current != nil && !access.Current() || len(m.clients) >= totalClients || a.clients >= appClients {
		http.Error(w, "no more connections now", http.StatusServiceUnavailable)
		return nil
	}
	c := &client{m: m, access: access, app: a, out: make(chan frame, queued), done: make(chan struct{}),
		in: map[*invitation]struct{}{}, names: map[string]struct{}{}, follows: map[*list]struct{}{}}
	m.clients[c] = struct{}{}
	a.clients++
	return c
}

func (c *client) unregister() {
	c.m.mu.Lock()
	delete(c.m.clients, c)
	c.app.clients--
	c.m.mu.Unlock()
}

// Serve serves a page's WebSocket. The shell has checked who it is from.
func (m *Manager) Serve(w http.ResponseWriter, r *http.Request, access Access) {
	c := m.admit(w, access)
	if c == nil {
		return
	}
	defer c.unregister()
	protocol := Protocol
	if access.Seal != nil {
		protocol = SealedProtocol
	}
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{protocol}})
	if err != nil {
		return
	}
	if ws.Subprotocol() != protocol {
		_ = ws.Close(websocket.StatusProtocolError, "subprotocol "+protocol+" only")
		return
	}
	ws.SetReadLimit(int64(maxFrame))
	if access.Seal == nil {
		m.run(c, ws, r)
		return
	}
	ws.SetReadLimit(int64(maxFrame + sealExtra))
	s, err := sealSocket(r.Context(), ws, access.Seal)
	if err != nil {
		_ = ws.Close(ClosePolicy, errSeal.Error())
		return
	}
	m.run(c, s, r)
}

// ServeStream is Serve for a page whose worker encrypts its requests: a
// stream's GET or one of its POSTs (internal/stream). binding is what the shell
// verified of who asks: the page's origin, its device, its key and grant.
func (m *Manager) ServeStream(w http.ResponseWriter, r *http.Request, access Access, binding string) {
	if access.App == "" || binding == "" {
		http.NotFound(w, r)
		return
	}
	key := access.App + "\x00" + binding
	if r.Method == http.MethodPost {
		m.streams.Post(w, r, key, func() bool {
			m.mu.Lock()
			defer m.mu.Unlock()
			return !m.closed && (access.Current == nil || access.Current())
		})
		return
	}
	c := m.admit(w, access)
	if c == nil {
		return
	}
	defer c.unregister()
	conn, ok := m.streams.Accept(w, r, key)
	if !ok {
		return
	}
	defer func() { _ = conn.CloseNow() }()
	m.run(c, conn, r)
}

// run serves a page's socket until it ends.
func (m *Manager) run(c *client, s stream.Socket, r *http.Request) {
	m.mu.Lock()
	if m.closed || m.apps[c.access.App] != c.app {
		m.mu.Unlock()
		_ = s.CloseNow()
		return
	}
	c.sock = s
	m.mu.Unlock()
	ctx, cancel := context.WithCancel(context.WithoutCancel(r.Context()))
	defer cancel()
	go c.writer(ctx)
	code, reason := c.reader(ctx)
	m.mu.Lock()
	c.leftLocked(false) // away at once: the close's own handshake may take a while
	m.mu.Unlock()
	c.end(code, reason)
}

// leftLocked takes c out of all it was in: its page has no connection now, or
// with again, has connected anew and may say in a moment that it is still here.
func (c *client) leftLocked(again bool) {
	for inv := range c.in {
		c.outLocked(inv)
	}
	for name := range c.names {
		c.unlistenLocked(name)
	}
	for l := range c.follows {
		c.unfollowLocked(l)
	}
	p := c.page
	if p == nil {
		return
	}
	c.page = nil
	for _, pl := range p.places {
		if pl.c == c {
			c.m.awayLocked(c.app, pl, again)
		}
	}
	if p.c == c {
		p.c = nil
	}
	c.app.dropPage(p)
}

// dropPage forgets a page that is away and has no place kept.
func (a *app) dropPage(p *page) {
	if p.c == nil && len(p.places) == 0 && a.pages[p.id] == p {
		delete(a.pages, p.id)
	}
}

// ---------------------------------------------------------------- names ---

// The words of a name, and of a pattern that stands for several.
type pattern []string

// wordsOf is a name's words, or nil if it is none: letters, digits, "-" and "_"
// with dots between, at most 255 characters. The first may be "~" and a page's
// number, for the names that are that page's. In a pattern "*" stands for one
// word, and a last ">" for all that follow, one at least.
func wordsOf(name string, patterns bool) pattern {
	if len(name) > maxName {
		return nil
	}
	words := strings.Split(name, ".")
	for i, w := range words {
		if patterns && (w == "*" || w == ">" && i == len(words)-1) {
			continue
		}
		if i == 0 && len(w) == 1+base64.RawURLEncoding.EncodedLen(len(pageID{})) {
			w = strings.TrimPrefix(w, "~")
		}
		if !word(w) {
			return nil
		}
	}
	return words
}

// word says whether w has letters, digits, "-" and "_" alone, and one at least.
// They are also what bytes are in base64url.
func word(w string) bool {
	return w != "" && !strings.ContainsFunc(w, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' && r != '_'
	})
}

// wild says whether p stands for more than one name.
func (p pattern) wild() bool {
	for _, w := range p {
		if w == "*" || w == ">" {
			return true
		}
	}
	return false
}

// takes says whether p stands for name. A pattern takes a page's own names only
// when it begins with that page's number.
func (p pattern) takes(name pattern) bool {
	if name[0][0] == '~' && p[0] != name[0] {
		return false
	}
	for i, w := range p {
		if w == ">" {
			return len(name) > i
		}
		if i >= len(name) || w != "*" && w != name[i] {
			return false
		}
	}
	return len(p) == len(name)
}

// under says whether name is the namespace or begins with its words.
func under(name, namespace string) bool {
	rest, ok := strings.CutPrefix(name, namespace)
	return ok && (rest == "" || rest[0] == '.')
}

// refusal is why something wasn't done: a code for the page, and words.
type refusal struct{ code, message string }

// ownsLocked says whether the names at and under name are the page's to use
// without an invitation, and to invite to.
func (c *client) ownsLocked(name string) bool {
	if name[0] == '~' {
		return under(name, c.scope)
	}
	return c.own
}

// mayLocked is why c may not use the names at and under name, or nil.
func (c *client) mayLocked(name string) *refusal {
	if c.ownsLocked(name) {
		return nil
	}
	for inv := range c.in {
		if under(name, inv.at) {
			return nil
		}
	}
	return &refusal{"forbidden", "this page isn't invited to " + textutil.Clip(name, 80)}
}

// listenLocked adds what c listens to, all or nothing.
func (c *client) listenLocked(names []string) *refusal {
	more, wild := 0, 0
	for _, name := range names {
		words := wordsOf(name, true)
		if words == nil {
			return &refusal{"invalid", "not a name: " + textutil.Clip(name, 80)}
		}
		if no := c.mayLocked(name); no != nil {
			return no
		}
		if _, has := c.names[name]; has {
			continue
		}
		more++
		if words.wild() {
			wild++
		}
	}
	mine := len(c.app.patterns[c])
	if len(c.names)+more > pageNames || mine+wild > pagePatterns || c.app.found+wild > appPatterns {
		return &refusal{"limit", "too many names to listen to"}
	}
	for _, name := range names {
		if _, has := c.names[name]; has {
			continue
		}
		c.names[name] = struct{}{}
		if words := wordsOf(name, true); words.wild() {
			c.app.patterns[c] = append(c.app.patterns[c], words)
			c.app.found++
			continue
		}
		if c.app.names[name] == nil {
			c.app.names[name] = map[*client]struct{}{}
		}
		c.app.names[name][c] = struct{}{}
	}
	return nil
}

func (c *client) unlistenLocked(name string) {
	if _, has := c.names[name]; !has {
		return
	}
	delete(c.names, name)
	a := c.app
	if listening := a.names[name]; listening != nil {
		if delete(listening, c); len(listening) == 0 {
			delete(a.names, name)
		}
		return
	}
	for i, p := range a.patterns[c] {
		if strings.Join(p, ".") == name {
			a.patterns[c] = append(a.patterns[c][:i:i], a.patterns[c][i+1:]...)
			a.found--
			break
		}
	}
	if len(a.patterns[c]) == 0 {
		delete(a.patterns, c)
	}
}

// A message is binary: its flags, the page it is for or from, the length of the
// name, the name, and the app's bytes, which pass as they are.
const header = 1 + len(pageID{}) + 1

// The flags of a message. A page sets the first two.
const (
	droppable = 1 // one that a newer replaces: a reader already behind doesn't get it
	asJSON    = 2 // the bytes are JSON, for the page that gets it
	alone     = 4 // it was sent to this page and no other
)

// message is a page's message, on its way to the pages that listen to its name,
// or to one of them. The page it is from is put in place of the one it is for.
func (c *client) message(msg []byte) *refusal {
	if len(msg) < header || len(msg) < header+int(msg[header-1]) || msg[0]&^(droppable|asJSON) != 0 {
		return &refusal{"", "a message has flags, a page, a name and what it carries"}
	}
	name := string(msg[header : header+int(msg[header-1])])
	words := wordsOf(name, false)
	if words == nil {
		return &refusal{"", "not a name"}
	}
	m := c.m
	m.mu.Lock()
	defer m.mu.Unlock()
	if c.page == nil {
		return &refusal{"", "a page says who it is first"}
	}
	if no := c.mayLocked(name); no != nil {
		c.refuse(name, no)
		return nil
	}
	var targets []*client
	if to := pageID(msg[1:header]); to != (pageID{}) {
		msg[0] |= alone
		if p := c.app.pages[to]; p != nil && p.c != nil && p.c.hearsLocked(name, words) {
			targets = append(targets, p.c)
		}
	} else {
		targets = c.app.listeningLocked(name, words, c)
	}
	copy(msg[1:header], c.page.id[:]) // Read gives this message its own storage
	drop := msg[0]&droppable != 0
	if !m.fanout(targets, frame{typ: websocket.MessageBinary, b: msg}, drop) && !drop {
		c.refuse(name, &refusal{"limit", errBusy.Error()})
	}
	return nil
}

// hearsLocked says whether c listens to a name.
func (c *client) hearsLocked(name string, words pattern) bool {
	if _, has := c.app.names[name][c]; has {
		return true
	}
	for _, p := range c.app.patterns[c] {
		if p.takes(words) {
			return true
		}
	}
	return false
}

// listeningLocked is everyone who listens to a name but the page it is from.
func (a *app) listeningLocked(name string, words pattern, from *client) []*client {
	exact := a.names[name]
	targets := make([]*client, 0, len(exact))
	for c := range exact {
		if c != from {
			targets = append(targets, c)
		}
	}
	for c, patterns := range a.patterns {
		if _, has := exact[c]; has || c == from {
			continue
		}
		for _, p := range patterns {
			if p.takes(words) {
				targets = append(targets, c)
				break
			}
		}
	}
	return targets
}
