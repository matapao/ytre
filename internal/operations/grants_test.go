package operations

import (
	"encoding/json"
	"testing"
)

// A grant names subjects: one operation, or every operation of one app.
func TestGrantSubjects(t *testing.T) {
	if Subject("notes", "add") != "webapps.op.notes.add" || Every("notes") != "webapps.op.notes.*" || StateSubject("notes") != "webapps.state.notes" {
		t.Fatal("the subjects changed")
	}
	app, call := AppGrant("notes"), CallGrant("notes", "copy")
	for _, c := range []struct {
		name string
		got  bool
		want bool
	}{
		{"the app calls its own", app.MayCall("notes", "add"), true},
		{"the app serves its own", app.MayServe("notes", "add"), true},
		{"the app follows its own", app.MayFollow("notes"), true},
		{"the app calls another's", app.MayCall("other", "add"), false},
		{"the app serves another's", app.MayServe("other", "add"), false},
		{"the app follows another's", app.MayFollow("other"), false},
		{"a call grant calls what it names", call.MayCall("notes", "copy"), true},
		{"a call grant calls nothing else", call.MayCall("notes", "add"), false},
		{"a call grant serves nothing", call.MayServe("notes", "copy"), false},
		{"a call grant follows nothing", call.MayFollow("notes"), false},
		{"no grant calls nothing", Grant{}.MayCall("notes", "copy"), false},
		{"a prefix is no subject", Grant{Call: []string{"webapps.op.not"}}.MayCall("notes", "x"), false},
	} {
		if c.got != c.want {
			t.Errorf("%s: %v", c.name, c.got)
		}
	}
}

// A call from outside the app's pages waits for the person when the
// operation says it deletes or overwrites, or reaches outside; the hints
// say nothing more.
func TestWaits(t *testing.T) {
	for annotations, want := range map[string]struct {
		waits  bool
		effect string
	}{
		``:                                     {false, "write"},
		`,"annotations":{}`:                    {false, "write"},
		`,"annotations":{"readOnlyHint":true}`: {false, "read"},
		`,"annotations":{"destructiveHint":true}`:                      {true, "destructive write"},
		`,"annotations":{"destructiveHint":false}`:                     {false, "write"},
		`,"annotations":{"readOnlyHint":true,"destructiveHint":true}`:  {false, "read"},
		`,"annotations":{"openWorldHint":true}`:                        {true, "write"},
		`,"annotations":{"readOnlyHint":true,"openWorldHint":true}`:    {true, "read"},
		`,"annotations":{"openWorldHint":false,"idempotentHint":true}`: {false, "write"},
	} {
		ops, err := Parse(json.RawMessage(`[{"name":"go","description":"Goes.","inputSchema":{"type":"object","properties":{"idempotencyKey":{"type":"string"}},"required":["idempotencyKey"]},"outputSchema":{"type":"object"}` + annotations + `}]`))
		if err != nil {
			t.Fatalf("%s: %v", annotations, err)
		}
		if got, effect := ops[0].Waits(), ops[0].Effect(); got != want.waits || effect != want.effect {
			t.Errorf("%q: waits %v, %s", annotations, got, effect)
		}
	}
}
