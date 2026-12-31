package names

import (
	"encoding/json"
	"time"

	"github.com/matapao/ytre/internal/textutil"
)

// What a page asks for, in text. Each request is answered with the number it
// came with, in the order they came.
const (
	doPage   = "page"   // who the page is, by a key it keeps, and its token if it has one
	doListen = "listen" // names to listen to
	doHere   = "here"   // it is here in a namespace, with what it says of itself
	doWho    = "who"    // who is here in a namespace, now and as it changes
	doInvite = "invite" // others may use a namespace of its own
	doEnter  = "enter"  // it may use one it was invited to
	doTime   = "time"   // the time here
)

// ask is a request. Which of the fields it has follows from what it asks for.
type ask struct {
	ID  uint64 `json:"id"`
	Do  string `json:"do"`
	At  string `json:"at"`  // the namespace it is about
	Off bool   `json:"off"` // it no longer listens, is here, follows or gives an invitation

	Key   string `json:"key"`
	Token string `json:"token"`
	New   bool   `json:"new"` // the page was just loaded: whatever had its key before is no more

	Names []string `json:"names"`

	About json.RawMessage `json:"about"` // what the page says of itself
	Keep  float64         `json:"keep"`  // seconds its place is kept while it is away
	Max   int             `json:"max"`   // it takes a place only while fewer than this are here

	Invite string `json:"invite"` // an invitation's secret
}

// do does what a page asks for, and answers it, or says why not. own is
// whether the page may use the app's own names, for a page that says who it is.
func (c *client) do(a *ask, own bool) *refusal {
	switch {
	case a.Do == doPage:
		return c.pageLocked(a, own)
	case a.Do == doTime:
		c.answer(a, map[string]any{"time": time.Now().UnixMilli()})
		return nil
	case c.page == nil:
		return &refusal{"invalid", "a page says who it is first"}
	}
	switch a.Do {
	case doListen:
		if a.Off {
			for _, name := range a.Names {
				c.unlistenLocked(name)
			}
		} else if no := c.listenLocked(a.Names); no != nil {
			return no
		}
		c.answer(a, nil)
		return nil
	case doHere:
		return c.hereLocked(a)
	case doWho:
		return c.whoLocked(a)
	case doInvite:
		return c.inviteLocked(a)
	case doEnter:
		return c.enterLocked(a)
	}
	return &refusal{"invalid", "no such request: " + textutil.Clip(a.Do, 80)}
}
