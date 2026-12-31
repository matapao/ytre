package names

import (
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"maps"
	"slices"
	"time"

	"github.com/matapao/ytre/internal/textutil"
)

// list is who is here in one namespace, and which pages follow that.
type list struct {
	name   string
	places map[pageID]*place
	// Those who follow. true for one that missed a change, as the app sent too
	// much just then: it gets the whole list again.
	follow map[*client]bool
	came   uint64 // how many times a page came, or came back
}

// place is one page here.
type place struct {
	l     *list
	page  *page
	n     int // the lowest from 1 that nobody here had
	about json.RawMessage
	keep  time.Duration
	c     *client   // the connection it is here by, or nil while it is away
	came  uint64    // when it came or came back, among all that did
	since time.Time // when it went away
	again bool      // its page has connected again since: the others aren't told that it went, for now
}

// pageView is a page as those who follow see it.
type pageView struct {
	ID        string          `json:"id"`
	N         int             `json:"n"`
	Connected bool            `json:"connected"`
	About     json.RawMessage `json:"about,omitempty"`
}

func (pl *place) view() pageView {
	return pageView{ID: pl.page.id.String(), N: pl.n, Connected: pl.c != nil || pl.again, About: pl.about}
}

// view is everyone here, whoever came first before the rest. One that was away
// comes after those that were there meanwhile.
func (l *list) view() []pageView {
	out := make([]pageView, 0, len(l.places))
	for _, pl := range slices.SortedFunc(maps.Values(l.places), func(a, b *place) int { return cmp.Compare(a.came, b.came) }) {
		out = append(out, pl.view())
	}
	return out
}

// pageLocked is a page that says who it is, before it asks for more. It may say
// so anew as long as it is nowhere here.
func (c *client) pageLocked(a *ask, own bool) *refusal {
	if !secret(a.Key) {
		return &refusal{"invalid", "a page's key is a secret of 22 characters"}
	}
	if len(c.in)+len(c.names)+len(c.follows) != 0 || c.page != nil && slices.ContainsFunc(c.page.here(), func(pl *place) bool { return pl.c == c }) {
		return &refusal{"invalid", "a page says who it is before it asks for more"}
	}
	key := sha256.Sum256([]byte(a.Key))
	id := pageID(key[:len(pageID{})])
	p := c.app.pages[id]
	if p == nil {
		p = &page{id: id, key: key, places: map[*list]*place{}}
	}
	if p.key != key || id == (pageID{}) {
		return &refusal{"invalid", "another page has that number"}
	}
	if !c.answer(a, map[string]any{"page": id.String(), "own": own}) {
		return nil
	}
	if old := p.c; old != nil && old != c {
		old.closeAfter(CloseReplaced, "connected again")
		old.leftLocked(!a.New)
	}
	if was := c.page; was != nil && was != p {
		was.c = nil
		c.app.dropPage(was)
	}
	c.page, c.scope, c.own, p.c = p, "~"+id.String(), own, c
	c.app.pages[id] = p
	return nil
}

func (p *page) here() []*place {
	out := make([]*place, 0, len(p.places))
	for _, pl := range p.places {
		out = append(out, pl)
	}
	return out
}

// listAt is who is here in a namespace. It is the app's once somebody is, or
// follows who is.
func (c *client) listAt(at string) (*list, *refusal) {
	if wordsOf(at, false) == nil {
		return nil, &refusal{"invalid", "not a name: " + textutil.Clip(at, 80)}
	}
	if no := c.mayLocked(at); no != nil {
		return nil, no
	}
	l := c.app.lists[at]
	if l == nil {
		l = &list{name: at, places: map[pageID]*place{}, follow: map[*client]bool{}}
	}
	return l, nil
}

// dropList forgets a list with nobody on it that nobody follows.
func (a *app) dropList(l *list) {
	if len(l.places)+len(l.follow) == 0 && a.lists[l.name] == l {
		delete(a.lists, l.name)
	}
}

// hereLocked is a page that says it is here in a namespace, or no longer. It
// says so again to change what it says of itself, and after its connection
// broke, which gives it the place it had while that is kept.
func (c *client) hereLocked(a *ask) *refusal {
	l, no := c.listAt(a.At)
	if no != nil {
		return no
	}
	pl := l.places[c.page.id]
	if a.Off {
		if pl != nil {
			c.m.removeLocked(c.app, pl)
		}
		c.answer(a, nil)
		return nil
	}
	if len(a.About) > maxAbout {
		return &refusal{"limit", "what a page says of itself has at most 12 KiB"}
	}
	held := len(a.About)
	switch {
	case pl != nil:
		held -= len(pl.about)
	case a.Max > 0 && len(l.places) >= a.Max:
		return &refusal{"full", "every place is taken"}
	case len(c.page.places) >= pageLists || c.app.places >= appPlaces || c.m.places >= totalPlaces:
		return &refusal{"limit", "no more pages can be here"}
	}
	if held > 0 && (c.app.abouts+held > appAbouts || c.m.abouts+held > totalAbouts) {
		return &refusal{"limit", "too much is said of the pages here"}
	}
	comes := pl == nil || pl.c == nil && !pl.again
	told := comes || pl.c == c || string(pl.about) != string(a.About)
	n, of := 0, len(l.places)
	if pl == nil {
		n = l.lowest()
		of++
	} else {
		n = pl.n
	}
	if !c.answer(a, map[string]any{"n": n, "of": of}) {
		return nil
	}
	if pl == nil {
		pl = &place{l: l, page: c.page, n: n}
		c.app.lists[l.name] = l
		l.places[c.page.id], c.page.places[l] = pl, pl
		c.app.places++
		c.m.places++
	}
	c.app.abouts += held
	c.m.abouts += held
	if comes {
		l.came++
		pl.came = l.came
	}
	pl.about, pl.c, pl.again = a.About, c, false
	pl.keep = time.Duration(min(max(0, a.Keep), longest.Seconds()) * float64(time.Second))
	if told {
		c.m.tellLocked(l, map[string]any{"who": l.name, "page": pl.view()})
	}
	return nil
}

func (l *list) lowest() int {
	taken := make([]bool, len(l.places)+2)
	for _, pl := range l.places {
		if pl.n < len(taken) {
			taken[pl.n] = true
		}
	}
	n := 1
	for taken[n] {
		n++
	}
	return n
}

// whoLocked is a page that follows who is here in a namespace, or no longer. It
// gets the whole list, and then each change.
func (c *client) whoLocked(a *ask) *refusal {
	l, no := c.listAt(a.At)
	if no != nil {
		return no
	}
	if a.Off {
		c.unfollowLocked(l)
		c.answer(a, nil)
		return nil
	}
	if _, has := c.follows[l]; !has && len(c.follows) >= pageLists {
		return &refusal{"limit", "too many namespaces to follow"}
	}
	if c.answer(a, map[string]any{"pages": l.view()}) {
		c.app.lists[l.name] = l
		l.follow[c] = false
		c.follows[l] = struct{}{}
	}
	return nil
}

func (c *client) unfollowLocked(l *list) {
	delete(l.follow, c)
	delete(c.follows, l)
	c.app.dropList(l)
}

// awayLocked is a place whose page lost its connection. Unless it connected
// again, those who follow hear that it is away, or gone if its place isn't kept.
func (m *Manager) awayLocked(a *app, pl *place, again bool) {
	pl.c, pl.since, pl.again = nil, time.Now(), again
	switch {
	case again:
	case pl.keep == 0:
		m.removeLocked(a, pl)
	default:
		m.tellLocked(pl.l, map[string]any{"who": pl.l.name, "page": pl.view()})
	}
}

// removeLocked takes a page's place from it.
func (m *Manager) removeLocked(a *app, pl *place) {
	l := pl.l
	delete(l.places, pl.page.id)
	delete(pl.page.places, l)
	a.places--
	m.places--
	a.abouts -= len(pl.about)
	m.abouts -= len(pl.about)
	m.tellLocked(l, map[string]any{"who": l.name, "gone": pl.page.id.String()})
	a.dropPage(pl.page)
	a.dropList(l)
}

// tellLocked tells those who follow l of a change to it.
func (m *Manager) tellLocked(l *list, said map[string]any) {
	f := text(said)
	for c, missed := range l.follow {
		if !missed && !m.fanout([]*client{c}, f, false) {
			l.follow[c] = true
		}
	}
}

// ---------------------------------------------------------------- time ---

// sweep tidies four times a second.
func (m *Manager) sweep() {
	t := time.NewTicker(250 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-m.stop:
			return
		case <-t.C:
		}
		m.mu.Lock()
		m.tidyLocked(time.Now())
		m.mu.Unlock()
	}
}

// tidyLocked lets go of places past their time and of invitations nobody uses,
// and tells whoever missed a change, as of now.
func (m *Manager) tidyLocked(now time.Time) {
	for id, a := range m.apps {
		if a.clients == 0 && len(a.invitations)+len(a.lists) == 0 && now.Sub(a.traffic.since) > time.Second {
			delete(m.apps, id)
			continue
		}
		for _, l := range a.lists {
			for _, pl := range l.places {
				m.waitedLocked(a, pl, now)
			}
			for c, missed := range l.follow {
				if missed && m.fanout([]*client{c}, text(map[string]any{"who": l.name, "pages": l.view()}), false) {
					l.follow[c] = false
				}
			}
		}
		for _, inv := range a.invitations {
			if !inv.empty.IsZero() && now.Sub(inv.empty) > unused {
				m.overLocked(a, inv)
			}
		}
	}
}

// waitedLocked is a place whose page is away, once it has been for long enough.
func (m *Manager) waitedLocked(a *app, pl *place, now time.Time) {
	switch away := now.Sub(pl.since); {
	case pl.c != nil:
	case pl.again && away > comesBack:
		m.awayLocked(a, pl, false)
	case !pl.again && away > pl.keep:
		m.removeLocked(a, pl)
	}
}
