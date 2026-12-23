package rooms

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/coder/websocket"

	"github.com/matapao/ytre/internal/stream"
)

func TestRoomFanoutQueue(t *testing.T) {
	m, a := &Manager{}, &appRooms{}
	r := &room{members: map[int]*member{1: {n: 1}, 2: {n: 2}, 3: {n: 3}}}
	attach := func(n int) *client {
		c := &client{m: m, group: a, room: r, me: r.members[n], out: make(chan frame, queued)}
		c.me.c = c
		return c
	}
	sender, reader := attach(1), attach(2) // member 3 is away
	for i := range behind + 2 {
		if err := sender.binary([]byte{7, 0, 1, byte(i)}); err != nil {
			t.Fatal(err)
		}
	}
	// The optional frame at the threshold still fits. The next incurs no
	// charge on the connection, the app or the whole server.
	const accepted = behind + 1
	for _, budget := range []*traffic{&reader.traffic, &a.traffic, &m.traffic} {
		if budget.queued != 4*accepted {
			t.Fatalf("queued bytes = %d, want %d", budget.queued, 4*accepted)
		}
	}
	m.membersLocked(r)
	if len(sender.out) != 1 || len(reader.out) != accepted+1 {
		t.Fatalf("server broadcast queues %d and %d", len(sender.out), len(reader.out))
	}
	for i := range accepted {
		f := <-reader.out
		if f.typ != websocket.MessageBinary || !bytes.Equal(f.b, []byte{7, 1, 1, byte(i)}) {
			t.Fatalf("wrong sender or order at %d", i)
		}
		reader.release(len(f.b))
	}
	notice, copyOfNotice := <-sender.out, <-reader.out
	if notice.typ != websocket.MessageText || copyOfNotice.typ != notice.typ || !bytes.Equal(notice.b, copyOfNotice.b) {
		t.Fatal("membership event did not reach both readers")
	}
	sender.release(len(notice.b))
	reader.release(len(copyOfNotice.b))
	if m.traffic.queued != 0 || a.traffic.queued != 0 || reader.traffic.queued != 0 || sender.traffic.queued != 0 {
		t.Fatal("drained frames still charged")
	}
}

// still is a page that sends one message and then takes nothing: each write
// to it waits until its socket closes, or its time is up.
type still struct {
	first []byte
	code  chan websocket.StatusCode
	done  chan struct{}
	once  sync.Once
}

func (s *still) Read(context.Context) (websocket.MessageType, []byte, error) {
	if b := s.first; b != nil {
		s.first = nil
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
	m, addr := serve(t)
	host := dial(t, addr)
	room := opened(t, host, nil)
	host.send(TypeJoin, map[string]string{"room": room.Room, "owner": room.Owner})
	host.next(TypeWelcome)
	host.next(TypeMembers)

	c := m.admit(httptest.NewRecorder(), "games", origin, nil)
	defer c.unregister()
	page := &still{code: make(chan websocket.StatusCode, 1), done: make(chan struct{})}
	page.first, _ = json.Marshal(newEvent("/page", TypeJoin, map[string]string{"room": room.Room, "invite": room.Invite}))
	ran := make(chan struct{})
	go func() {
		defer close(ran)
		m.run(c, page, httptest.NewRequestWithContext(t.Context(), "GET", "/", nil))
	}()
	host.next(TypeMembers)
	m.mu.Lock()
	resume := c.me.resume
	m.mu.Unlock()
	for range queued + 1 {
		host.send(TypeSend, 1)
	}
	if code := <-page.code; code != CloseBusy {
		t.Fatalf("closed with %d", code)
	}
	<-ran
	back := dial(t, addr)
	back.send(TypeJoin, map[string]string{"room": room.Room, "resume": resume})
	if _, w := back.next(TypeWelcome); w.You.N != 2 {
		t.Fatalf("came back as %d", w.You.N)
	}
}

// A page that takes nothing of one message is closed after 10 seconds.
func TestStillPageIsClosed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := New()
		defer m.Close()
		c := m.admit(httptest.NewRecorder(), "games", origin, nil)
		defer c.unregister()
		page := &still{code: make(chan websocket.StatusCode, 1), done: make(chan struct{})}
		page.first, _ = json.Marshal(newEvent("/page", TypeTime, nil))
		defer time.AfterFunc(time.Minute, func() { _ = page.CloseNow() }).Stop()
		start := time.Now()
		m.run(c, page, httptest.NewRequestWithContext(t.Context(), "GET", "/", nil))
		if waited := time.Since(start); waited != stream.WriteWait {
			t.Fatalf("closed after %v", waited)
		}
	})
}
