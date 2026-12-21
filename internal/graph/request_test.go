package graph

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

// A call that stays inside is approved by the SHA-256 of its exact bytes,
// shows its arguments redacted, may go while its caller says so, and is
// never sent by the graph.
func TestInside(t *testing.T) {
	body := []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"tidy.clear","arguments":{"idempotencyKey":"k","api_key":"sk-secret"}}}`)
	live := true
	r := Inside("tidy.clear", "tidy", "Tidy", "Clears the list.", map[string]any{"idempotencyKey": "k", "api_key": "sk-secret"}, body, "destructive write", func() bool { return live })
	sum := sha256.Sum256(body)
	if r.Digest != hex.EncodeToString(sum[:]) || !r.IsInside() || r.Kind != "operation" || r.Action != "Delete or overwrite" || r.Owner != "tidy" {
		t.Fatalf("%+v", r)
	}
	if r.Arguments["api_key"] != "[redacted]" || !r.Secret {
		t.Fatalf("shown: %v, secret %v", r.Arguments, r.Secret)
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
