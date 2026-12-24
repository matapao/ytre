package shell

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/matapao/ytre/internal/gates"
	"github.com/matapao/ytre/internal/graph"
)

// allow is the person allowing all that app uses now, both ways.
func (e *shellEnv) allow(app string) {
	e.t.Helper()
	if res, b := e.do("PUT", "/shell/apps/"+app+"/choices", `{"all":true,"out":true,"in":true}`, nil); res.StatusCode != 200 {
		e.t.Fatalf("allowing %s: %d %s", app, res.StatusCode, b)
	}
}

type choicesView struct {
	InApp   bool
	Sources []struct {
		Key, Name string
		Own       bool
		Out, In   bool
		Tools     []struct {
			Key, Name, Effect, Description string
			Out, In                        bool
			Suggested                      *gates.Flow
		}
	}
}

func (e *shellEnv) choices(method, app, body string) choicesView {
	e.t.Helper()
	res, b := e.do(method, "/shell/apps/"+app+"/choices", body, nil)
	var v choicesView
	if res.StatusCode != 200 || json.Unmarshal([]byte(b), &v) != nil {
		e.t.Fatalf("%s %s: %d %s", method, body, res.StatusCode, b)
	}
	return v
}

// The person sees each source an app has, its own and lent, and chooses for all
// of one or for one tool. The app itself reaches none of it.
func TestChoicesAreThePersons(t *testing.T) {
	e := newShell(t)
	installNotes(t, e)
	own := e.choices("GET", "notes", "")
	if len(own.Sources) != 1 || own.Sources[0].Name != "" || !own.Sources[0].Own || own.InApp || len(own.Sources[0].Tools) == 0 {
		t.Fatalf("%+v", own)
	}
	source := own.Sources[0]
	if source.Out || source.In || source.Tools[0].Out || source.Tools[0].In {
		t.Fatalf("something is allowed from the start: %+v", source)
	}
	for _, method := range []string{"GET", "PUT"} {
		if res, _ := e.do(method, "/shell/apps/notes/choices", `{"inApp":true}`, e.as("notes", nil)); res.StatusCode < 400 {
			t.Fatalf("the app reached its choices with %s: %d", method, res.StatusCode)
		}
	}
	if v := e.choices("PUT", "notes", `{"key":"`+source.Key+`","out":true}`); !v.Sources[0].Out || v.Sources[0].In || !v.Sources[0].Tools[0].Out {
		t.Fatalf("%+v", v)
	}
	// One tool's own choice stays when the rest is allowed, and goes when it says the same.
	tool := source.Tools[0].Key
	e.choices("PUT", "notes", `{"key":"`+tool+`","out":false}`)
	if v := e.choices("PUT", "notes", `{"all":true,"out":true,"in":true}`); !v.Sources[0].Out || v.Sources[0].Tools[0].Out {
		t.Fatalf("a tool's own choice was lost: %+v", v)
	}
	e.choices("PUT", "notes", `{"key":"`+tool+`","out":true,"in":true}`)
	if flows := e.s.srv.Choices("notes").Flows; len(flows) != 1 {
		t.Fatalf("choices that say the same are kept: %v", flows)
	}
	if v := e.choices("PUT", "notes", `{"inApp":true}`); !v.InApp || !v.Sources[0].In {
		t.Fatalf("%+v", v)
	}
	for body, code := range map[string]int{
		`{}`:                                400,
		`{"out":true}`:                      400,
		`{"key":"x"}`:                       400,
		`{"key":"x","out":true}`:            409,
		`{"all":true,"key":"x","out":true}`: 400,
	} {
		if res, b := e.do("PUT", "/shell/apps/notes/choices", body, nil); res.StatusCode != code {
			t.Errorf("%s: %d %s", body, res.StatusCode, b)
		}
	}
	if res, _ := e.do("PUT", "/shell/apps/notes/choices", `{"inApp":false}`, map[string]string{"X-WebApps-Installation": "another"}); res.StatusCode != 409 {
		t.Fatalf("chosen for another installation: %d", res.StatusCode)
	}
	if res, _ := e.do("GET", "/shell/apps/none/choices", "", nil); res.StatusCode != 404 {
		t.Fatal(res.StatusCode)
	}
}

// What the page shows as allowed is what goes: the keys it is given name the
// same service and tool as the calls of the app's turns.
func TestChoicesCoverTheAppsCalls(t *testing.T) {
	e := newShell(t)
	n := e.s.g.Node("demo_send")
	waits := func() string {
		t.Helper()
		r, err := e.s.g.Plan(n, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, installation, _ := strings.Cut(e.s.appHost("demo"), ".")
		r.Origin = &graph.Origin{App: "demo", Turn: "turn", Installation: installation}
		h, _ := e.s.srv.Held(e.s.srv.Start(n, r, "").ID)
		it, _ := e.s.srv.ItemOf(h.Waiting, "")
		if it.Status != "pending" {
			return ""
		}
		e.s.srv.CancelTurn("turn")
		return it.Box
	}
	if waits() != "outbox" {
		t.Fatal("it went unasked")
	}
	e.allow("demo")
	if waits() == "outbox" {
		t.Fatal("allowed, it still asks")
	}
	e.choices("PUT", "demo", `{"all":true,"out":false,"in":false}`)
	if waits() != "outbox" || len(e.s.srv.Choices("demo").Flows) != 0 {
		t.Fatal("taken back, it goes unasked")
	}
}

// An app's maker suggests, in app.json or by what each tool does. Nothing comes
// of it until the person takes it, and then only for the app's own tools.
func TestSuggestionsAreThePersonsToTake(t *testing.T) {
	app := AppInfo{Approvals: map[string]suggestion{"say": "nothing", "wipe": "nothing", "look": "both"}}
	for _, c := range []struct {
		name, effect string
		out, in      bool
	}{{"list", "read", true, true}, {"look", "read", false, false}, {"add", "write", false, true}, {"say", "write", true, true}, {"wipe", "destructive write", false, true}} {
		if f := app.suggests(c.name, c.effect); f.Out != c.out || f.In != c.in {
			t.Errorf("%s: %+v", c.name, f)
		}
	}
	if _, err := appFrom([]byte(`{"id":"a","approvals":{"say":"never"}}`)); err == nil {
		t.Error("an unknown suggestion was taken")
	}
	e := newShell(t)
	installNotes(t, e)
	was := e.choices("GET", "notes", "")
	if was.Sources[0].Tools[0].Out || was.Sources[0].Tools[0].Suggested == nil || was.Sources[0].Tools[0].Description == "" {
		t.Fatalf("%+v", was)
	}
	if res, _ := e.do("PUT", "/shell/apps/notes/choices", `{"suggested":true}`, e.as("notes", nil)); res.StatusCode < 400 {
		t.Fatal("the app took its own suggestion")
	}
	e.choices("PUT", "notes", `{"key":"`+was.Sources[0].Key+`","out":true,"in":true}`)
	now := e.choices("PUT", "notes", `{"suggested":true}`)
	if now.Sources[0].Out || now.Sources[0].In {
		t.Fatal("a tool that comes later goes unasked")
	}
	for _, tool := range now.Sources[0].Tools {
		if tool.Out != tool.Suggested.Out || tool.In != tool.Suggested.In {
			t.Errorf("not as suggested: %+v", tool)
		}
	}
	// Chosen for all of a source, each of its tools does as it.
	for _, tool := range e.choices("PUT", "notes", `{"key":"`+was.Sources[0].Key+`","out":false,"in":false}`).Sources[0].Tools {
		if tool.Out || tool.In {
			t.Errorf("it kept its own choice: %+v", tool)
		}
	}
	// A tool lent to it is the person's to choose for: nothing is suggested.
	if err := e.s.srv.Choose("notes", func(c *gates.Choices) {
		lent := []usedSource{{Key: "lent", Tools: []usedTool{{Key: "tool", Effect: "read"}}}}
		takeSuggested(c, lent)
		if len(c.Flows) != 0 {
			t.Error("a suggestion was taken for what is lent")
		}
	}); err != nil {
		t.Fatal(err)
	}
	res, b := e.do("GET", "/shell/choices", "", nil)
	var all struct{ Apps []struct{ ID string } }
	if res.StatusCode != 200 || json.Unmarshal([]byte(b), &all) != nil || len(all.Apps) == 0 {
		t.Fatalf("%d %s", res.StatusCode, b)
	}
	if res, _ := e.do("GET", "/shell/choices", "", e.as("notes", nil)); res.StatusCode < 400 {
		t.Fatal("an app reads every app's choices")
	}
}
