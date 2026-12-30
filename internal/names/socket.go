package names

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/matapao/indre/group"
	"github.com/matapao/ytre/internal/jsonutil"
	"github.com/matapao/ytre/internal/stream"
)

// errBusy is a message over a traffic limit, which has room again a moment later.
var errBusy = errors.New("too much at once")

// frame is a message to send: text, binary, or the socket's close.
type frame struct {
	typ   websocket.MessageType
	b     []byte
	close websocket.StatusCode
}

// client is one connection of a page.
type client struct {
	m        *Manager
	access   Access
	app      *app
	sock     stream.Socket // set once it is open
	out      chan frame    // what waits to be sent; flowMu is held to add to it
	done     chan struct{}
	gone     sync.Once
	traffic  traffic
	stopping bool // guarded by flowMu

	// The manager's lock guards these.
	page    *page                    // who it is, once it has said so
	scope   string                   // what the names that are the page's own begin with
	own     bool                     // it may use the app's own names
	in      map[*invitation]struct{} // those it gives, and those it came by
	names   map[string]struct{}      // what it listens to
	follows map[*list]struct{}
}

// traffic counts both directions, including each copy in a broadcast. A
// separate limit on queued bytes prevents a slow reader retaining a burst.
type traffic struct {
	since                time.Time
	count, bytes, queued int
}

func (t *traffic) fits(now time.Time, count, n, queued int, limit group.Limit) bool {
	if now.Sub(t.since) >= time.Second {
		t.since, t.count, t.bytes = now, 0, 0
	}
	return limit.Allows(t.count+count, t.bytes+n, t.queued+queued)
}

func (c *client) sharedFits(now time.Time, count, n, queued int) bool {
	return c.app.traffic.fits(now, count, n, queued, group.Installation) && c.m.traffic.fits(now, count, n, queued, group.Host)
}

func (c *client) account(n, queued int) {
	for _, t := range []*traffic{&c.traffic, &c.app.traffic, &c.m.traffic} {
		t.count++
		t.bytes += n
		t.queued += queued
	}
}

func (c *client) charge(n, queued int) bool {
	now := time.Now()
	if !c.traffic.fits(now, 1, n, queued, group.Connection) || !c.sharedFits(now, 1, n, queued) {
		return false
	}
	c.account(n, queued)
	return true
}

func (c *client) release(n int) {
	c.m.flowMu.Lock()
	defer c.m.flowMu.Unlock()
	c.releaseLocked(n)
}

func (c *client) releaseLocked(n int) {
	n = min(n, c.traffic.queued) // end may already have released the whole queue
	c.traffic.queued -= n
	c.app.traffic.queued -= n
	c.m.traffic.queued -= n
}

// fanout reserves shared capacity for all copies before delivering any.
// Only a reader hitting its own limit is slow. A full app or manager
// instead refuses the broadcast to its sender. All targets share an app.
func (m *Manager) fanout(targets []*client, f frame, droppable bool) bool {
	_, ok := m.enqueue(targets, f, droppable)
	return ok
}

// enqueue returns how many copies were queued and whether shared capacity sufficed.
func (m *Manager) enqueue(targets []*client, f frame, droppable bool) (int, bool) {
	m.flowMu.Lock()
	defer m.flowMu.Unlock()
	now, n := time.Now(), len(f.b)
	ready := targets[:0]
	for _, c := range targets {
		if c.stopping || droppable && len(c.out) > behind {
			continue
		}
		if len(c.out) == cap(c.out) || !c.traffic.fits(now, 1, n, n, group.Connection) {
			if !droppable {
				c.stopping = true
				go c.end(CloseBusy, errBusy.Error())
			}
			continue
		}
		ready = append(ready, c)
	}
	total := n * len(ready)
	if len(ready) > 0 && !ready[0].sharedFits(now, len(ready), total, total) {
		return 0, false
	}
	// Each reader appears once, and flowMu excludes other writers, so there is
	// still room in each queue: only its reader changes it, by taking from it.
	for _, c := range ready {
		c.out <- f
		c.account(n, n)
		if f.close != 0 {
			c.stopping = true
		}
	}
	return len(ready), true
}

func (c *client) send(f frame) bool {
	n, ok := c.m.enqueue([]*client{c}, f, false)
	if !ok {
		go c.end(CloseBusy, errBusy.Error())
	}
	return n != 0
}

// text is something the manager says, as JSON.
func text(said any) frame {
	b, _ := json.Marshal(said)
	return frame{typ: websocket.MessageText, b: b}
}

// closeAfter closes the socket once what is queued before it is sent.
func (c *client) closeAfter(code websocket.StatusCode, reason string) {
	c.send(frame{close: code, b: []byte(reason)})
}

// end closes the socket, saying why.
func (c *client) end(code websocket.StatusCode, reason string) {
	c.gone.Do(func() {
		c.m.flowMu.Lock()
		c.stopping = true
		c.releaseLocked(c.traffic.queued)
		close(c.done)
		c.m.flowMu.Unlock()
		if c.sock != nil {
			_ = c.sock.Close(code, reason)
		}
	})
}

func (c *client) writer(ctx context.Context) {
	t := time.NewTicker(stream.KeepAlive)
	defer t.Stop()
	for {
		var err error
		select {
		case f := <-c.out:
			c.release(len(f.b))
			if f.close != 0 {
				c.end(f.close, string(f.b))
				return
			}
			ctx, cancel := context.WithTimeout(ctx, stream.WriteWait)
			err = c.sock.Write(ctx, f.typ, f.b)
			cancel()
		case <-t.C:
			ctx, cancel := context.WithTimeout(ctx, stream.WriteWait)
			err = c.sock.Ping(ctx)
			cancel()
		case <-c.done:
			return
		}
		if err != nil {
			c.end(websocket.StatusGoingAway, "")
			return
		}
	}
}

// reader handles the page's messages until the socket ends, and says how
// to close it.
func (c *client) reader(ctx context.Context) (websocket.StatusCode, string) {
	for {
		typ, msg, err := c.sock.Read(ctx)
		if err != nil {
			return CloseNormal, "" // what the peer did wrong, the library has answered
		}
		if code, reason := c.receive(typ, msg); code != 0 {
			return code, reason
		}
	}
}

// receive enforces the same protocol and budgets on both transports.
func (c *client) receive(typ websocket.MessageType, msg []byte) (websocket.StatusCode, string) {
	c.m.flowMu.Lock()
	closing, fits := c.stopping, c.charge(len(msg), 0)
	c.m.flowMu.Unlock()
	switch {
	case closing:
		return 0, "" // the close on its way says why
	case typ == websocket.MessageText && len(msg) > maxText:
		return CloseTooBig, "text message too large"
	case !fits:
		return CloseBusy, errBusy.Error()
	}
	if typ == websocket.MessageBinary {
		if broken := c.message(msg); broken != nil {
			return ClosePolicy, broken.message
		}
		return 0, ""
	}
	var a ask
	if jsonutil.DecodeCommand(msg, &a) != nil {
		var asked struct{ ID *uint64 }
		if json.Unmarshal(msg, &asked) != nil || asked.ID == nil {
			return ClosePolicy, "a request is a JSON object with its number"
		}
		c.send(text(map[string]any{"re": *asked.ID, "error": "invalid", "message": "not a request that can be read"}))
		return 0, ""
	}
	// The app's lease is taken to compare a token, never inside the manager's lock.
	own := a.Do == doPage && c.access.Own != nil && c.access.Own(a.Token)
	c.m.mu.Lock()
	defer c.m.mu.Unlock()
	if c.m.closed || c.m.apps[c.access.App] != c.app {
		return 0, ""
	}
	if no := c.do(&a, own); no != nil {
		c.send(text(map[string]any{"re": a.ID, "error": no.code, "message": no.message}))
	}
	return 0, ""
}

// answer says that a was done, with what it gives. It says whether the page can
// hear it: a page too far behind is on its way out.
func (c *client) answer(a *ask, with map[string]any) bool {
	if with == nil {
		with = map[string]any{}
	}
	with["re"] = a.ID
	return c.send(text(with))
}

// refuse tells a page that a message on name reached nobody. Nothing says that
// one did.
func (c *client) refuse(name string, no *refusal) {
	c.send(text(map[string]string{"error": no.code, "name": name, "message": no.message}))
}
