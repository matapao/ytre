package services

import (
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/matapao/ytre/internal/graph"
)

var named = regexp.MustCompile(`\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// Every description says what it is in both languages, calls one https
// address, asks for exactly the values it uses, and marks as reading only
// what can't change anything.
func TestDescriptions(t *testing.T) {
	all := All()
	if len(all) == 0 {
		t.Fatal("no services")
	}
	for _, s := range all {
		t.Run(s.ID, func(t *testing.T) {
			if graph.Canon(s.ID) == "" || s.Name == "" || s.Owner == "" || len(s.Nodes) == 0 {
				t.Errorf("incomplete: %q %q", s.Name, s.Owner)
			}
			if !strings.HasPrefix(s.BaseURL, "https://") || graph.ValidateAddress(s.BaseURL) != nil || named.MatchString(s.BaseURL) {
				t.Errorf("address %q", s.BaseURL)
			}
			texts := []Text{s.About}
			used := string(s.Auth)
			for _, v := range s.Headers {
				used += v
			}
			wants := map[string]bool{}
			for _, m := range named.FindAllStringSubmatch(used, -1) {
				wants[m[1]] = true
			}
			var auth struct{ ClientSecret, RefreshToken string }
			if len(s.Auth) > 0 {
				if err := json.Unmarshal(s.Auth, &auth); err != nil {
					t.Fatal(err)
				}
			}
			for _, secret := range []string{auth.ClientSecret, auth.RefreshToken} {
				if secret != "" {
					wants[secret] = true
				}
			}
			for _, i := range s.Inputs {
				texts = append(texts, i.Label, i.Hint)
				if !wants[i.Name] || !s.Asks(i.Name) {
					t.Errorf("asks for %q, which it doesn't use", i.Name)
				}
				delete(wants, i.Name)
			}
			if len(wants) > 0 {
				t.Errorf("uses %v without asking", slices.Collect(maps.Keys(wants)))
			}
			for _, x := range texts {
				if x.En == "" || x.Nb == "" {
					t.Errorf("a text in one language: %+v", x)
				}
			}
			for name, n := range s.Nodes {
				if n.Title == "" || n.Description == "" || n.InputSchema["type"] != "object" || !n.ReadOnly() && n.Annotations["readOnlyHint"] != false {
					t.Errorf("%s is incomplete", name)
				}
				var call struct {
					Method string   `json:"method"`
					Path   string   `json:"path"`
					Query  []string `json:"query"`
				}
				if n.Behind == nil || json.Unmarshal(n.Behind.Call, &call) != nil || !strings.HasPrefix(call.Path, "/") {
					t.Errorf("%s has no call", name)
					continue
				}
				if n.ReadOnly() && call.Method != "GET" {
					t.Errorf("%s reads with %s", name, call.Method)
				}
				fields, _ := n.InputSchema["properties"].(map[string]any)
				path := named.FindAllStringSubmatch(call.Path, -1)
				for _, m := range path {
					call.Query = append(call.Query, m[1])
				}
				for _, q := range call.Query {
					if fields[q] == nil {
						t.Errorf("%s sends %q, which its schema doesn't have", name, q)
					}
				}
			}
		})
	}
}

// A description belongs to whoever asked for it.
func TestFindAnew(t *testing.T) {
	a, ok := Find("met-norway")
	if !ok {
		t.Fatal("missing")
	}
	a.Nodes["get_forecast"].Title = "changed"
	if b, _ := Find("met-norway"); b.Nodes["get_forecast"].Title == "changed" {
		t.Error("two callers share a description")
	}
	for _, id := range []string{"", "nothing", "../services", "met-norway.json"} {
		if _, ok := Find(id); ok {
			t.Errorf("found %q", id)
		}
	}
}
