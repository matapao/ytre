package names

import (
	"crypto/sha256"
	"time"
)

// invitation lets the pages that have its secret in to one namespace, whose
// names belong to the page that gives it.
type invitation struct {
	at    string
	hash  [sha256.Size]byte
	in    map[*client]struct{} // those that give it, and those it let in
	empty time.Time            // since when there is none; zero while there is one
}

// secret says whether s is one a page made: 16 bytes in base64url.
func secret(s string) bool { return len(s) == 22 && word(s) }

// inviteLocked is a page that lets others in to a namespace of its own: those
// that have the secret it made. It says so again after its connection broke.
// With off it no longer does, and the invitation lasts for those it let in.
func (c *client) inviteLocked(a *ask) *refusal {
	if wordsOf(a.At, false) == nil || !secret(a.Invite) {
		return &refusal{"invalid", "an invitation has a namespace, and a secret of 22 characters"}
	}
	if !c.ownsLocked(a.At) {
		return &refusal{"forbidden", "a page invites to names of its own alone"}
	}
	hash := sha256.Sum256([]byte(a.Invite))
	inv := c.app.invitations[hash]
	if inv != nil && inv.at != a.At {
		return &refusal{"invalid", "that secret is another invitation's"}
	}
	if a.Off {
		if _, has := c.in[inv]; has {
			c.outLocked(inv)
		}
		c.answer(a, nil)
		return nil
	}
	if inv == nil {
		if len(c.app.invitations) >= appInvitations || c.m.invitations >= totalInvitations {
			return &refusal{"limit", "no more invitations now"}
		}
		inv = &invitation{at: a.At, hash: hash, in: map[*client]struct{}{}}
	}
	return c.inLocked(a, inv)
}

// enterLocked lets a page in to a namespace by an invitation to it.
func (c *client) enterLocked(a *ask) *refusal {
	inv := c.app.invitations[sha256.Sum256([]byte(a.Invite))]
	if inv == nil || inv.at != a.At {
		return &refusal{"gone", "that invitation is over"}
	}
	return c.inLocked(a, inv)
}

func (c *client) inLocked(a *ask, inv *invitation) *refusal {
	if _, has := c.in[inv]; !has && len(c.in) >= pageInvitations {
		return &refusal{"limit", "too many invitations for one page"}
	}
	if !c.answer(a, nil) {
		return nil
	}
	if c.app.invitations[inv.hash] == nil {
		c.app.invitations[inv.hash] = inv
		c.m.invitations++
	}
	c.in[inv], inv.in[c] = struct{}{}, struct{}{}
	inv.empty = time.Time{}
	return nil
}

// outLocked is a page that no longer gives inv, or lost its connection and may
// come back by it.
func (c *client) outLocked(inv *invitation) {
	delete(c.in, inv)
	if delete(inv.in, c); len(inv.in) == 0 {
		inv.empty = time.Now()
	}
}

// overLocked ends an invitation. Those it let in are gone.
func (m *Manager) overLocked(a *app, inv *invitation) {
	delete(a.invitations, inv.hash)
	m.invitations--
}
