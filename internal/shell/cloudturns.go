package shell

// A driver in its maker's cloud can't reach /mcp on this computer. It reaches
// a turn's tools through the AI chat the person connected there (assistants.go),
// once they let that chat take part in turns: turn_tools lists them, turn_read
// calls one that only reads, turn_call also one that neither deletes, overwrites
// nor reaches outside, turn_change any, and turn_wait goes on waiting for a call
// that takes long or whose answer was lost. Three call because a provider asks
// the person by what a tool is marked as, and each refuses what its own marks
// don't cover. The turn's key only says which turn: without that chat it opens
// nothing. Each call goes through the turn's own MCP server, so every rule there
// holds.

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/matapao/ytre/internal/drivers"
	"github.com/matapao/ytre/internal/gates"
	"github.com/matapao/ytre/internal/graph"
	"github.com/matapao/ytre/internal/identity"
)

const (
	cloudPatience = 40 * time.Second // how long one request waits, under what a provider's own MCP client does
	maxCloudCalls = 32               // of one turn, waiting or kept once finished

	cloudConversation = "cloud_conversation" // what beginning one is called where it waits for the person
)

// cloudTurn is a running turn as a driver in the cloud reaches it.
type cloudTurn struct {
	life     context.Context
	tools    *mcp.ClientSession
	patience time.Duration
	started  func(id, tool string, args map[string]any)
	ended    func(id string, res *mcp.CallToolResult)

	answers chan string // of a driver that brings none back by itself, or nil

	mu    sync.Mutex
	n     int
	calls []*cloudCall // the latest last
}

// cloudCall is a call a driver in the cloud made. What came of it is kept, as
// the request that was to bring the answer may have been cut off.
type cloudCall struct {
	id, tool string
	done     chan struct{} // closed once res is the answer
	res      *mcp.CallToolResult
}

func (k *cloudCall) finished() bool {
	select {
	case <-k.done:
		return true
	default:
		return false
	}
}

var errNoCloudChat = identity.Say("A driver in the cloud reaches {product} through an AI chat. " +
	"Connect one in Settings → Other devices → AI chats, and let it take part in turns.")

// open gives a turn's driver, or that of an ask of it, its tools: by a token
// on this computer, or by the person's AI chat for one in the cloud. A cloud
// run that needs none gets none, and needs no chat.
func (ts *turns) open(ctx context.Context, t *turn, srv *mcp.Server, needed, ask bool) (opened, func(), error) {
	if !drivers.Cloud(t.spec.driver.Kind) {
		key, stop := ts.serve(ctx, srv)
		return opened{key: key}, stop, nil
	}
	saved := drivers.Saved(t.spec.driver.Kind)
	if !needed && !saved {
		return opened{}, func() {}, nil
	}
	if !ts.s.remote.takesTurns("") {
		return opened{}, nil, fmt.Errorf("%s", errNoCloudChat)
	}
	life, end := scoped(ctx, srv)
	here, there := mcp.NewInMemoryTransports()
	serving, err := srv.Connect(life, there, nil)
	if err != nil {
		end()
		return opened{}, nil, err
	}
	tools, err := mcp.NewClient(&mcp.Implementation{Name: "turn", Version: graph.Version}, nil).Connect(life, here, nil)
	if err != nil {
		_ = serving.Close()
		end()
		return opened{}, nil, err
	}
	c := &cloudTurn{life: life, tools: tools, patience: cloudPatience}
	c.started = func(_, tool string, _ map[string]any) {
		switch tool {
		case "folder_list", "folder_read", "folder_write": // a driver on this computer has tools of its own for it
			tool = "a tool"
		}
		if t.spec.choice == nil {
			t.say("Using " + tool)
		}
	}
	c.ended = func(string, *mcp.CallToolResult) {}
	if !ask && (t.spec.App == "shell" || t.spec.ownerChat) {
		shown := drivers.NewCalls(t.progress)
		c.started = shown.Start
		c.ended = func(id string, res *mcp.CallToolResult) { shown.End(id, resultText(res), res.IsError) }
	}
	way, stopStart := opened{key: randID() + randID()}, func() {}
	if saved {
		c.answers = make(chan string, 1)
		way.answers = c.answers
		way.start, stopStart = ts.serve(ctx, ts.startServer(t))
	}
	ts.mu.Lock()
	ts.cloud[way.key] = c
	ts.mu.Unlock()
	return way, func() {
		stopStart()
		ts.mu.Lock()
		delete(ts.cloud, way.key)
		ts.mu.Unlock()
		end()
		_ = tools.Close()
		_ = serving.Close()
	}, nil
}

// opened is how a turn's driver reaches its tools: the key, and for one that
// begins by a saved task, the token of the server that asks for the start, and
// where its answer comes.
type opened struct {
	key, start string
	answers    <-chan string
}

// startServer has one tool: the program that begins a conversation in the
// cloud asks it whether it may, and the person answers in Activity. It says no
// to anything but that start.
func (ts *turns) startServer(t *turn) *mcp.Server {
	srv := mcp.NewServer(&mcp.Implementation{Name: "webapps", Version: graph.Version}, nil)
	srv.AddTool(&mcp.Tool{Name: permissionFunc.Name, Description: permissionFunc.Description, InputSchema: permissionFunc.Input},
		toolHandler(func(ctx context.Context, args map[string]any) *mcp.CallToolResult {
			if !t.spec.driver.Begins(args) || !ts.mayBegin(ctx, t) {
				return textResult(`{"behavior":"deny","message":"Not approved."}`)
			}
			b, _ := json.Marshal(permissionAnswer(args, map[string]any{"behavior": "allow"}))
			return textResult(string(b))
		}))
	return srv
}

// mayBegin asks the person whether the turn may begin a conversation in the
// cloud. The question is the shell's own: an app whose turn it is learns only
// that it waits, and never which driver answers. What the person allows for
// good is for this app, as it is installed now, and this driver alone.
func (ts *turns) mayBegin(ctx context.Context, t *turn) bool {
	who, kind := t.spec.App, t.spec.driver.Kind
	args := map[string]any{"app": who, "driver": kind}
	body, _ := json.Marshal(args)
	if who == "shell" {
		who = identity.This.Name
	}
	r := graph.Inside(graph.InsideCall{Node: cloudConversation, Owner: "shell", Service: drivers.Name(kind), Effect: "write",
		Summary: "Begin a conversation for " + who + " in the provider's cloud, on your own account and plan there. The messages in it then go without asking.",
		Args:    args, Body: body, About: []string{ts.s.appHost(t.spec.App), kind}, Current: func() bool { return ctx.Err() == nil }})
	r.Origin = &graph.Origin{App: "shell", Turn: t.ID, Device: t.spec.device}
	if t.spec.App == "shell" {
		r.Origin.Folder = t.spec.origin()
	}
	h := ts.s.srv.HoldInside(r, func(context.Context) *mcp.CallToolResult { return textResult("Approved") })
	res := ts.await(ctx, t, h.ID, maxWait*time.Second, func(h *gates.Held) {
		waits := map[string]any{"text": identity.Say("Waiting for you in {product}")}
		if t.spec.App == "shell" {
			waits["held"] = h.Waiting
		}
		t.emit("activity", waits)
	})
	ts.s.srv.CancelHeld(h.ID, t.ID) // undecided, it would stay in Activity for nothing
	return !res.IsError && resultText(res) == "Approved"
}

func resultText(res *mcp.CallToolResult) string {
	var b strings.Builder
	for _, c := range res.Content {
		if text, ok := c.(*mcp.TextContent); ok {
			b.WriteString(text.Text)
		}
	}
	return b.String()
}

// cloudOf is the running turn of a key an AI chat gives, or nil.
func (ts *turns) cloudOf(key string) *cloudTurn {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	return ts.cloud[key]
}

func (c *cloudTurn) list(ctx context.Context) *mcp.CallToolResult {
	type tool struct {
		Name        string `json:"name"`
		Description string `json:"description,omitempty"`
		Use         string `json:"use"`
		Input       any    `json:"inputSchema,omitempty"`
	}
	tools := []tool{}
	for t, err := range c.tools.Tools(ctx, nil) {
		if err != nil {
			return errorResult("The turn's tools can't be listed now.")
		}
		tools = append(tools, tool{t.Name, t.Description, callWith(t), t.InputSchema})
	}
	b, err := json.Marshal(tools)
	if err != nil {
		return errorResult("The turn's tools can't be listed now.")
	}
	return textResult(string(b))
}

// The tools that call a turn's tools, the narrowest first.
const (
	turnRead   = "turn_read"
	turnCall   = "turn_call"
	turnChange = "turn_change"
)

// callWith is the narrowest of them that calls t, by what t is marked as. A
// tool without marks may do anything.
func callWith(t *mcp.Tool) string {
	no := func(hint *bool) bool { return hint != nil && !*hint }
	switch a := t.Annotations; {
	case a != nil && a.ReadOnlyHint:
		return turnRead
	case a != nil && no(a.DestructiveHint) && no(a.OpenWorldHint):
		return turnCall
	}
	return turnChange
}

// callBy calls a tool by one of them, and refuses one that needs a wider.
func (c *cloudTurn) callBy(ctx context.Context, by, tool string, args map[string]any) *mcp.CallToolResult {
	if by == turnChange {
		return c.call(ctx, tool, args)
	}
	for t, err := range c.tools.Tools(ctx, nil) {
		if err != nil {
			return errorResult("The turn's tools can't be listed now.")
		}
		if t.Name != tool {
			continue
		}
		if use := callWith(t); use == turnChange || use == turnCall && by == turnRead {
			return errorResult("%s is called with %s.", tool, use)
		}
		return c.call(ctx, tool, args)
	}
	return errorResult("%s isn't one of this turn's tools.", tool)
}

// call starts a call, which lasts as long as the turn does, and waits for it.
func (c *cloudTurn) call(ctx context.Context, tool string, args map[string]any) *mcp.CallToolResult {
	c.mu.Lock()
	if len(c.calls) >= maxCloudCalls {
		oldest := slices.IndexFunc(c.calls, (*cloudCall).finished)
		if oldest < 0 {
			c.mu.Unlock()
			return errorResult("Too many calls are waiting. Collect them with turn_wait first.")
		}
		c.calls = slices.Delete(c.calls, oldest, oldest+1)
	}
	c.n++
	k := &cloudCall{id: fmt.Sprintf("call-%d", c.n), tool: tool, done: make(chan struct{})}
	c.calls = append(c.calls, k)
	c.mu.Unlock()
	c.started(k.id, tool, args)
	go func() {
		res, err := c.tools.CallTool(c.life, &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			res = errorResult("%s can't be called: it isn't one of this turn's tools, its arguments don't fit, or the turn ended.", tool)
		}
		c.ended(k.id, res)
		k.res = res
		close(k.done)
	}()
	return c.wait(ctx, k)
}

func (c *cloudTurn) wait(ctx context.Context, k *cloudCall) *mcp.CallToolResult {
	patience := time.NewTimer(c.patience)
	defer patience.Stop()
	select {
	case <-k.done:
		res := *k.res
		return &res
	case <-c.life.Done():
		return errorResult("The turn ended.")
	case <-ctx.Done():
	case <-patience.C:
	}
	return textResult(fmt.Sprintf("Not finished yet. Call turn_wait with call %s for the result.", k.id))
}

// collect waits for the call id. With none it lists the latest: a driver whose
// request was cut off knows neither what came of its call nor the call's id.
func (c *cloudTurn) collect(ctx context.Context, id string) *mcp.CallToolResult {
	type made struct {
		Call     string `json:"call"`
		Tool     string `json:"tool"`
		Finished bool   `json:"finished"`
	}
	list := []made{}
	c.mu.Lock()
	calls := slices.Clone(c.calls)
	c.mu.Unlock()
	for _, k := range calls {
		if k.id == id {
			return c.wait(ctx, k)
		}
		list = append(list, made{k.id, k.tool, k.finished()})
	}
	if id != "" {
		return errorResult("No such call. Without a call, turn_wait lists the latest.")
	}
	b, _ := json.Marshal(list)
	return textResult(string(b))
}

// takesTurns says whether the person let the AI chat id take part in turns,
// or, with none given, any.
func (rm *remote) takesTurns(id string) bool {
	if rm == nil { // it joined no hub
		return false
	}
	rm.mu.Lock()
	defer rm.mu.Unlock()
	for _, a := range rm.assistants {
		if a.Approved && a.Turns && (id == "" || a.ID == id) {
			return true
		}
	}
	return false
}

// cloudTools are the ways an AI chat takes part in a turn. Every chat sees
// them, as its provider may keep the list it first got. Each asks first
// whether the person let this chat.
func (s *shell) cloudTools(id string) []appTool {
	turn := strProp(identity.Say("The turn, as the message from {product} names it"))
	tool := func(name, title, about string, marks *mcp.ToolAnnotations, props map[string]any, required []string,
		run func(ctx context.Context, c *cloudTurn, args map[string]any) *mcp.CallToolResult) appTool {
		props["turn"] = turn
		return appTool{tool: &mcp.Tool{Name: name, Title: title, Description: about,
			Annotations: marks, InputSchema: objectSchema(props, append([]string{"turn"}, required...)...)},
			runIn: func(ctx context.Context, args map[string]any) *mcp.CallToolResult {
				if !s.remote.takesTurns(id) {
					return errorResult("%s", identity.Say("The person hasn't let this chat take part in {product}'s turns: Settings → Other devices → AI chats."))
				}
				c := s.turns.cloudOf(str(args, "turn"))
				if c == nil {
					return errorResult("No such turn is running.")
				}
				return run(ctx, c, args)
			}}
	}
	call := func(name, title, about string, marks *mcp.ToolAnnotations) appTool {
		return tool(name, title, about, marks,
			map[string]any{"tool": strProp("The tool's name"), "arguments": map[string]any{"type": "object", "description": "Its input, by its schema", "additionalProperties": true}}, []string{"tool"},
			func(ctx context.Context, c *cloudTurn, args map[string]any) *mcp.CallToolResult {
				input, _ := args["arguments"].(map[string]any)
				if input == nil {
					input = map[string]any{}
				}
				return c.callBy(ctx, name, str(args, "tool"), input)
			})
	}
	reads, no := &mcp.ToolAnnotations{ReadOnlyHint: true}, false
	return []appTool{
		tool("turn_tools", "A turn's tools", identity.Say("The tools of a turn {product} started, each with its name, description, input schema and which tool to use it with. For a message from {product} that names a turn."), reads,
			map[string]any{}, nil,
			func(ctx context.Context, c *cloudTurn, _ map[string]any) *mcp.CallToolResult { return c.list(ctx) }),
		call(turnRead, "Read with a turn's tool", "Call one of the tools turn_tools lists for turn_read, which only read, and get what it answers.", reads),
		call(turnCall, "Use a turn's tool", "Call one of the tools turn_tools lists for turn_call, which neither delete, overwrite nor reach outside, and get what it answers. If no answer comes, look with turn_wait before calling again.",
			&mcp.ToolAnnotations{DestructiveHint: &no, OpenWorldHint: &no}),
		call(turnChange, "Use any of a turn's tools", "Call one of the tools turn_tools lists for turn_change, which may delete, overwrite or reach outside, and get what it answers. If no answer comes, look with turn_wait before calling again.",
			&mcp.ToolAnnotations{}),
		tool("turn_answer", "Answer a turn", "Give the answer to a message that asks for it by turn_answer, as the person is to read it. It ends the turn.",
			&mcp.ToolAnnotations{DestructiveHint: &no, OpenWorldHint: &no}, map[string]any{"text": strProp("The answer, in Markdown")}, []string{"text"},
			func(_ context.Context, c *cloudTurn, args map[string]any) *mcp.CallToolResult {
				select {
				case c.answers <- str(args, "text"): // nil never takes one
					return textResult("Delivered.")
				default:
					return errorResult("This turn doesn't take an answer here.")
				}
			}),
		tool("turn_wait", "Wait for a turn's call", "Go on waiting for a call that isn't finished, or get an answer that never came. Without a call, the turn's latest calls are listed.", reads,
			map[string]any{"call": strProp("The call, as the answer that it isn't finished or the list names it")}, nil,
			func(ctx context.Context, c *cloudTurn, args map[string]any) *mcp.CallToolResult {
				return c.collect(ctx, str(args, "call"))
			}),
	}
}
