// Package operations is what an app declares its pages can do, and the
// connection its pages answer and make calls on. An operation is an MCP Tool
// declared in app.json; a call is an MCP tools/call request, carried as its
// bytes to the page that holds the app's name and back.
package operations

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"unicode/utf8"

	"github.com/matapao/ytre/internal/jsonutil"
)

// Operation is one declared operation: an MCP Tool object.
type Operation struct {
	Name         string          `json:"name"`
	Title        string          `json:"title,omitempty"`
	Description  string          `json:"description"`
	InputSchema  json.RawMessage `json:"inputSchema"`
	OutputSchema json.RawMessage `json:"outputSchema"`
	Annotations  *Annotations    `json:"annotations,omitempty"`
	input        *Schema
	output       *Schema
}

// Annotations are the hints an operation may set.
type Annotations struct {
	ReadOnlyHint    *bool `json:"readOnlyHint,omitempty"`
	DestructiveHint *bool `json:"destructiveHint,omitempty"`
	IdempotentHint  *bool `json:"idempotentHint,omitempty"`
	OpenWorldHint   *bool `json:"openWorldHint,omitempty"`
}

// Waits says whether a call to op from outside its app's pages waits for the
// person. One that changes something waits unless it says it neither deletes
// or overwrites (destructiveHint false) nor reaches outside the person's
// devices (openWorldHint false): a hint left out means both, as in MCP. One
// that only reads (readOnlyHint) waits when it says it reaches outside.
func (op *Operation) Waits() bool {
	a := op.Annotations
	if op.ReadOnly() {
		return yes(a.OpenWorldHint)
	}
	return a == nil || !no(a.DestructiveHint) || !no(a.OpenWorldHint)
}

// yes and no say whether a hint is set, and to which.
func yes(hint *bool) bool { return hint != nil && *hint }
func no(hint *bool) bool  { return hint != nil && !*hint }

// Effect is what a call to op does, as the person is shown it: read, write
// or destructive write.
func (op *Operation) Effect() string {
	switch {
	case op.ReadOnly():
		return "read"
	case op.Annotations != nil && yes(op.Annotations.DestructiveHint):
		return "destructive write"
	}
	return "write"
}

// MaxOperations is how many operations one app may declare.
const MaxOperations = 128

var operationName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

// AppID is an app's ID, as the shell gives it.
var AppID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// The words that make a retried change safe: a key the page that answers
// remembers, or the version the change expects to replace.
const (
	KeyField     = "idempotencyKey"
	VersionField = "expectedVersion"
)

// Parse reads app.json's operations, strictly: each one whole, with schemas
// of the subset (schema.go).
func Parse(raw json.RawMessage) ([]Operation, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, nil
	}
	var items []json.RawMessage
	if err := jsonutil.Decode(raw, &items); err != nil || items == nil {
		return nil, errors.New("operations: a list of operations")
	}
	if len(items) > MaxOperations {
		return nil, fmt.Errorf("operations: at most %d", MaxOperations)
	}
	ops := make([]Operation, 0, len(items))
	seen := map[string]bool{}
	for i, item := range items {
		var op Operation
		if err := jsonutil.DecodeCommand(item, &op); err != nil {
			return nil, fmt.Errorf("operations[%d]: name, title, description, inputSchema, outputSchema and annotations only, each once", i)
		}
		if err := op.check(); err != nil {
			return nil, fmt.Errorf("operations[%d]: %w", i, err)
		}
		if seen[op.Name] {
			return nil, fmt.Errorf("operations: %s twice", op.Name)
		}
		seen[op.Name] = true
		ops = append(ops, op)
	}
	return ops, nil
}

func (op *Operation) check() error {
	if !operationName.MatchString(op.Name) {
		return fmt.Errorf("name %q: lowercase letters, digits and underscores, starting with a letter", op.Name)
	}
	if utf8.RuneCountInString(op.Title) > 128 {
		return errors.New("title: at most 128 characters")
	}
	if n := utf8.RuneCountInString(op.Description); n == 0 || n > 2048 {
		return errors.New("description: 1 to 2048 characters")
	}
	var err error
	for _, s := range []struct {
		name string
		raw  json.RawMessage
		dst  **Schema
	}{{"inputSchema", op.InputSchema, &op.input}, {"outputSchema", op.OutputSchema, &op.output}} {
		if len(s.raw) == 0 {
			return fmt.Errorf("%s: required", s.name)
		}
		if *s.dst, err = Compile(s.raw); err != nil {
			return fmt.Errorf("%s%w", s.name, err)
		}
		if t := (*s.dst).types; len(t) != 1 || t[0] != "object" {
			return fmt.Errorf("%s: its type is object", s.name)
		}
	}
	if !op.ReadOnly() && !op.retrySafe() {
		return fmt.Errorf("an operation that changes something requires %s or %s in its input", KeyField, VersionField)
	}
	return nil
}

// ReadOnly says whether the operation declares that it changes nothing.
func (op *Operation) ReadOnly() bool {
	return op.Annotations != nil && yes(op.Annotations.ReadOnlyHint)
}

// retrySafe says whether the input requires a key or the expected version.
func (op *Operation) retrySafe() bool {
	in := op.input
	for _, f := range []string{KeyField, VersionField} {
		p, ok := in.properties[f]
		if !ok || !slices.Contains(in.required, f) {
			continue
		}
		if f == KeyField && (len(p.types) == 1 && p.types[0] == "string") {
			return true
		}
		if f == VersionField && len(p.types) > 0 {
			return true
		}
	}
	return false
}

// CheckInput and CheckOutput check a call's arguments and a result's
// structured content against the operation's schemas.
func (op *Operation) CheckInput(v any) error  { return op.input.Check(v) }
func (op *Operation) CheckOutput(v any) error { return op.output.Check(v) }

// ToolName is what app's operation op is called by: app.op.
func ToolName(app, op string) string { return app + "." + op }

// Tool is the operation as MCP lists it for app: named app.name, its schemas
// as the app wrote them.
func (op *Operation) Tool(app string) json.RawMessage {
	t := *op
	t.Name = ToolName(app, op.Name)
	b, _ := json.Marshal(t)
	return b
}
