package gates

// What the person chose for an app: which calls of its turns go, and which
// answers come in, without waiting for them. Until they choose, all of it waits.
// An app names the tools its turns use, and has no way to change or read this.

import (
	"errors"
	"maps"
	"slices"
	"strings"
)

// Choices are the person's for one app.
type Choices struct {
	InApp bool            `json:"inApp,omitempty"` // the app's page may approve calls to the app's own tools
	Flows map[string]Flow `json:"flows,omitempty"` // by a request's Source or, for that one tool, its Tool
}

// Flow is what doesn't wait: calls on their way out, and answers on their way in.
type Flow struct {
	Out bool `json:"out"`
	In  bool `json:"in"`
}

// byChoice is who decided what a choice let through.
const byChoice = "the person's choice"

// Of is what c says of a tool: its own flow, or else its source's, which never
// covers a call that deletes.
func (c Choices) Of(source, tool, effect string) Flow {
	if f, ok := c.Flows[tool]; ok {
		return f
	}
	f := c.Flows[source]
	f.Out = f.Out && effect != "destructive write"
	return f
}

// chosen says whether the person chose that the item doesn't wait. What the
// app wants them to see does, and so does what carries a warning. That a call
// deletes is no surprise where they allowed that tool. The caller holds the lock.
func (b *boxStore) chosen(it *BoxItem) bool {
	r := it.Request
	if it.App == "" || r.Source == "" || slices.ContainsFunc(it.Flags, func(f Flag) bool { return f.Level == "warn" && f.Code != "destructive" }) {
		return false
	}
	f := b.choices[it.App].Of(r.Source, r.Tool, r.Effect)
	if it.Box == "inbox" {
		return f.In
	}
	return f.Out && !r.Origin.Asks
}

// answersIn says whether app's page may approve it. The caller holds the lock.
func (b *boxStore) answersIn(app string, it *BoxItem) bool {
	return b.choices[app].InApp && it.App == app && it.Request.Owner == app && it.Request.Source != ""
}

// AnswersIn is answersIn for a caller without the lock.
func (b *boxStore) AnswersIn(app string, it *BoxItem) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.answersIn(app, it)
}

// choose replaces the choices for app. The caller holds the lock.
func (b *boxStore) choose(app string, c Choices) error {
	was := b.choices
	b.choices = maps.Clone(was)
	if b.choices == nil {
		b.choices = map[string]Choices{}
	}
	if c.InApp || len(c.Flows) > 0 {
		b.choices[app] = c
	} else {
		delete(b.choices, app)
	}
	if err := b.saveRules(b.rules, b.seq["r"]); err != nil {
		b.choices = was
		return err
	}
	b.record("choices changed", map[string]any{"app": app, "inApp": c.InApp, "flows": c.Flows})
	return nil
}

// Choices are the person's for app.
func (s *Server) Choices(app string) Choices {
	s.boxes.mu.Lock()
	defer s.boxes.mu.Unlock()
	c := s.boxes.choices[app]
	c.Flows = maps.Clone(c.Flows)
	return c
}

// Choose has change make the person's choices for app anew. What already waits
// and needn't any more goes on.
func (s *Server) Choose(app string, change func(*Choices)) error {
	if app == "" || app == "shell" || strings.Contains(app, ".") {
		return errors.New("choices are for an installed app")
	}
	b := s.boxes
	b.mu.Lock()
	defer b.mu.Unlock()
	c := b.choices[app]
	if c.Flows = maps.Clone(c.Flows); c.Flows == nil {
		c.Flows = map[string]Flow{}
	}
	change(&c)
	if err := b.choose(app, c); err != nil {
		return err
	}
	for _, it := range b.items {
		if it.App == app && it.Status == "pending" {
			b.applyRules(it)
		}
	}
	b.cond.Broadcast()
	return nil
}
