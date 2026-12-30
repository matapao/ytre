package names

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/coder/websocket"

	"github.com/matapao/ytre/internal/stream"
)

// table is a manager with pages that no socket serves, all of one app: what is
// sent to one waits in its queue for the test to look at.
type table struct {
	m     *Manager
	a     *app
	pages []*client
}

// seated is n pages that each listen to the name "a", numbered from 1.
func seated(t *testing.T, n int) *table {
	t.Helper()
	tb := &table{m: &Manager{apps: map[string]*app{}, clients: map[*client]struct{}{}}}
	tb.a = tb.m.appLocked("games")
	for i := range n {
		c := tb.m.admit(httptest.NewRecorder(), Access{App: "games"})
		c.gone.Do(func() {}) // no socket to close
		c.page = &page{id: pageID{byte(i + 1)}, c: c, places: map[*list]*place{}}
		c.own, tb.a.pages[c.page.id] = true, c.page
		if no := c.listenLocked([]string{"a"}); no != nil {
			t.Fatal(no)
		}
		tb.pages = append(tb.pages, c)
	}
	return tb
}

// carrying is a message on "a", for everyone or for one page.
func carrying(flags byte, to pageID, data ...byte) []byte {
	return append(append(append([]byte{flags}, to[:]...), 1, 'a'), data...)
}

func TestFanoutQueue(t *testing.T) {
	tb := seated(t, 2)
	sender, reader := tb.pages[0], tb.pages[1]
	size := len(carrying(droppable, pageID{}, 0))
	for i := range behind + 2 {
		if broken := sender.message(carrying(droppable, pageID{}, byte(i))); broken != nil {
			t.Fatal(broken)
		}
	}
	// The droppable message at the threshold still fits. The next incurs no
	// charge on the connection, the app or the whole server.
	const accepted = behind + 1
	for _, budget := range []*traffic{&reader.traffic, &tb.a.traffic, &tb.m.traffic} {
		if budget.queued != size*accepted {
			t.Fatalf("queued bytes = %d, want %d", budget.queued, size*accepted)
		}
	}
	notice := text(map[string]string{"who": "a"})
	if !tb.m.fanout([]*client{sender, reader}, notice, false) || len(sender.out) != 1 || len(reader.out) != accepted+1 {
		t.Fatalf("what the manager says queues %d and %d", len(sender.out), len(reader.out))
	}
	for i := range accepted {
		f := <-reader.out
		if f.typ != websocket.MessageBinary || !bytes.Equal(f.b, carrying(droppable, sender.page.id, byte(i))) {
			t.Fatalf("wrong sender or order at %d", i)
		}
		reader.release(len(f.b))
	}
	for _, c := range tb.pages {
		if f := <-c.out; f.typ != websocket.MessageText || !bytes.Equal(f.b, notice.b) {
			t.Fatal("what the manager says did not reach both")
		}
		c.release(len(notice.b))
	}
	if tb.m.traffic.queued != 0 || tb.a.traffic.queued != 0 || reader.traffic.queued != 0 || sender.traffic.queued != 0 {
		t.Fatal("drained messages still charged")
	}
}

// A droppable message skips a reader already behind, and any other never does.
func TestDroppable(t *testing.T) {
	tb := seated(t, 3)
	sender, slow, fast := tb.pages[0], tb.pages[1], tb.pages[2]
	for range behind + 1 {
		slow.out <- frame{}
	}
	for _, flags := range []byte{droppable, 0} {
		if broken := sender.message(carrying(flags, pageID{}, 9)); broken != nil {
			t.Fatal(broken)
		}
	}
	if len(slow.out) != behind+2 || len(fast.out) != 2 {
		t.Fatalf("behind: %d, keeping up: %d", len(slow.out), len(fast.out))
	}
}

func TestTraffic(t *testing.T) {
	m, a := &Manager{}, &app{}
	c := &client{m: m, app: a}
	if !c.charge(maxFrame, maxFrame) || c.charge(maxFrame, maxFrame) {
		t.Fatal("queue bytes limit")
	}
	c.release(maxFrame)
	if !c.charge(maxFrame, maxFrame) {
		t.Fatal("released bytes not available")
	}
	a.traffic.count = 2048 * 4
	if c.charge(1, 0) {
		t.Fatal("app rate")
	}
	other := &client{m: m, app: &app{}}
	if !other.charge(1, 0) {
		t.Fatal("one app blocked another")
	}
	m.traffic.count = 2048 * 16
	if other.charge(1, 0) {
		t.Fatal("global rate")
	}
}

// A page that sends more than its share is closed, with a code it connects
// again after.
func TestOverItsShare(t *testing.T) {
	c := seated(t, 1).pages[0]
	c.traffic = traffic{since: time.Now().Add(time.Hour), count: 2048}
	if code, _ := c.receive(websocket.MessageText, []byte(`{"id":1,"do":"time"}`)); code != CloseBusy || len(c.out) != 0 {
		t.Fatalf("closed with %d, and %d answers", code, len(c.out))
	}
}

// Over a limit the app or all apps share, a message reaches every page or none,
// closes nobody, and the page that sent it hears so.
func TestSharedTraffic(t *testing.T) {
	for _, limit := range []string{"queued", "rate", "droppable"} {
		t.Run(limit, func(t *testing.T) {
			tb := seated(t, 9)
			sender, data, flags := tb.pages[0], []byte{1}, byte(0)
			if limit == "rate" {
				tb.m.traffic = traffic{since: time.Now(), count: 2048*16 - 4}
			} else {
				data = make([]byte, 4<<20) // eight copies are just over the app's 32 MiB
			}
			if limit == "droppable" {
				flags = droppable
			}
			if code, reason := sender.receive(websocket.MessageBinary, carrying(flags, pageID{}, data...)); code != 0 {
				t.Fatalf("closed with %d %s", code, reason)
			}
			for i, c := range tb.pages {
				if c.stopping {
					t.Errorf("page %d is closed over a shared limit", i+1)
				}
				if c != sender && len(c.out) > 0 {
					t.Errorf("page %d got what others didn't", i+1)
				}
			}
			if limit == "droppable" {
				if len(sender.out) != 0 {
					t.Error("told of a message that may be dropped")
				}
			} else if len(sender.out) != 1 || !strings.Contains(string((<-sender.out).b), `"error":"limit"`) {
				t.Error("the sender isn't told")
			}
			if limit != "rate" && tb.a.traffic.queued > 1<<10 {
				t.Error("charged for a message that wasn't sent")
			}
		})
	}
}

// A change that doesn't fit an app's limit just then isn't lost: those who
// follow get the whole list as soon as it fits.
func TestMissedChange(t *testing.T) {
	tb := seated(t, 2)
	reader, other := tb.pages[0], tb.pages[1]
	tb.a.traffic = traffic{}
	who := &ask{ID: 1, At: "a"}
	if no := reader.whoLocked(who); no != nil {
		t.Fatal(no)
	}
	<-reader.out
	l := tb.a.lists["a"]
	pl := &place{l: l, page: other.page, n: 7, c: other}
	l.places[other.page.id], other.page.places[l] = pl, pl
	full := func(on bool) {
		tb.a.traffic = traffic{}
		if on {
			tb.a.traffic = traffic{since: time.Now().Add(time.Hour), count: 2048 * 4}
		}
	}
	full(true)
	tb.m.tellLocked(l, map[string]any{"who": "a", "page": pl.view()})
	pl.n = 8 // and a change after it
	tb.m.tellLocked(l, map[string]any{"who": "a", "page": pl.view()})
	tb.m.tidyLocked(time.Now())
	if !l.follow[reader] || len(reader.out) != 0 || reader.stopping {
		t.Fatal("a limit the app shares should hold the change back, and no more")
	}
	full(false)
	tb.m.tellLocked(l, map[string]any{"who": "a", "page": pl.view()})
	if len(reader.out) != 0 {
		t.Fatal("one change alone, after another was missed")
	}
	tb.m.tidyLocked(time.Now())
	if l.follow[reader] || len(reader.out) != 1 {
		t.Fatal("the whole list didn't come")
	}
	var whole said
	if err := json.Unmarshal((<-reader.out).b, &whole); err != nil || whole.Who != "a" || len(whole.Pages) != 1 || whole.Pages[0].N != 8 {
		t.Fatalf("%+v %v", whole, err)
	}
}

// still is a page that sends some messages and then takes nothing: each write
// to it waits until its socket closes, or its time is up.
type still struct {
	first [][]byte
	code  chan websocket.StatusCode
	done  chan struct{}
	once  sync.Once
}

func silent(first ...string) *still {
	s := &still{code: make(chan websocket.StatusCode, 1), done: make(chan struct{})}
	for _, f := range first {
		s.first = append(s.first, []byte(f))
	}
	return s
}

func (s *still) Read(context.Context) (websocket.MessageType, []byte, error) {
	if len(s.first) > 0 {
		b := s.first[0]
		s.first = s.first[1:]
		return websocket.MessageText, b, nil
	}
	<-s.done
	return 0, nil, stream.ErrClosed
}

func (s *still) Write(ctx context.Context, _ websocket.MessageType, _ []byte) error {
	select {
	case <-s.done:
		return stream.ErrClosed
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *still) Ping(context.Context) error { return nil }

func (s *still) Close(code websocket.StatusCode, _ string) error {
	s.once.Do(func() {
		s.code <- code
		close(s.done)
	})
	return nil
}

func (s *still) CloseNow() error { return s.Close(websocket.StatusAbnormalClosure, "") }

// A reader 512 messages behind is closed with a code its page connects again
// after, and finds its place as it was.
func TestFarBehindComesBack(t *testing.T) {
	m, url := server(t)
	one, at := visit(t, url, "one"), "game"
	invite := one.invites(at)
	one.ask("who", "at", at)
	c := m.admit(httptest.NewRecorder(), Access{App: "games"})
	defer c.unregister()
	slow := silent(`{"id":1,"do":"page","key":"`+secretOf("two")+`"}`,
		`{"id":2,"do":"enter","at":"`+at+`","invite":"`+invite+`"}`,
		`{"id":3,"do":"here","at":"`+at+`","keep":60}`, `{"id":4,"do":"listen","names":["`+at+`"]}`)
	ran := make(chan struct{})
	go func() {
		defer close(ran)
		m.run(c, slow, httptest.NewRequestWithContext(t.Context(), "GET", "/", nil))
	}()
	if got := one.hear(); got.Who != at {
		t.Fatalf("%+v", got)
	}
	// It listens a moment after it is here, and is sent to until it is away.
	for away := false; !away; {
		one.send(msg{name: at, data: "x"})
		n := one.begin("time")
		for got := one.hear(); got.Re != n; got = one.hear() {
			away = got.Who == at
		}
	}
	if code := <-slow.code; code != CloseBusy {
		t.Fatalf("closed with %d", code)
	}
	<-ran
	back := stranger(t, url, "two")
	back.ask("enter", "at", at, "invite", invite)
	if got := back.ask("here", "at", at, "keep", 60); got.N != 1 {
		t.Fatalf("came back as %d", got.N)
	}
}

// A page that takes nothing of one message is closed after 10 seconds.
func TestStillPageIsClosed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := New()
		defer m.Close()
		c := m.admit(httptest.NewRecorder(), Access{App: "games"})
		defer c.unregister()
		slow := silent(`{"id":1,"do":"time"}`)
		defer time.AfterFunc(time.Minute, func() { _ = slow.CloseNow() }).Stop()
		start := time.Now()
		m.run(c, slow, httptest.NewRequestWithContext(t.Context(), "GET", "/", nil))
		if waited := time.Since(start); waited != stream.WriteWait {
			t.Fatalf("closed after %v", waited)
		}
	})
}

// A socket still opening as its app is replaced is closed, and is no part of
// the app that takes its place.
func TestReplacedWhileOpening(t *testing.T) {
	m := New()
	defer m.Close()
	c := m.admit(httptest.NewRecorder(), Access{App: "games"})
	m.Forget("games")
	late := silent(`{"id":1,"do":"time"}`)
	m.run(c, late, httptest.NewRequestWithContext(t.Context(), "GET", "/", nil))
	if code := <-late.code; code != websocket.StatusAbnormalClosure {
		t.Fatalf("closed with %d", code)
	}
	c.unregister()
	fresh := m.admit(httptest.NewRecorder(), Access{App: "games"})
	defer fresh.unregister()
	if fresh.app == c.app || fresh.app.clients != 1 {
		t.Fatalf("the app that took its place has %d connections", fresh.app.clients)
	}
}

// What a page sends while its close is on its way changes nothing about it.
func TestClosingPageIsNotHeard(t *testing.T) {
	c := seated(t, 1).pages[0]
	c.closeAfter(CloseReplaced, "connected again")
	for _, late := range []struct {
		typ websocket.MessageType
		b   []byte
	}{{websocket.MessageText, []byte(`{"id":1,"do":"time"}`)}, {websocket.MessageBinary, carrying(0, pageID{}, 9)}, {websocket.MessageBinary, nil}} {
		if code, reason := c.receive(late.typ, late.b); code != 0 {
			t.Fatalf("closed with %d %s", code, reason)
		}
	}
	if f := <-c.out; f.close != CloseReplaced || len(c.out) != 0 {
		t.Fatalf("the close on its way was %d, with %d after it", f.close, len(c.out))
	}
}
