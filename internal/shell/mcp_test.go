package shell

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/matapao/ytre/internal/gates"
	"github.com/matapao/ytre/internal/graph"
)

const (
	oldInitialize = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"older","version":"1"}}}`
	oldInitDone   = `{"jsonrpc":"2.0","method":"notifications/initialized"}`
	oldList       = `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`
)

// oldClient is an MCP client of a revision that keeps a session: post sends
// one message, in the session once it has one.
type oldClient struct {
	t       *testing.T
	do      func(body string, header map[string]string) (int, http.Header)
	session string
}

func (c *oldClient) post(body string) int {
	c.t.Helper()
	h := map[string]string{"Content-Type": "application/json", "Accept": "application/json, text/event-stream"}
	if c.session != "" {
		h["Mcp-Session-Id"], h["Mcp-Protocol-Version"] = c.session, "2025-11-25"
	}
	st, header := c.do(body, h)
	if c.session == "" {
		c.session = header.Get("Mcp-Session-Id")
	}
	return st
}

// open starts a session, as an older client does.
func (c *oldClient) open() string {
	c.t.Helper()
	if st := c.post(oldInitialize); st != 200 || c.session == "" {
		c.t.Fatalf("initialize: %d, session %q", st, c.session)
	}
	if st := c.post(oldInitDone); st != http.StatusAccepted {
		c.t.Fatalf("initialized: %d", st)
	}
	if st := c.post(oldList); st != 200 {
		c.t.Fatalf("its own session: %d", st)
	}
	return c.session
}

func (e *shellEnv) localToken() string {
	e.t.Helper()
	tok, err := os.ReadFile(filepath.Join(e.data, "mcp-tokens"))
	if err != nil {
		e.t.Fatal(err)
	}
	return strings.TrimSpace(string(tok))
}

// loopback posts to the loopback listener at path.
func (e *shellEnv) loopback(path, token string) func(string, map[string]string) (int, http.Header) {
	return func(body string, header map[string]string) (int, http.Header) {
		e.t.Helper()
		req, err := http.NewRequestWithContext(e.t.Context(), "POST", e.base+path, strings.NewReader(body))
		if err != nil {
			e.t.Fatal(err)
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		for k, v := range header {
			req.Header.Set(k, v)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			e.t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, res.Body)
		_ = res.Body.Close()
		return res.StatusCode, res.Header
	}
}

// One server: the loopback endpoint and the AI chats' endpoint hand their callers
// to the same handler, which knows every session, and serves each one to
// the caller that opened it alone.
func TestOneMCPServerEveryEndpoint(t *testing.T) {
	r := newRemote(t)
	local := &oldClient{t: t, do: r.loopback("/mcp", r.localToken())}
	chatAt := func(address string) func(string, map[string]string) (int, http.Header) {
		path := strings.TrimPrefix(address, "https://"+aiName)
		return func(body string, header map[string]string) (int, http.Header) {
			st, _, h := r.at(aiName, "POST", path, body, header)
			return st, h
		}
	}
	_, first := r.addAssistant("Claude")
	_, second := r.addAssistant("Other")
	chat := &oldClient{t: t, do: chatAt(first)}
	localSession, chatSession := local.open(), chat.open()

	for _, tc := range []struct {
		name    string
		do      func(string, map[string]string) (int, http.Header)
		session string
	}{
		{"the local client's session, at a chat's address", chatAt(first), localSession},
		{"a chat's session, at the loopback", r.loopback("/mcp", r.localToken()), chatSession},
		{"a chat's session, at another chat's address", chatAt(second), chatSession},
	} {
		other := &oldClient{t: t, do: tc.do, session: tc.session}
		// A handler of the endpoint's own would not know the session (404).
		if st := other.post(oldList); st != http.StatusForbidden {
			t.Errorf("%s: %d, want 403", tc.name, st)
		}
	}
	if st := chat.post(oldList); st != 200 {
		t.Errorf("the chat's own session: %d", st)
	}
}

// The loopback listener offers no OAuth: no metadata, and no resource hint
// for a client without a token.
func TestLoopbackMCPHasNoOAuth(t *testing.T) {
	e := newShell(t)
	for _, p := range []string{"/.well-known/oauth-protected-resource", "/.well-known/oauth-protected-resource/mcp",
		"/.well-known/oauth-authorization-server", "/.well-known/openid-configuration"} {
		req, _ := http.NewRequestWithContext(t.Context(), "GET", e.base+p, nil)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if res.StatusCode == 200 || strings.Contains(string(b), "authorization_servers") || strings.Contains(string(b), "issuer") {
			t.Errorf("%s: %d %s", p, res.StatusCode, b)
		}
	}
	const unknown = "not-a-token-of-anyone-here-0123456789abcdef"
	for _, tc := range []struct {
		path, token string
		want        int
	}{{"/mcp", "", 401}, {"/mcp", unknown, 401}} {
		st, h := e.loopback(tc.path, tc.token)(oldList, map[string]string{"Content-Type": "application/json"})
		if st != tc.want || strings.Contains(h.Get("WWW-Authenticate"), "resource_metadata") {
			t.Errorf("%s with %q: %d %q", tc.path, tc.token, st, h.Get("WWW-Authenticate"))
		}
	}
}

// serveTurn gives tr's driver its token, as a turn does as it starts.
func serveTurn(t *testing.T, e *shellEnv, tr *turn) string {
	t.Helper()
	if err := e.s.turns.validateTurnTools(&tr.spec); err != nil {
		t.Fatal(err)
	}
	tr.cond = sync.NewCond(&tr.mu)
	exposed, _ := e.s.turns.exposed(tr)
	key, stop := e.s.turns.serve(t.Context(), e.s.turns.server(tr, &graph.Origin{App: tr.spec.App, Turn: tr.ID}, exposed, ""))
	t.Cleanup(stop)
	return key
}

// connectMCP is an MCP client of the loopback endpoint /mcp, with token.
func connectMCP(t *testing.T, e *shellEnv, token string) *mcp.ClientSession {
	t.Helper()
	h := http.Header{}
	if token != "" {
		h.Set("Authorization", "Bearer "+token)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "runtime", Version: "1"}, nil).Connect(t.Context(),
		&mcp.StreamableClientTransport{Endpoint: e.base + "/mcp", HTTPClient: &http.Client{Transport: tokenTransport{headers: h, next: http.DefaultTransport}}, MaxRetries: -1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func toolNames(t *testing.T, cs *mcp.ClientSession) []string {
	t.Helper()
	res, err := cs.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tl := range res.Tools {
		names = append(names, tl.Name)
	}
	slices.Sort(names)
	return names
}

// A turn's driver sends the turn's token at /mcp, as a bearer token, and
// lists what the turn was granted; the token in a path names no one. Another
// turn lists what it was granted, and a turn that has ended lists nothing.
func TestTurnToken(t *testing.T) {
	e := newShell(t)
	one := &turn{ID: "turn-one", spec: turnSpec{App: "demo", Tools: raws(`"demo_send"`), Functions: []funcSpec{{Name: "mark", Description: "Marks."}}}}
	two := &turn{ID: "turn-two", spec: turnSpec{App: "demo", Functions: []funcSpec{{Name: "review", Description: "Reviews."}}}}
	key, other := serveTurn(t, e, one), serveTurn(t, e, two)

	if got := toolNames(t, connectMCP(t, e, key)); !slices.Equal(got, []string{"demo_send", "graph_result", "mark"}) {
		t.Fatalf("the turn's tools: %v", got)
	}
	if st, _ := e.loopback("/mcp/turn/"+key, "")(oldList, map[string]string{"Content-Type": "application/json"}); st != 404 {
		t.Fatalf("the token in a path: %d", st)
	}
	// A driver of an older revision gets no session, as before.
	old := &oldClient{t: t, do: e.loopback("/mcp", key)}
	if st := old.post(oldInitialize); st != 200 || old.session != "" {
		t.Fatalf("%d, session %q", st, old.session)
	}
	if st := old.post(oldList); st != 200 {
		t.Fatalf("listing without a session: %d", st)
	}
	if got := toolNames(t, connectMCP(t, e, other)); !slices.Equal(got, []string{"review"}) {
		t.Fatalf("the other turn: %v", got)
	}
	if got := toolNames(t, connectMCP(t, e, e.localToken())); slices.Contains(got, "mark") || slices.Contains(got, "review") {
		t.Fatalf("a local client got a turn's functions: %v", got)
	}

	ended := &turn{ID: "turn-ended", spec: turnSpec{App: "demo"}}
	if err := e.s.turns.validateTurnTools(&ended.spec); err != nil {
		t.Fatal(err)
	}
	ended.cond = sync.NewCond(&ended.mu)
	gone, stop := e.s.turns.serve(t.Context(), e.s.turns.server(ended, &graph.Origin{App: "demo", Turn: ended.ID}, nil, ""))
	stop()
	if st, _ := e.loopback("/mcp", gone)(oldList, map[string]string{"Content-Type": "application/json"}); st != 401 {
		t.Errorf("after the turn: %d", st)
	}
}

// An app's own turn calls the app's declared operations, each by the tool
// <app>.<operation>: the call reaches the page that serves it, stamped as
// the turn's, with the arguments' bytes as the runtime sent them, and the
// page's structured result comes back whole.
func TestTurnCallsItsAppsOperation(t *testing.T) {
	e := newShell(t)
	installNotes(t, e)
	for _, spec := range []turnSpec{
		{App: "demo", Operations: []string{"add"}},
		{App: "notes", Operations: []string{"remove"}},
		{App: "notes", Operations: []string{"add"}, Functions: []funcSpec{{Name: "notes.add"}}},
	} {
		if err := e.s.turns.validateTurnTools(&spec); err == nil {
			t.Errorf("%+v: admitted", spec)
		}
	}

	// Work names them as a turn does, and a choice names none.
	if spec, err := (&workRequest{Description: "Add one.", Operations: []string{"add"}}).turn("notes"); err != nil || !slices.Equal(spec.Operations, []string{"add"}) {
		t.Fatalf("work: %+v %v", spec, err)
	}
	if _, err := (&workRequest{Description: "Which?", Operations: []string{"add"}, Choice: &workChoice{}}).turn("notes"); err == nil {
		t.Fatal("a choice with operations")
	}

	tr := &turn{ID: "turn-notes", spec: turnSpec{App: "notes", Operations: []string{"add"}}}
	cs := connectMCP(t, e, serveTurn(t, e, tr))
	tools, err := cs.ListTools(t.Context(), nil)
	if err != nil || len(tools.Tools) != 1 {
		t.Fatalf("tools %+v %v", tools, err)
	}
	add := tools.Tools[0]
	if schema, _ := json.Marshal(add.OutputSchema); add.Name != "notes.add" || add.Description != "Adds a note." || !strings.Contains(string(schema), `"count"`) {
		t.Fatalf("listed %+v", add)
	}
	callAdd := func(args string) *mcp.CallToolResult {
		t.Helper()
		res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "notes.add", Arguments: json.RawMessage(args)})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	text := func(res *mcp.CallToolResult) string {
		if len(res.Content) == 0 {
			return ""
		}
		c, _ := res.Content[0].(*mcp.TextContent)
		return c.Text
	}

	e.allow("notes")
	// Nobody serves it yet, and arguments that don't match never leave.
	if res := callAdd(`{"text":"x","idempotencyKey":"k1"}`); !res.IsError || !strings.Contains(text(res), "no page holds") {
		t.Fatalf("with no page: %+v", res)
	}
	holder, _ := opOpen(t, e, "notes")
	holder.send(opMsg{Op: "serve", Names: []string{"add"}})
	holder.expect("serving")
	if res := callAdd(`{"text":1,"idempotencyKey":"k2"}`); !res.IsError || !strings.Contains(text(res), "Invalid arguments") {
		t.Fatalf("invalid arguments: %+v", res)
	}

	const args = `{"text":"x","idempotencyKey":"k3","n":9007199254740993}`
	results := make(chan *mcp.CallToolResult, 1)
	go func() {
		res, err := cs.CallTool(context.WithoutCancel(t.Context()), &mcp.CallToolParams{Name: "notes.add", Arguments: json.RawMessage(args)})
		if err != nil {
			res = &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}
		}
		results <- res
	}()
	o := holder.expect("offer")
	holder.send(opMsg{Op: "take", ID: o.ID})
	run := holder.expect("run")
	var req struct {
		Method string
		Params struct {
			Name      string
			Arguments json.RawMessage
		}
	}
	if err := json.Unmarshal(run.body, &req); err != nil || run.Name != "notes.add" || req.Method != "tools/call" ||
		req.Params.Name != "notes.add" || string(req.Params.Arguments) != args || run.From != e.s.stamp("notes", "turn\x00"+tr.ID) {
		t.Fatalf("run %+v %s", run, run.body)
	}
	holder.send(opMsg{Op: "result", ID: o.ID, body: []byte(`{"jsonrpc":"2.0","id":1,"result":{"resultType":"complete","content":[],"structuredContent":{"count":9007199254740993}}}`)})
	res := <-results
	if res.IsError || text(res) != `{"count":9007199254740993}` {
		t.Fatalf("result %+v %q", res, text(res))
	}

	// A page's failure, and a result that doesn't match the schema, are the call's.
	for answer, want := range map[string]string{
		`{"jsonrpc":"2.0","id":1,"result":{"resultType":"complete","isError":true,"content":[{"type":"text","text":"The list is full."}]}}`: "The list is full.",
		`{"jsonrpc":"2.0","id":1,"result":{"resultType":"complete","content":[],"structuredContent":{"count":"one"}}}`:                      "doesn't match its schema",
	} {
		go func() {
			res, _ := cs.CallTool(context.WithoutCancel(t.Context()), &mcp.CallToolParams{Name: "notes.add", Arguments: json.RawMessage(`{"text":"y","idempotencyKey":"k4"}`)})
			results <- res
		}()
		o := holder.expect("offer")
		holder.send(opMsg{Op: "take", ID: o.ID})
		holder.expect("run")
		holder.send(opMsg{Op: "result", ID: o.ID, body: []byte(answer)})
		if res := <-results; res == nil || !res.IsError || !strings.Contains(text(res), want) {
			t.Errorf("%s: %+v", want, res)
		}
	}

	tr.mu.Lock()
	defer tr.mu.Unlock()
	tools2 := 0
	for _, ev := range tr.events {
		if ev.Name == "tool" && strings.Contains(string(ev.Data), `"name":"notes.add"`) {
			tools2++
		}
	}
	if tools2 != 5 {
		t.Errorf("tool events: %d, want 5", tools2)
	}
}

// heldBy waits for the turn to say that a call of its waits for the person,
// after its events from after on, and gives the item and where it said so.
func heldBy(t *testing.T, tr *turn, after int) (string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	stop := context.AfterFunc(ctx, func() {
		tr.mu.Lock()
		tr.cond.Broadcast()
		tr.mu.Unlock()
	})
	defer stop()
	tr.mu.Lock()
	defer tr.mu.Unlock()
	for i := after; ; i++ {
		for i >= len(tr.events) {
			if ctx.Err() != nil {
				t.Fatal("the turn says nothing waits")
			}
			tr.cond.Wait()
		}
		var said struct{ Held string }
		if ev := tr.events[i]; ev.Name == "activity" && json.Unmarshal(ev.Data, &said) == nil && said.Held != "" {
			return said.Held, i + 1
		}
	}
}

// A turn's call to an operation that deletes or overwrites waits for the
// person, who approves the exact bytes the page then gets; the app's own page
// can't approve it, and a declined call reaches no page. One that only reads
// goes at once.
func TestTurnOperationWaitsForThePerson(t *testing.T) {
	e := newShell(t)
	src := t.TempDir()
	app := `{"id":"tidy","name":"Tidy","version":"1.0.0","operations":[
		{"name":"clear","description":"Clears the list.","inputSchema":{"type":"object","properties":{"idempotencyKey":{"type":"string"}},"required":["idempotencyKey"]},
		 "outputSchema":{"type":"object"},"annotations":{"destructiveHint":true}},
		{"name":"tally","description":"Counts the list.","inputSchema":{"type":"object"},"outputSchema":{"type":"object"},"annotations":{"readOnlyHint":true,"openWorldHint":false}}]}`
	for name, body := range map[string]string{"app.json": app, "index.html": "<p>tidy</p>"} {
		if err := os.WriteFile(filepath.Join(src, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := installFolder(e.data, src, nil); err != nil {
		t.Fatal(err)
	}
	if err := e.s.reloadApp("tidy"); err != nil {
		t.Fatal(err)
	}
	tr := &turn{ID: "turn-tidy", spec: turnSpec{App: "tidy", Operations: []string{"clear", "tally"}}}
	cs := connectMCP(t, e, serveTurn(t, e, tr))
	holder, _ := opOpen(t, e, "tidy")
	holder.send(opMsg{Op: "serve", Names: []string{"clear", "tally"}})
	holder.expect("serving")
	answer := []byte(`{"jsonrpc":"2.0","id":1,"result":{"resultType":"complete","content":[],"structuredContent":{}}}`)
	call := func(name, args string) chan *mcp.CallToolResult {
		results := make(chan *mcp.CallToolResult, 1)
		go func() {
			res, err := cs.CallTool(context.WithoutCancel(t.Context()), &mcp.CallToolParams{Name: name, Arguments: json.RawMessage(args)})
			if err != nil {
				res = &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}
			}
			results <- res
		}()
		return results
	}

	// Allowed, a read goes at once, and its answer comes in.
	e.allow("tidy")
	results := call("tidy.tally", `{}`)
	o := holder.expect("offer")
	holder.send(opMsg{Op: "take", ID: o.ID})
	holder.expect("run")
	holder.send(opMsg{Op: "result", ID: o.ID, body: answer})
	if res := <-results; res.IsError {
		t.Fatalf("tally: %+v", res)
	}

	// A clear still waits, and the app's page can't let it through.
	results = call("tidy.clear", `{"idempotencyKey":"k1"}`)
	id, seen := heldBy(t, tr, 0)
	_, b := e.do("GET", "/boxes/"+id, "", nil)
	var item gates.BoxItem
	if err := json.Unmarshal([]byte(b), &item); err != nil || item.Node != "tidy.clear" || item.Box != "outbox" ||
		item.Request.Kind != "operation" || item.Request.Effect != "destructive write" || item.App != "tidy" {
		t.Fatalf("held: %s", b)
	}
	if res, b := e.do("POST", "/boxes/"+id+"/approve", `{}`, e.as("tidy", nil)); res.StatusCode != 403 {
		t.Fatalf("the app approved its turn's call: %d %s", res.StatusCode, b)
	}
	if res, b := e.do("POST", "/boxes/"+id+"/approve", `{"arguments":{"idempotencyKey":"k2"}}`, nil); res.StatusCode != 409 {
		t.Fatalf("edited: %d %s", res.StatusCode, b)
	}
	if res, b := e.do("POST", "/boxes/"+id+"/approve", `{}`, nil); res.StatusCode != 200 {
		t.Fatalf("approving: %d %s", res.StatusCode, b)
	}
	o = holder.expect("offer")
	holder.send(opMsg{Op: "take", ID: o.ID})
	run := holder.expect("run")
	if sum := sha256.Sum256(run.body); hex.EncodeToString(sum[:]) != item.Request.Digest || !strings.Contains(string(run.body), `"idempotencyKey":"k1"`) {
		t.Fatalf("the page got other bytes than were approved: %s", run.body)
	}
	holder.send(opMsg{Op: "result", ID: o.ID, body: answer})
	if res := <-results; res.IsError {
		t.Fatalf("clear: %+v", res)
	}

	// Declined, it reaches no page.
	results = call("tidy.clear", `{"idempotencyKey":"k3"}`)
	id, _ = heldBy(t, tr, seen)
	if res, b := e.do("POST", "/boxes/"+id+"/reject", `{}`, nil); res.StatusCode != 200 {
		t.Fatalf("declining: %d %s", res.StatusCode, b)
	}
	if res := <-results; !res.IsError {
		t.Fatalf("declined, it went: %+v", res)
	}
	holder.send(opMsg{Op: "serve", Names: []string{"clear", "tally"}})
	if m := holder.expect("serving"); m.Op != "serving" {
		t.Fatalf("the page got %+v", m)
	}
}
