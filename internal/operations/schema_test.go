package operations

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/matapao/ytre/internal/jsonutil"
)

type example struct {
	Schema json.RawMessage `json:"schema"`
	Valid  bool            `json:"valid"`
	Values []struct {
		Value json.RawMessage `json:"value"`
		Valid bool            `json:"valid"`
	} `json:"values"`
}

// The examples operations.js is tested with give the same answers here (§10).
func TestSharedExamples(t *testing.T) {
	b, err := os.ReadFile("testdata/schemas.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Schemas []example `json:"schemas"`
	}
	if err := json.Unmarshal(b, &file); err != nil {
		t.Fatal(err)
	}
	for _, ex := range file.Schemas {
		s, err := Compile(ex.Schema)
		if (err == nil) != ex.Valid {
			t.Errorf("schema %s: compiled %v, want %v (%v)", ex.Schema, err == nil, ex.Valid, err)
			continue
		}
		for _, v := range ex.Values {
			var value any
			if err := jsonutil.Decode(v.Value, &value); err != nil {
				t.Fatal(err)
			}
			if err := s.Check(value); (err == nil) != v.Valid {
				t.Errorf("schema %s, value %s: valid %v, want %v (%v)", ex.Schema, v.Value, err == nil, v.Valid, err)
			}
		}
	}
}

func TestParse(t *testing.T) {
	good := `[{"name":"move_card","title":"Move a card","description":"Moves a card to another column.",
		"inputSchema":{"type":"object","properties":{"card":{"type":"string"},"column":{"type":"string"},"idempotencyKey":{"type":"string"}},"required":["card","column","idempotencyKey"]},
		"outputSchema":{"type":"object","properties":{"version":{"type":"integer"}}},
		"annotations":{"idempotentHint":true}},
		{"name":"list_cards","description":"The cards.","inputSchema":{"type":"object"},"outputSchema":{"type":"object"},"annotations":{"readOnlyHint":true}}]`
	ops, err := Parse(json.RawMessage(good))
	if err != nil || len(ops) != 2 || ops[1].ReadOnly() == false {
		t.Fatal(ops, err)
	}
	var tool map[string]any
	if err := json.Unmarshal(ops[0].Tool("kanban"), &tool); err != nil || tool["name"] != "kanban.move_card" {
		t.Fatalf("tool %v %v", tool, err)
	}
	if ops[0].CheckInput(map[string]any{"card": "1", "column": "done"}) == nil {
		t.Fatal("input without its key")
	}
	for _, bad := range []string{
		`{}`, `[null]`, `[{"name":"Move","description":"x","inputSchema":{"type":"object"},"outputSchema":{"type":"object"},"annotations":{"readOnlyHint":true}}]`,
		`[{"name":"m","description":"","inputSchema":{"type":"object"},"outputSchema":{"type":"object"},"annotations":{"readOnlyHint":true}}]`,
		`[{"name":"m","description":"x","inputSchema":{"type":"array"},"outputSchema":{"type":"object"},"annotations":{"readOnlyHint":true}}]`,
		`[{"name":"m","description":"x","inputSchema":{"type":"object"},"annotations":{"readOnlyHint":true}}]`,
		`[{"name":"m","description":"x","inputSchema":{"type":"object"},"outputSchema":{"type":"object"},"annotations":{"readOnlyHint":true},"icons":[]}]`,
		`[{"name":"m","description":"x","inputSchema":{"type":"object"},"outputSchema":{"type":"object"},"annotations":{"readOnlyHint":true,"title":"x"}}]`,
		`[{"name":"m","description":"x","inputSchema":{"type":"object"},"outputSchema":{"type":"object"}}]`,
		`[{"name":"m","description":"x","inputSchema":{"type":"object","properties":{"idempotencyKey":{"type":"string"}}},"outputSchema":{"type":"object"}}]`,
		`[{"name":"m","description":"x","inputSchema":{"type":"object"},"outputSchema":{"type":"object"},"annotations":{"readOnlyHint":true}},
		  {"name":"m","description":"x","inputSchema":{"type":"object"},"outputSchema":{"type":"object"},"annotations":{"readOnlyHint":true}}]`,
		`[{"name":"m","description":"x","inputSchema":{"type":"object"},"outputSchema":{"type":"object"},"annotations":{"readOnlyHint":true},"Name":"n"}]`,
	} {
		if _, err := Parse(json.RawMessage(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	for schema, said := range map[string]string{
		``:                           "operations[0]: outputSchema: required",
		`,"outputSchema":{"type":1}`: "operations[0]: outputSchema/type: ",
		`,"outputSchema":[]`:         "operations[0]: outputSchema: ",
	} {
		_, err := Parse(json.RawMessage(`[{"name":"m","description":"x","inputSchema":{"type":"object"},"annotations":{"readOnlyHint":true}` + schema + `}]`))
		if err == nil || !strings.HasPrefix(err.Error(), said) {
			t.Errorf("%s is refused as %v, not %s…", schema, err, said)
		}
	}
	for n, ok := range map[int]bool{MaxOperations: true, MaxOperations + 1: false} {
		many := make([]string, n)
		for i := range many {
			many[i] = fmt.Sprintf(`{"name":"m%d","description":"x","inputSchema":{"type":"object"},"outputSchema":{"type":"object"},"annotations":{"readOnlyHint":true}}`, i)
		}
		if _, err := Parse(json.RawMessage("[" + strings.Join(many, ",") + "]")); (err == nil) != ok {
			t.Errorf("%d operations: %v", n, err)
		}
	}
	op := func(name, title, description, schema string) json.RawMessage {
		return json.RawMessage(`[{"name":"` + name + `","title":"` + title + `","description":"` + description + `","inputSchema":` + schema +
			`,"outputSchema":{"type":"object"},"annotations":{"readOnlyHint":true}}]`)
	}
	const plain = `{"type":"object"}`
	wide := func(nodes int) string {
		properties := make([]string, nodes-1)
		for i := range properties {
			properties[i] = fmt.Sprintf(`"a%d":{}`, i)
		}
		return `{"type":"object","properties":{` + strings.Join(properties, ",") + `}}`
	}
	if _, err := Parse(op("m"+strings.Repeat("n", 62), strings.Repeat("t", 128), strings.Repeat("é", 2048), wide(maxNodes))); err != nil {
		t.Errorf("refused one at the bounds: %v", err)
	}
	deep := plain
	for range 40 {
		deep = `{"type":"object","properties":{"a":` + deep + `}}`
	}
	for _, bad := range []json.RawMessage{
		op("m"+strings.Repeat("n", 63), "", "x", plain), op("m", strings.Repeat("t", 129), "x", plain), op("m", "", strings.Repeat("d", 2049), plain),
		op("m", "", "x", deep), op("m", "", "x", wide(maxNodes+1)),
		op("m", "", "x", `{"type":"object","properties":{"a":{"enum":[`+strings.Repeat(`1,`, 300)+`1]}}}`),
		op("m", "", "x", `{"type":"object","properties":{"a":{"type":"string","pattern":"`+strings.Repeat("a", 257)+`"}}}`),
	} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("accepted one past a bound: %.80s", bad)
		}
	}
	if ops, err := Parse(nil); err != nil || ops != nil {
		t.Error("no operations is no error")
	}
}
