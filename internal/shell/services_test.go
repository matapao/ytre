package shell

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/matapao/ytre/internal/graph"
	"github.com/matapao/ytre/internal/services"
)

// The person adds a service that comes with the program, gives what it asks
// for and never sees it again, and lets an app use it.
func TestAddService(t *testing.T) {
	e := newShell(t)
	add := func(body string, status int) connView {
		t.Helper()
		res, text := e.do("POST", "/shell/connectors", body, nil)
		if res.StatusCode != status {
			t.Fatalf("%s: %d %s", body, res.StatusCode, text)
		}
		var v connView
		_ = json.Unmarshal([]byte(text), &v)
		return v
	}
	weather := add(`{"service":"met-norway"}`, 200)
	if weather.App != yours || weather.Service != "met-norway" || !weather.Enabled || weather.Title == "" || len(weather.Tools) != 2 {
		t.Errorf("added %+v", weather)
	}
	add(`{"service":"met-norway"}`, 409)
	add(`{"service":"nothing"}`, 404)
	add(`{"service":"outlook"}`, 400)
	add(`{"service":"outlook","inputs":{"client_id":" "}}`, 400)
	mail := add(`{"service":"outlook","inputs":{"client_id":"the-client"}}`, 200)
	if mail.Grant != "code" || mail.SignedIn || !slices.Equal(mail.Filled, []string{"client_id"}) {
		t.Errorf("added %+v", mail)
	}
	if b, _ := json.Marshal(mail); strings.Contains(string(b), "the-client") {
		t.Error("a value came back")
	}
	// A second account is another connection.
	if again := add(`{"service":"outlook","inputs":{"client_id":"other"}}`, 200); again.ID == mail.ID {
		t.Error("the second account took the first one's place")
	}
	at, err := e.s.registry.SignIn(t.Context(), yours, mail.ID)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(at)
	if u.Host != "login.microsoftonline.com" || u.Query().Get("client_id") != "the-client" || !strings.HasPrefix(u.Query().Get("redirect_uri"), "http://localhost:") {
		t.Errorf("signs in at %s", at)
	}
	if e.s.registry.Lets(yours+"."+weather.ID, "demo") {
		t.Error("an app may use it unasked")
	}
	if _, err := e.s.registry.SetApps(yours, weather.ID, []string{"demo"}, nil, weather.Revision); err != nil {
		t.Fatal(err)
	}
	_, shared := e.s.registry.forApp("demo")
	if len(shared) != 1 || shared[0].Service != "met-norway" {
		t.Errorf("the app sees %+v", shared)
	}
}

// Any app sees what comes with the program and may have one as its own. What
// the connection is comes from the description, whatever the app says.
func TestServiceOfAnApp(t *testing.T) {
	e := newShell(t)
	res, text := e.do("GET", "/shell/services", "", e.as("demo", nil))
	var list struct{ Services []serviceView }
	if err := json.Unmarshal([]byte(text), &list); err != nil || res.StatusCode != 200 || len(list.Services) != len(services.All()) {
		t.Fatalf("services: %d %s", res.StatusCode, text)
	}
	for _, v := range list.Services {
		if v.ID == "fiken" && (v.Grant != "code" || v.Returns != "http://127.0.0.1:47823/callback" || len(v.Inputs) != 1) {
			t.Errorf("fiken: %+v", v)
		}
	}
	post := func(path, body string, status int) connView {
		t.Helper()
		res, text := e.do("POST", path, body, e.as("demo", nil))
		if res.StatusCode != status {
			t.Fatalf("%s: %d %s", body, res.StatusCode, text)
		}
		var v connView
		_ = json.Unmarshal([]byte(text), &v)
		return v
	}
	v := post("/shell/connections", `{"app":"demo","id":"mine","service":"brreg","enabled":true,"kind":"mcp","url":"https://example.invalid",
		"base_url":"https://example.invalid","headers":{"X-Key":"x"},"auth":{"tokenUrl":"https://example.invalid"},
		"nodes":{"mine":{"behind":{"call":{"path":"/"}}}}}`, 200)
	if v.Kind != "http" || v.BaseURL != "https://data.brreg.no" || v.URL != "" || v.Grant != "" || len(v.Headers) != 0 ||
		slices.ContainsFunc(v.Tools, func(c connTool) bool { return c.Name == "mine" }) {
		t.Errorf("the app's words counted: %+v", v)
	}
	post("/shell/connections", `{"app":"demo","id":"x","service":"nothing"}`, 400)
	post("/shell/connections", `{"app":"demo","id":"x","service":"brreg","inputs":{"key":"x"}}`, 400)
	post("/shell/connections/demo/mine/headers", `{"headers":{"X-Key":"x"}}`, 400)
	post("/shell/connections/demo/mine/inputs", `{"inputs":{"key":"x"}}`, 400)
	post("/shell/connectors", `{"service":"kartverket"}`, 404)
	// An update without these keeps the connection, and leaves it alone.
	r := e.s.registry
	before := r.conns["demo.mine"]
	if again, _, err := readRegistry(r.file); err != nil || again.conns["demo.mine"].Generation != before.Generation {
		t.Errorf("changed on reopening: %v", err)
	}
}

// Each call of each service can be made, and stays at the service's address.
func TestServiceCalls(t *testing.T) {
	e := newShell(t)
	for _, s := range services.All() {
		inputs := map[string]string{}
		for _, i := range s.Inputs {
			inputs[i.Name] = "fixture"
		}
		v, err := e.s.addService(s.ID, inputs)
		if err != nil {
			t.Fatalf("%s: %v", s.ID, err)
		}
		if len(v.Tools) != len(s.Nodes) {
			t.Errorf("%s: %d tools of %d", s.ID, len(v.Tools), len(s.Nodes))
		}
		for _, tool := range v.Tools {
			args := map[string]any{}
			fields, _ := tool.InputSchema["properties"].(map[string]any)
			required, _ := tool.InputSchema["required"].([]any)
			for _, name := range required {
				key, _ := name.(string)
				field, _ := fields[key].(map[string]any)
				args[key] = sample(t, field)
			}
			n := e.s.g.Node(tool.GraphName)
			req, err := e.s.g.Plan(n, args)
			if err != nil {
				t.Errorf("%s %s: %v", s.ID, tool.Name, err)
				continue
			}
			at, _ := req.Payload["url"].(string)
			if !strings.HasPrefix(at, graph.DisplayEndpoint(s.BaseURL)+"/") || strings.ContainsAny(at, "{}") {
				t.Errorf("%s %s goes to %s", s.ID, tool.Name, at)
			}
			if n.ReadOnly() != (req.Effect == "read") {
				t.Errorf("%s %s: marked %v, is a %s", s.ID, tool.Name, n.ReadOnly(), req.Effect)
			}
		}
	}
}

// sample is a value a schema takes.
func sample(t *testing.T, schema map[string]any) any {
	t.Helper()
	if v, ok := schema["default"]; ok {
		return v
	}
	if v, ok := schema["enum"].([]any); ok {
		return v[0]
	}
	switch schema["type"] {
	case "integer", "number":
		return json.Number("1")
	case "boolean":
		return true
	case "array":
		return []any{}
	case "object":
		out := map[string]any{}
		fields, _ := schema["properties"].(map[string]any)
		required, _ := schema["required"].([]any)
		for _, name := range required {
			key, _ := name.(string)
			field, _ := fields[key].(map[string]any)
			out[key] = sample(t, field)
		}
		if message, ok := fields["toRecipients"]; ok && message != nil { // Outlook's message needs one to send to and a text
			out["toRecipients"] = []any{map[string]any{"emailAddress": map[string]any{"address": "a@example.invalid"}}}
			out["body"] = map[string]any{"content": "x"}
		}
		return out
	}
	return "AAAA"
}

// The description that came with this version takes the old one's place, and
// what the person gave and allowed stays.
func TestServiceRefreshed(t *testing.T) {
	e := newShell(t)
	r := e.s.registry
	v, err := e.s.addService("fiken", map[string]string{"client_id": "kept"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.SetApps(yours, v.ID, []string{"demo"}, nil, v.Revision); err != nil {
		t.Fatal(err)
	}
	old := *r.conns[yours+"."+v.ID]
	gone := old
	gone.ID, gone.Service, gone.Names = "gone", "gone", "gone"
	old.BaseURL, old.Nodes, old.Token = "https://example.invalid", nil, &token{Access: "fixture"}
	b, err := json.Marshal([]*connection{&old, &gone})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(r.file, b, 0o600); err != nil {
		t.Fatal(err)
	}
	again, _, err := readRegistry(r.file)
	if err != nil {
		t.Fatal(err)
	}
	c := again.conns[old.client()]
	if c.BaseURL != "https://api.fiken.no/api/v2" || len(c.Nodes) == 0 || c.Generation == old.Generation {
		t.Errorf("kept the old description: %s, %d calls", c.BaseURL, len(c.Nodes))
	}
	if c.Inputs["client_id"] != "kept" || c.Token == nil || !slices.Equal(c.Apps, []string{"demo"}) || c.Names != old.Names {
		t.Errorf("lost what the person gave: %+v", c)
	}
	if c := again.conns[gone.client()]; c == nil || c.Generation != gone.Generation || len(c.Nodes) != len(gone.Nodes) {
		t.Error("a service that no longer comes with the program was changed")
	}
}

// A service is told which program calls it, unless the connection says.
func TestServiceToldWhoCalls(t *testing.T) {
	e := newShell(t)
	got := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got <- r.UserAgent()
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	e.connect(t, nil, srv.URL)
	for _, want := range []string{agent(), "own"} {
		if _, err := e.callMe(t); err != nil {
			t.Fatal(err)
		}
		if said := <-got; said != want {
			t.Errorf("said %q, not %q", said, want)
		}
		if _, err := e.s.registry.Change("demo", "acct", "headers", map[string]string{"user-agent": "own"}, nil); err != nil {
			t.Fatal(err)
		}
	}
}
