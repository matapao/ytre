package shell

// An app's own turn may call the app's declared operations (app.json's
// operations, internal/operations), each the tool <app>.<operation>. A call
// goes by name to a page of the app that serves it, as a page's own call
// does, stamped as the turn's.

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/matapao/ytre/internal/gates"
	"github.com/matapao/ytre/internal/graph"
	"github.com/matapao/ytre/internal/jsonutil"
	"github.com/matapao/ytre/internal/operations"
)

// turnOperations are the declared operations spec names, as its app
// declares them now, each claimed as its tool's name.
func (ts *turns) turnOperations(spec *turnSpec, claim func(string) error) ([]operations.Operation, error) {
	if len(spec.Operations) == 0 {
		return nil, nil
	}
	app, _ := ts.s.installed(spec.App)
	ops := make([]operations.Operation, 0, len(spec.Operations))
	for _, name := range spec.Operations {
		i := slices.IndexFunc(app.operations, func(op operations.Operation) bool { return op.Name == name })
		if i < 0 {
			return nil, fmt.Errorf("%s declares no operation %q", spec.App, name)
		}
		if err := claim(operations.ToolName(spec.App, name)); err != nil {
			return nil, err
		}
		ops = append(ops, app.operations[i])
	}
	return ops, nil
}

// operationTool is op as the turn's runtime lists it: its schemas as the app
// wrote them.
func operationTool(app string, op *operations.Operation) *mcp.Tool {
	t := &mcp.Tool{Name: operations.ToolName(app, op.Name), Title: op.Title, Description: op.Description,
		InputSchema: op.InputSchema, OutputSchema: op.OutputSchema}
	if a := op.Annotations; a != nil {
		t.Annotations = &mcp.ToolAnnotations{ReadOnlyHint: op.ReadOnly(),
			DestructiveHint: a.DestructiveHint, IdempotentHint: a.IdempotentHint != nil && *a.IdempotentHint, OpenWorldHint: a.OpenWorldHint}
	}
	return t
}

// operation carries out the turn's call to its app's operation op, with the
// arguments as the runtime sent them.
func (ts *turns) operation(ctx context.Context, t *turn, op *operations.Operation, raw json.RawMessage) *mcp.CallToolResult {
	app, name := t.spec.App, operations.ToolName(t.spec.App, op.Name)
	args, err := gates.DecodeArguments(raw)
	if err != nil {
		return errorResult("%s", err)
	}
	if len(raw) == 0 {
		raw = json.RawMessage("{}")
	}
	var out *mcp.CallToolResult
	defer func() { t.emit("tool", map[string]any{"name": name, "arguments": graph.Redact(args), "result": out}) }()
	if err := op.CheckInput(args); err != nil {
		out = errorResult("Invalid arguments: %s", err)
		return out
	}
	quoted, _ := json.Marshal(name)
	body := slices.Concat([]byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":`), quoted,
		[]byte(`,"arguments":`), raw, []byte(`,"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}}}`))
	grant, from := operations.CallGrant(app, t.spec.Operations...), ts.s.stamp(app, "turn\x00"+t.ID)
	call := func(ctx context.Context) *mcp.CallToolResult {
		ctx, cancel := context.WithTimeout(ctx, maxWait*time.Second)
		defer cancel()
		answer, err := ts.s.ops.Call(ctx, grant, app, op.Name, from, body)
		if err != nil {
			_, text := operations.Failed(err)
			return errorResult("%s: %s.", name, text)
		}
		return operationResult(op, answer)
	}
	generation := ts.s.appHost(app)
	var input map[string]any
	_ = json.Unmarshal(op.InputSchema, &input) // read as a schema when it was declared
	source, tool := graph.OperationSource(generation, op.Tool(app))
	r := graph.Inside(graph.InsideCall{Node: name, Owner: app, Service: app, Summary: op.Description, Effect: op.Effect(), Source: source, Tool: tool,
		Input: input, Args: args, Body: body, Current: func() bool {
			a, ok := ts.s.installed(app)
			return ok && ts.s.appHost(app) == generation && slices.ContainsFunc(a.operations, func(o operations.Operation) bool { return o.Name == op.Name })
		}})
	r.Origin = &graph.Origin{App: app, Folder: t.spec.origin(), Turn: t.ID, Device: t.spec.device}
	// Where it waits for the person, they approve these exact bytes.
	if h := ts.s.srv.HoldInside(r, call); h.ID == "" {
		out = h.Final
	} else {
		out = ts.awaitHeld(ctx, t, h.ID, maxWait*time.Second)
	}
	return out
}

// operationResult is the page's answer as the runtime gets it: the
// structured content as the page wrote it, and the same as text for
// clients that read only text.
func operationResult(op *operations.Operation, answer []byte) *mcp.CallToolResult {
	var r struct {
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
		Result *struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
			StructuredContent json.RawMessage `json:"structuredContent"`
		} `json:"result"`
	}
	switch {
	case json.Unmarshal(answer, &r) != nil:
		return errorResult("The answer isn't a JSON-RPC response.")
	case r.Error != nil:
		return errorResult("%s", r.Error.Message)
	case r.Result == nil:
		return errorResult("The answer has no result.")
	case r.Result.IsError:
		if len(r.Result.Content) > 0 && r.Result.Content[0].Text != "" {
			return errorResult("%s", r.Result.Content[0].Text)
		}
		return errorResult("The operation failed.")
	}
	var v any
	if err := jsonutil.Decode(r.Result.StructuredContent, &v); err != nil {
		return errorResult("The result isn't JSON.")
	}
	if err := op.CheckOutput(v); err != nil {
		return errorResult("The result doesn't match its schema: %s", err)
	}
	return &mcp.CallToolResult{StructuredContent: r.Result.StructuredContent,
		Content: []mcp.Content{&mcp.TextContent{Text: string(r.Result.StructuredContent)}}}
}
