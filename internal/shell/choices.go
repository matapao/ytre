package shell

// What an app's turns may do without asking, as the person sees and chooses it
// (internal/gates/choices.go). An app has no route to it.

import (
	"cmp"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/matapao/ytre/internal/gates"
	"github.com/matapao/ytre/internal/graph"
)

// usedSource is a source of tools an app's turns may use, with what doesn't
// wait: a service, or the app's own operations.
type usedSource struct {
	Key  string `json:"key"`
	Name string `json:"name,omitempty"` // empty for the app's own operations
	Own  bool   `json:"own"`            // the app's own, not one shared with it
	gates.Flow
	Tools []usedTool `json:"tools"`
}

type usedTool struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Effect      string `json:"effect"`
	gates.Flow
	Suggested *gates.Flow `json:"suggested,omitempty"` // for a tool of the app's own
}

// suggestion is what an app's maker suggests waits for the person.
type suggestion string

var suggestions = map[suggestion]gates.Flow{
	"both": {}, "send": {In: true}, "answer": {Out: true}, "nothing": {Out: true, In: true},
}

// suggests is what is suggested for the app's operation or service name: what
// its maker says, or else that only what changes something waits, on its way
// out. That a call which deletes goes unasked is never suggested.
func (app *AppInfo) suggests(name, effect string) *gates.Flow {
	f, ok := suggestions[app.Approvals[name]]
	if !ok {
		f = gates.Flow{Out: effect == "read", In: true}
	}
	f.Out = f.Out && effect != "destructive write"
	return &f
}

// appChoices is an app with what its turns can use and what the person chose.
type appChoices struct {
	ID           string       `json:"id"`
	Name         string       `json:"name"`
	Installation string       `json:"installation,omitempty"`
	InApp        bool         `json:"inApp"`
	Sources      []usedSource `json:"sources"`
}

func (s *shell) choicesOf(app AppInfo) appChoices {
	c := s.srv.Choices(app.ID)
	return appChoices{ID: app.ID, Name: app.Name, Installation: metaOf(s.data, app.ID).Installation, InApp: c.InApp, Sources: s.usedSources(app, c)}
}

// usedSources are what the app's turns can name now.
func (s *shell) usedSources(app AppInfo, c gates.Choices) []usedSource {
	out := []usedSource{}
	add := func(source, name string, own bool, tools []usedTool) {
		for i := range tools {
			tools[i].Flow = c.Of(source, tools[i].Key, tools[i].Effect)
		}
		out = append(out, usedSource{Key: source, Name: name, Own: own, Flow: c.Of(source, "", ""), Tools: tools})
	}
	host := s.appHost(app.ID)
	var source string
	var tools []usedTool
	for i := range app.operations {
		op := &app.operations[i]
		t := usedTool{Name: cmp.Or(op.Title, op.Name), Description: op.Description, Effect: op.Effect()}
		t.Suggested = app.suggests(op.Name, t.Effect)
		source, t.Key = graph.OperationSource(host, op.Tool(app.ID))
		tools = append(tools, t)
	}
	if len(tools) > 0 {
		add(source, "", true, tools)
	}
	_, installation, _ := strings.Cut(host, ".")
	clients := s.g.ClientNodes()
	for _, client := range slices.Sorted(maps.Keys(clients)) {
		nodes := clients[client]
		if _, allowed := s.turns.toolGrant(nodes[0], app.ID); !allowed {
			continue
		}
		owner, _ := s.g.Owner(nodes[0])
		tools := make([]usedTool, 0, len(nodes))
		for _, n := range nodes {
			t := usedTool{Name: cmp.Or(n.Title, n.Name), Description: n.Description, Effect: graph.EffectOf(n)}
			if owner == app.ID {
				t.Suggested = app.suggests(strings.TrimPrefix(client, app.ID+"."), t.Effect)
			}
			source, t.Key = s.g.SourceOf(n, app.ID, installation)
			tools = append(tools, t)
		}
		if c := s.g.Client(client); c != nil && source != "" {
			add(source, c.Service(), owner == app.ID, tools)
		}
	}
	return out
}

// choiceRoutes: the person's, here and on a device that manages the computer.
//
//   - GET /shell/choices: {apps}, each app with something its turns can use.
//   - GET /shell/apps/{id}/choices: one app, {id, name, installation, inApp,
//     sources}.
//   - PUT /shell/apps/{id}/choices: {inApp?}, whether the app's page may answer
//     for its own tools; {out?, in?} with the key of a source or a tool, or with
//     all, for every source there is now; or {suggested: true}, which chooses
//     what is suggested for each tool of the app's own. It answers as GET does.
func (s *shell) choiceRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /shell/choices", s.guard(personOnly(func(w http.ResponseWriter, _ *http.Request) {
		apps := []appChoices{}
		for _, app := range s.Apps() {
			if v := s.choicesOf(app); len(v.Sources) > 0 {
				apps = append(apps, v)
			}
		}
		writeJSON(w, 200, map[string]any{"apps": apps})
	})))
	mux.HandleFunc("GET /shell/apps/{id}/choices", s.guard(personOnly(func(w http.ResponseWriter, r *http.Request) {
		app, ok := s.installed(r.PathValue("id"))
		if !ok {
			writeJSON(w, 404, map[string]any{"error": "no such app"})
			return
		}
		writeJSON(w, 200, s.choicesOf(app))
	})))
	mux.HandleFunc("PUT /shell/apps/{id}/choices", s.guard(personOnly(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			InApp     *bool  `json:"inApp"`
			Suggested bool   `json:"suggested"`
			Key       string `json:"key"`
			All       bool   `json:"all"`
			Out       *bool  `json:"out"`
			In        *bool  `json:"in"`
		}
		if !readObject(w, r, 1<<16, &body) {
			return
		}
		flows := body.Out != nil || body.In != nil
		if flows != (body.All || body.Key != "") || body.All && body.Key != "" || flows && body.Suggested || !flows && !body.Suggested && body.InApp == nil {
			writeJSON(w, 400, map[string]any{"error": `the body has "inApp", "suggested", or "out" and "in" with a "key" or "all"`})
			return
		}
		// An app that is replaced meanwhile starts with nothing chosen.
		lockedReply(w, &revMu, func() (int, any) {
			app, ok := s.installed(r.PathValue("id"))
			if !ok {
				return 404, errors.New("no such app")
			}
			if of := r.Header.Get("X-WebApps-Installation"); of != "" && of != metaOf(s.data, app.ID).Installation {
				return 409, errors.New("the app has changed")
			}
			found, sources := !flows, s.usedSources(app, gates.Choices{})
			err := s.srv.Choose(app.ID, func(c *gates.Choices) {
				if body.InApp != nil {
					c.InApp = *body.InApp
				}
				if body.Suggested {
					takeSuggested(c, sources)
				}
				if flows {
					found = setFlows(c, sources, body.Key, body.Out, body.In)
				}
			})
			switch {
			case err != nil:
				return 500, err
			case !found:
				return 409, errors.New("that service or tool has changed")
			}
			return 200, s.choicesOf(app)
		})
	})))
}

// setFlows puts out and in, where given, on what key names of sources, or on
// every source when it is "". Named by its key, a source decides for all of its
// tools anew. Otherwise a tool with a flow of its own keeps it. One that does
// as its source has none. Flows of what is no longer there go.
func setFlows(c *gates.Choices, sources []usedSource, key string, out, in *bool) (found bool) {
	change := func(f gates.Flow) gates.Flow {
		found = true
		if out != nil {
			f.Out = *out
		}
		if in != nil {
			f.In = *in
		}
		return f
	}
	next := map[string]gates.Flow{}
	for _, u := range sources {
		f := c.Of(u.Key, "", "")
		if key == "" || key == u.Key {
			f = change(f)
		}
		if f != (gates.Flow{}) {
			next[u.Key] = f
		}
		for _, t := range u.Tools {
			f, own := c.Flows[t.Key]
			own = own && key != u.Key
			if key == t.Key {
				f, own = change(c.Of(u.Key, t.Key, t.Effect)), true
			}
			if own && f != (gates.Choices{Flows: next}).Of(u.Key, "", t.Effect) {
				next[t.Key] = f
			}
		}
	}
	if found {
		c.Flows = next
	}
	return found
}

// takeSuggested chooses what is suggested for each tool of the app's own, one
// by one, so that a tool which comes later waits.
func takeSuggested(c *gates.Choices, sources []usedSource) {
	if c.Flows == nil {
		c.Flows = map[string]gates.Flow{}
	}
	for _, u := range sources {
		if !u.Own {
			continue
		}
		delete(c.Flows, u.Key)
		for _, t := range u.Tools {
			if delete(c.Flows, t.Key); *t.Suggested != (gates.Flow{}) {
				c.Flows[t.Key] = *t.Suggested
			}
		}
	}
}
