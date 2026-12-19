package shell

// The services that come with the program (internal/services), as anyone may
// have them: the person adds one to their own in Settings and lets apps use
// it, or an app registers one as its own. Either way the connection says
// which service it is, and gets its address, its calls and how it signs in
// from the description that came with the program, never from the caller. An
// update's description takes the place of the old one as the shell starts.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/matapao/ytre/internal/identity"
	"github.com/matapao/ytre/internal/services"
)

var errAlreadyAdded = errors.New("it is added already")

// describe makes the connection what its service's description says. The
// title and the values the person gave stay.
func (c *connection) describe() error {
	if c.Service == "" {
		return nil
	}
	s, ok := services.Find(c.Service)
	if !ok {
		return fmt.Errorf("no service %q comes with the program", c.Service)
	}
	var auth *authSpec
	if len(s.Auth) > 0 {
		if err := json.Unmarshal(s.Auth, &auth); err != nil {
			return err
		}
	}
	if c.Title == "" {
		c.Title = s.Name
	}
	for name := range c.Inputs {
		if !s.Asks(name) {
			return fmt.Errorf("%s asks for no %q", s.Name, name)
		}
	}
	c.Kind, c.URL, c.BaseURL, c.Headers, c.Nodes, c.Auth = "http", "", s.BaseURL, s.Headers, s.Nodes, auth
	return nil
}

// refresh takes the description that came with this version. A service that
// no longer comes with the program stays as it was kept.
func (c *connection) refresh() {
	s, ok := services.Find(c.Service)
	if !ok {
		return
	}
	next := *c
	next.Inputs = maps.Clone(c.Inputs)
	maps.DeleteFunc(next.Inputs, func(name, _ string) bool { return !s.Asks(name) })
	if next.describe() != nil || bytes.Equal(next.described(), c.described()) {
		return
	}
	next.Generation = randID()
	*c = next
}

func (c *connection) described() []byte {
	b, _ := json.Marshal([]any{c.Kind, c.URL, c.BaseURL, c.Headers, c.Nodes, c.Auth, c.Inputs})
	return b
}

// agent is how the program says what it is to a service it calls.
func agent() string {
	if identity.This.Site == "" {
		return identity.This.Name
	}
	return identity.This.Name + " (" + identity.This.Site + ")"
}

// addService adds a service that comes with the program to the person's own,
// on, with every value it asks for.
func (s *shell) addService(id string, inputs map[string]string) (connView, error) {
	found, ok := services.Find(id)
	if !ok {
		return connView{}, errNotFound
	}
	c := &connection{App: yours, Service: id, Enabled: true, Inputs: map[string]string{}}
	for _, i := range found.Inputs {
		v := strings.TrimSpace(inputs[i.Name])
		if v == "" {
			return connView{}, fmt.Errorf("%s needs its %s", found.Name, i.Label.En)
		}
		c.Inputs[i.Name] = v
	}
	r := s.registry
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(found.Inputs) == 0 {
		// Without an account, a second one would be the same.
		for _, have := range r.conns {
			if have.App == yours && have.Service == id {
				return connView{}, errAlreadyAdded
			}
		}
	}
	c.ID = r.freeConnectorLocked(id)
	return r.putLocked(c)
}

// serviceView is a service that comes with the program, before anyone has it.
type serviceView struct {
	ID      string           `json:"id"`
	Name    string           `json:"name"`
	Owner   string           `json:"owner"`
	About   services.Text    `json:"about"`
	BaseURL string           `json:"base_url"`
	Inputs  []services.Input `json:"inputs"`
	Grant   string           `json:"grant,omitempty"` // how it signs in, where it does
	// Returns: the address the service sends the person back to, where they
	// have to give it to the service beforehand.
	Returns string     `json:"returns,omitempty"`
	Tools   []connTool `json:"tools"`
}

func serviceViews() []serviceView {
	out := []serviceView{}
	for _, s := range services.All() {
		c := connection{Service: s.ID}
		if c.describe() != nil {
			continue
		}
		v := serviceView{ID: s.ID, Name: s.Name, Owner: s.Owner, About: s.About, BaseURL: s.BaseURL, Inputs: s.Inputs, Tools: []connTool{}}
		if v.Inputs == nil {
			v.Inputs = []services.Input{}
		}
		if a := c.Auth; a != nil {
			v.Grant = a.grant()
			if a.RedirectPort != 0 {
				v.Returns = "http://127.0.0.1:" + strconv.Itoa(a.RedirectPort) + "/callback"
			}
		}
		for _, name := range slices.Sorted(maps.Keys(s.Nodes)) {
			n := s.Nodes[name]
			v.Tools = append(v.Tools, connTool{Name: name, Title: n.Title, Description: n.Description, InputSchema: n.InputSchema, Annotations: n.Annotations})
		}
		out = append(out, v)
	}
	return out
}

// serviceRoutes: GET /shell/services, {services}: those that come with the
// program, for the person and for any app.
func (s *shell) serviceRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /shell/services", s.guard(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]any{"services": serviceViews()})
	}))
}
