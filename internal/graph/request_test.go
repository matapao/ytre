package graph

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

// A call that stays inside is approved by the SHA-256 of its exact bytes,
// shows what it is about but for its secrets, may go while its caller says so,
// and is never sent by the graph.
func TestInside(t *testing.T) {
	body := []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"tidy.clear","arguments":{"idempotencyKey":"k","api_key":"sk-secret"}}}`)
	live := true
	c := InsideCall{Node: "tidy.clear", Owner: "tidy", Service: "tidy", Summary: "Clears the list.", Effect: "destructive write",
		Input: map[string]any{"properties": map[string]any{"list": map[string]any{"title": "Which list"}}, "required": []any{"list"}},
		Args:  map[string]any{"api_key": "sk-secret", "list": "Old"}, Body: body, Current: func() bool { return live }}
	r := Inside(c)
	sum := sha256.Sum256(body)
	if r.Digest != hex.EncodeToString(sum[:]) || !r.IsInside() || r.Kind != "operation" || r.Action != "Delete or overwrite" || r.Owner != "tidy" {
		t.Fatalf("%+v", r)
	}
	if r.Arguments["api_key"] != "[redacted]" || !r.Secret {
		t.Fatalf("shown: %v, secret %v", r.Arguments, r.Secret)
	}
	if len(r.Fields) != 2 || r.Fields[0] != (Field{Name: "list", Label: "Which list", Value: "Old"}) || r.Fields[1].Value != "[redacted]" {
		t.Fatalf("fields: %+v", r.Fields)
	}
	c.About = []string{"one app"}
	if one := Inside(c); one.Target == r.Target || one.Target != Inside(c).Target {
		t.Fatal("a permission for one subject reaches others")
	}
	if !r.Current() {
		t.Fatal("not current")
	}
	r.Origin = &Origin{App: "tidy", CanSend: func() bool { return false }}
	if r.Current() {
		t.Fatal("current while its caller may not send")
	}
	r.Origin, live = nil, false
	if r.Current() {
		t.Fatal("current after it changed")
	}
	if _, err := r.SendContext(t.Context()); err == nil {
		t.Fatal("the graph sent it")
	}
	r.BindCaller() // nothing to bind, and no panic
	if stop := r.OnWithdrawal(func() { t.Error("withdrawn") }); !stop() {
		t.Fatal("not stopped")
	}
}
