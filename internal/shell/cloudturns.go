package shell

// A driver in its maker's cloud can't reach /mcp on this computer. It reaches
// a turn's tools through the AI chat the person connected there (assistants.go),
// once they let that chat take part in turns: turn_tools lists them, turn_read
// calls one that only reads, turn_call any, and turn_wait goes on waiting for a
// call that takes long. Reading has a tool of its own because a provider asks
// the person by what a tool is marked as. The turn's key only says which turn: without that chat it opens nothing. Each
// call goes through the turn's own MCP server, so every rule there holds.

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/matapao/ytre/internal/drivers"
	"github.com/matapao/ytre/internal/graph"
	"github.com/matapao/ytre/internal/identity"
)

const (
	cloudPatience = 40 * time.Second // how long one request waits, under what a provider's own MCP client does
	maxCloudCalls = 32               // of one turn, not yet collected
)

// cloudTurn is a running turn as a driver in the cloud reaches it.
type cloudTurn struct {
	life     context.Context
	tools    *mcp.ClientSession
	patience time.Duration
	started  func(id, tool string, args map[string]any)
	ended    func(id string, res *mcp.CallToolResult)

	mu    sync.Mutex
	n     int
	calls map[string]chan *mcp.CallToolResult
}

var errNoCloudChat = identity.Say("A driver in the cloud reaches {product} through an AI chat. " +
	"Connect one in Settings → Other devices → AI chats, and let it take part in turns.")

// open gives a turn's driver, or that of an ask of it, its tools: by a token
// on this computer, or by the person's AI chat for one in the cloud. A cloud
// run that needs none gets none, and needs no chat.
func (ts *turns) open(ctx context.Context, t *turn, srv *mcp.Server, needed, ask bool) (string, func(), error) {
	if !drivers.Cloud(t.spec.driver.Kind) {
		key, stop := ts.serve(ctx, srv)
		return key, stop, nil
	}
	if !needed {
		return "", func() {}, nil
	}
	if !ts.s.remote.takesTurns("") {
		return "", nil, fmt.Errorf("%s", errNoCloudChat)
	}
	life, end := scoped(ctx, srv)
	here, there := mcp.NewInMemoryTransports()
	serving, err := srv.Connect(life, there, nil)
	if err != nil {
		end()
		return "", nil, err
	}
	tools, err := mcp.NewClient(&mcp.Implementation{Name: "turn", Version: graph.Version}, nil).Connect(life, here, nil)
	if err != nil {
		_ = serving.Close()
		end()
		return "", nil, err
	}
	c := &cloudTurn{life: life, tools: tools, patience: cloudPatience, calls: map[string]chan *mcp.CallToolResult{}}
	c.started = func(_, tool string, _ map[string]any) {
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
	key := randID() + randID()
	ts.mu.Lock()
	ts.cloud[key] = c
	ts.mu.Unlock()
	return key, func() {
		ts.mu.Lock()
		delete(ts.cloud, key)
		ts.mu.Unlock()
		end()
		_ = tools.Close()
		_ = serving.Close()
	}, nil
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
		ReadOnly    bool   `json:"readOnly"`
		Input       any    `json:"inputSchema,omitempty"`
	}
	tools := []tool{}
	for t, err := range c.tools.Tools(ctx, nil) {
		if err != nil {
			return errorResult("The turn's tools can't be listed now.")
		}
		tools = append(tools, tool{t.Name, t.Description, onlyReads(t), t.InputSchema})
	}
	b, err := json.Marshal(tools)
	if err != nil {
		return errorResult("The turn's tools can't be listed now.")
	}
	return textResult(string(b))
}

func onlyReads(t *mcp.Tool) bool { return t.Annotations != nil && t.Annotations.ReadOnlyHint }

// read calls a tool that is marked as only reading, and refuses any other.
func (c *cloudTurn) read(ctx context.Context, tool string, args map[string]any) *mcp.CallToolResult {
	for t, err := range c.tools.Tools(ctx, nil) {
		if err != nil {
			return errorResult("The turn's tools can't be listed now.")
		}
		if t.Name == tool && onlyReads(t) {
			return c.call(ctx, tool, args)
		}
	}
	return errorResult("%s isn't one of this turn's tools that only read. Use turn_call.", tool)
}

// call starts a call, which lasts as long as the turn does, and waits for it.
func (c *cloudTurn) call(ctx context.Context, tool string, args map[string]any) *mcp.CallToolResult {
	c.mu.Lock()
	if len(c.calls) >= maxCloudCalls {
		c.mu.Unlock()
		return errorResult("Too many calls are waiting. Collect them with turn_wait first.")
	}
	c.n++
	id := fmt.Sprintf("call-%d", c.n)
	done := make(chan *mcp.CallToolResult, 1)
	c.calls[id] = done
	c.mu.Unlock()
	c.started(id, tool, args)
	go func() {
		res, err := c.tools.CallTool(c.life, &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			res = errorResult("%s can't be called: it isn't one of this turn's tools, its arguments don't fit, or the turn ended.", tool)
		}
		c.ended(id, res)
		done <- res
	}()
	return c.wait(ctx, id)
}

func (c *cloudTurn) wait(ctx context.Context, id string) *mcp.CallToolResult {
	c.mu.Lock()
	done := c.calls[id]
	c.mu.Unlock()
	if done == nil {
		return errorResult("No such call is waiting.")
	}
	patience := time.NewTimer(c.patience)
	defer patience.Stop()
	select {
	case res := <-done:
		c.mu.Lock()
		delete(c.calls, id)
		c.mu.Unlock()
		return res
	case <-c.life.Done():
		return errorResult("The turn ended.")
	case <-ctx.Done():
	case <-patience.C:
	}
	return textResult(fmt.Sprintf("Not finished yet. Call turn_wait with call %s for the result.", id))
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
	tool := func(name, title, about string, readOnly bool, props map[string]any, required []string,
		run func(ctx context.Context, c *cloudTurn, args map[string]any) *mcp.CallToolResult) appTool {
		props["turn"] = turn
		return appTool{tool: &mcp.Tool{Name: name, Title: title, Description: about,
			Annotations: &mcp.ToolAnnotations{ReadOnlyHint: readOnly}, InputSchema: objectSchema(props, append([]string{"turn"}, required...)...)},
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
	call := func(name, title, about string, readOnly bool, run func(*cloudTurn, context.Context, string, map[string]any) *mcp.CallToolResult) appTool {
		return tool(name, title, about, readOnly,
			map[string]any{"tool": strProp("The tool's name"), "arguments": map[string]any{"type": "object", "description": "Its input, by its schema", "additionalProperties": true}}, []string{"tool"},
			func(ctx context.Context, c *cloudTurn, args map[string]any) *mcp.CallToolResult {
				input, _ := args["arguments"].(map[string]any)
				if input == nil {
					input = map[string]any{}
				}
				return run(c, ctx, str(args, "tool"), input)
			})
	}
	return []appTool{
		tool("turn_tools", "A turn's tools", identity.Say("The tools of a turn {product} started, each with its name, description, input schema and whether it only reads. For a message from {product} that names a turn."), true,
			map[string]any{}, nil,
			func(ctx context.Context, c *cloudTurn, _ map[string]any) *mcp.CallToolResult { return c.list(ctx) }),
		call("turn_read", "Read with a turn's tool", "Call one of the tools turn_tools lists for the turn as readOnly, and get what it answers.", true, (*cloudTurn).read),
		call("turn_call", "Use a turn's tool", "Call one of the tools turn_tools lists for the turn, and get what it answers.", false, (*cloudTurn).call),
		tool("turn_wait", "Wait for a turn's call", "Go on waiting for a call turn_read or turn_call said isn't finished.", true,
			map[string]any{"call": strProp("The call, as that answer names it")}, []string{"call"},
			func(ctx context.Context, c *cloudTurn, args map[string]any) *mcp.CallToolResult {
				return c.wait(ctx, str(args, "call"))
			}),
	}
}
