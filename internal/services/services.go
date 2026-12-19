// Package services describes the services that come with the program: for
// each, where it is, what it asks the person for, how it signs in and the
// calls it takes, in the form a connection keeps (internal/shell). Any app
// may have one, and the person may add one of their own. A description says
// only where and how: adding it gives nobody access to anything.
package services

import (
	"embed"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/matapao/ytre/internal/graph"
)

//go:embed *.json
var files embed.FS

// Text is a text for people, in each language the interface has.
type Text struct {
	En string `json:"en"`
	Nb string `json:"nb"`
}

// Input is a value the person gives: an ID or a key they have at the service.
type Input struct {
	Name   string `json:"name"`
	Secret bool   `json:"secret,omitempty"`
	Label  Text   `json:"label"`
	Hint   Text   `json:"hint"` // where they find it
}

// Service is one service. BaseURL, Headers, Auth and Nodes are a
// connection's own, and say {name} where an input goes.
type Service struct {
	ID      string                 `json:"-"` // the file's name
	Name    string                 `json:"name"`
	Owner   string                 `json:"owner"` // who runs it
	About   Text                   `json:"about"`
	Inputs  []Input                `json:"inputs,omitempty"`
	BaseURL string                 `json:"base_url"`
	Headers map[string]string      `json:"headers,omitempty"`
	Auth    json.RawMessage        `json:"auth,omitempty"`
	Nodes   map[string]*graph.Node `json:"nodes"`
}

// Asks reports whether the service asks the person for a value by this name.
func (s Service) Asks(name string) bool {
	return slices.ContainsFunc(s.Inputs, func(i Input) bool { return i.Name == name })
}

// Find is the service by its ID. Each call reads its description anew, so
// what one connection does with it is its own.
func Find(id string) (Service, bool) {
	if !slices.Contains(ids(), id) {
		return Service{}, false
	}
	return read(id), true
}

// All is every service, by name.
func All() []Service {
	out := make([]Service, 0, len(ids()))
	for _, id := range ids() {
		out = append(out, read(id))
	}
	slices.SortFunc(out, func(a, b Service) int { return strings.Compare(a.Name, b.Name) })
	return out
}

var ids = sync.OnceValue(func() []string {
	list, err := files.ReadDir(".")
	if err != nil {
		panic(fmt.Errorf("services: %w", err))
	}
	out := make([]string, 0, len(list))
	for _, f := range list {
		out = append(out, strings.TrimSuffix(f.Name(), path.Ext(f.Name())))
	}
	return out
})

// read takes the description compiled in. One that can't be read is a fault
// in the build, which the tests find.
func read(id string) Service {
	b, err := files.ReadFile(id + ".json")
	if err != nil {
		panic(fmt.Errorf("services: %w", err))
	}
	s := Service{ID: id}
	if err := json.Unmarshal(b, &s); err != nil {
		panic(fmt.Errorf("services: %s: %w", id, err))
	}
	return s
}
