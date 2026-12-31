package graph

// Client kinds. A kind knows how to talk to one sort of thing on the other
// side of a node. Everything else (the graph, the gates, the approvals API,
// search, attachments) only ever sees what a kind returns:
//
//   - a payload: plain JSON that says exactly what will be sent. It is what
//     binds a request to the wire. Approvers see a display copy with private
//     fields removed. Credentials stay with the configured client.
//   - an Outcome: the text, other parts and data that came back.
//   - discovered tools: ordinary nodes whose "call" is the kind's own JSON.
//
// Two kinds exist now: http and mcp, both reached at an address. Another
// kind (a queue, a database) is one more type implementing clientKind and
// conn, registered in kinds; nothing else changes. No kind starts a program.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/matapao/indre/x/reach"
	"github.com/matapao/ytre/internal/jsonutil"
	"github.com/matapao/ytre/internal/textutil"
)

type clientKind interface {
	// Open prepares a client from its JSON in the graph file.
	Open(c *Client) (conn, error)
}

type conn interface {
	// Plan turns a node's call (the kind's JSON) and arguments into the
	// payload to send. planned.ReadOnly says whether the call only reads, when
	// the kind can tell (an HTTP GET); annotations may only increase caution.
	Plan(call json.RawMessage, args map[string]any) (p planned, err error)
	// PlanDiscover does the same for finding tools.
	PlanDiscover(spec json.RawMessage) (planned, error)
	// Send transmits a payload, exactly.
	Send(ctx context.Context, payload map[string]any) (*Outcome, error)
	// Tools reads the tools a discovery found. Each node's Behind.Call is
	// the kind's JSON for calling it; the runtime fills in the client.
	Tools(spec json.RawMessage, out *Outcome) ([]Discovered, error)
	close()
}

type planned struct {
	Payload  map[string]any
	Line     string // one line for people: "GET https://…", "MCP tools/call lookup at …"
	ReadOnly bool
	rename   map[string]string // service field names also determine which arguments are private
	question bool              // sent to an address that answers questions, or may change something: it can't be told which
}

// Discovered is a tool a discovery found, under its source's name for it.
type Discovered struct {
	Name string
	Node *Node
}

var kinds = map[string]clientKind{"http": httpKind{}, "mcp": mcpKind{}}

func kindNames() []string { return slices.Sorted(maps.Keys(kinds)) }

// maxTimeout is the longest a client may ask for.
const maxTimeout = 24 * time.Hour

func timeoutOf(c *Client) time.Duration {
	if c.TimeoutSec > 0 {
		return time.Duration(min(c.TimeoutSec, int(maxTimeout/time.Second))) * time.Second
	}
	return 60 * time.Second
}

// ------------------------------------------------------------------ http ---

type httpKind struct{}

const maxServiceResponse = 16 << 20

type httpConn struct {
	c    *Client
	base string
	hc   *http.Client
}

type httpConfig struct {
	BaseURL string `json:"base_url"`
}

func (httpKind) Open(c *Client) (conn, error) {
	var cfg httpConfig
	if err := json.Unmarshal(c.raw, &cfg); err != nil {
		return nil, err
	}
	if cfg.BaseURL == "" {
		return nil, fmt.Errorf("http clients need base_url")
	}
	base := c.openEndpoint(cfg.BaseURL)
	if err := ValidateAddress(base); err != nil {
		return nil, err
	}
	return newHTTPConn(c, base), nil
}

func newHTTPConn(c *Client, base string) *httpConn {
	return &httpConn{c: c, base: base, hc: reach.Client(reach.Anywhere.Transport(), timeoutOf(c))}
}

func (h *httpConn) close() { h.hc.CloseIdleConnections() }

// httpCall is the JSON of an http node's call.
type httpCall struct {
	Method string   `json:"method"`
	Path   string   `json:"path"`            // "/orders/{id}"; {x} filled from arguments
	Query  []string `json:"query,omitempty"` // arguments sent as query parameters; the rest go in the body
	// OpenAPI operations retain the body shape and required fields. A
	// property called "body" must not be mistaken for a whole JSON body.
	Body           string   `json:"body,omitempty"` // fields | value | none
	Required       []string `json:"required,omitempty"`
	BodyRequired   bool     `json:"bodyRequired,omitempty"`
	RequiredIfBody []string `json:"requiredIfBody,omitempty"`
	// Rename: the API's own name for an argument, where it differs.
	Rename map[string]string `json:"rename,omitempty"`
	// Within: the call may go to this path of the service and any under it, with any query: to the one its argument
	// "path" gives, or to Start (a source, of which only the address is known).
	Within string `json:"within,omitempty"`
	Start  string `json:"start,omitempty"`
	// Save: the answer is a file, kept in the caller's folder (save.go).
	Save *save `json:"save,omitempty"`
}

// maxSourcePath is the longest path and query a call within an address may give.
const maxSourcePath = 8 << 10

// place is where a call within an address goes, as the arguments say.
func (c httpCall) place(args map[string]any) (string, error) {
	v, given := args["path"]
	if path, ok := v.(string); given && !ok || len(path) > maxSourcePath {
		return "", errors.New("the path must be text, of up to 8 KiB")
	} else if path != "" {
		return path, nil
	}
	return c.Start, nil
}

// Within says whether an address has the path dir or one under it. A path that climbs has neither, however the
// service would read it.
func Within(dir, address string) bool {
	u, err := url.Parse(address)
	if err != nil {
		return false
	}
	for part := range strings.FieldsFuncSeq(u.Path, func(r rune) bool { return r == '/' || r == '\\' }) {
		if part == "." || part == ".." {
			return false
		}
	}
	dir = strings.TrimRight(dir, "/")
	return strings.TrimRight(u.Path, "/") == dir || strings.HasPrefix(u.Path, dir+"/")
}

func (c httpCall) readOnly() bool {
	return strings.EqualFold(c.Method, "GET") || strings.EqualFold(c.Method, "HEAD")
}

func (h *httpConn) abs(path string) (string, error) {
	address := path
	if !strings.HasPrefix(path, "http://") && !strings.HasPrefix(path, "https://") {
		if path != "" && !strings.HasPrefix(path, "/") && !strings.HasPrefix(path, "?") {
			return "", fmt.Errorf("a service path must begin with /")
		}
		address = strings.TrimRight(h.base, "/") + path
	}
	if !sameOrigin(h.base, address) {
		return "", fmt.Errorf("request must stay on the configured service origin")
	}
	return address, nil
}

// display is a call's address as it is shown: without the path and query of the
// service's own address, which can hold a key, and whole where the call names
// another.
func (h *httpConn) display(address string) string {
	base := strings.TrimRight(h.base, "/")
	path, under := strings.CutPrefix(address, base)
	switch {
	case under && strings.Contains(base, "?"): // what follows is in the query too, and can't be told from a key
		return DisplayEndpoint(address)
	case under && (path == "" || path[0] == '/' || path[0] == '?'):
		address = DisplayEndpoint(base) + path
	}
	return strings.ReplaceAll(address, url.QueryEscape(hidden), hidden)
}

// paramText is an argument as a URL's path or query carries it: a string,
// a number as it was written, or true or false; never a list, an object or
// null in Go's print form.
func paramText(v any) (string, bool) {
	switch v := v.(type) {
	case string:
		return v, true
	case json.Number:
		return v.String(), true
	case bool:
		return strconv.FormatBool(v), true
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64), true
	case int:
		return strconv.Itoa(v), true
	}
	return "", false
}

func (h *httpConn) Plan(call json.RawMessage, args map[string]any) (planned, error) {
	var c httpCall
	if err := json.Unmarshal(call, &c); err != nil {
		return planned{}, fmt.Errorf("http call: %w", err)
	}
	if c.Method == "" {
		c.Method = "POST"
	}
	c.Method = strings.ToUpper(c.Method)
	for _, field := range c.Required {
		if _, ok := args[field]; !ok {
			return planned{}, fmt.Errorf("missing required argument %s", field)
		}
	}
	rest := map[string]any{}
	maps.Copy(rest, args)
	var missing, bad []string
	path := pathParam.ReplaceAllStringFunc(c.Path, func(m string) string {
		k := m[1 : len(m)-1]
		v, ok := args[k]
		if !ok {
			missing = append(missing, k)
			return m
		}
		delete(rest, k)
		// One segment of the path, never one that leaves it ("." or "..").
		text, ok := paramText(v)
		if !ok || text == "" || text == "." || text == ".." {
			bad = append(bad, k)
			return m
		}
		return url.PathEscape(text)
	})
	if len(missing) > 0 {
		return planned{}, fmt.Errorf("missing argument(s): %s", strings.Join(missing, ", "))
	}
	if len(bad) > 0 {
		return planned{}, fmt.Errorf("invalid path argument(s): %s", strings.Join(bad, ", "))
	}
	if c.Within != "" {
		var err error
		if path, err = c.place(args); err != nil {
			return planned{}, err
		}
		delete(rest, "path")
	}
	var kept map[string]any
	if c.Save != nil {
		var err error
		if kept, err = c.Save.plan(args); err != nil {
			return planned{}, err
		}
		delete(rest, c.Save.To)
	}
	named := func(k string) string {
		if n := c.Rename[k]; n != "" {
			return n
		}
		return k
	}
	q := url.Values{}
	for _, k := range c.Query {
		if v, ok := rest[k]; ok {
			if q.Has(named(k)) {
				return planned{}, fmt.Errorf("ambiguous query parameter %s", named(k))
			}
			delete(rest, k)
			// A list is the parameter once for each of its values; null is the parameter not given.
			values, isList := v.([]any)
			if !isList && v != nil {
				values = []any{v}
			}
			for _, each := range values {
				text, ok := paramText(each)
				if !ok {
					return planned{}, fmt.Errorf("invalid query argument %s", k)
				}
				q.Add(named(k), text)
			}
		}
	}
	mapped := make(map[string]any, len(rest))
	for k, v := range rest {
		if _, ok := mapped[named(k)]; ok {
			return planned{}, fmt.Errorf("ambiguous field %s", named(k))
		}
		mapped[named(k)] = v
	}
	rest = mapped
	u, err := h.abs(path)
	if err != nil {
		return planned{}, err
	}
	if c.Within != "" && !Within(c.Within, u) {
		return planned{}, errors.New("the address is outside the one this tool may reach")
	}
	if len(q) > 0 {
		sep := "?"
		if strings.Contains(u, "?") {
			sep = "&"
		}
		u += sep + q.Encode()
	}
	p := map[string]any{"method": c.Method, "url": u}
	if kept != nil {
		p["save"] = kept
	}
	switch {
	case c.BodyRequired && len(rest) == 0:
		return planned{}, fmt.Errorf("a request body is required")
	case c.readOnly() || c.Body == "none":
		if len(rest) != 0 {
			return planned{}, fmt.Errorf("unexpected arguments for a call without a request body")
		}
	case len(rest) != 0 || (c.Method != "DELETE" && c.Body == ""):
		for _, field := range c.RequiredIfBody {
			if _, ok := rest[field]; !ok {
				return planned{}, fmt.Errorf("missing required body field %s", field)
			}
		}
		payload := any(rest)
		if b, ok := rest["body"]; ok && len(rest) == 1 && c.Body != "fields" {
			payload = b
		} else if c.Body == "value" {
			return planned{}, fmt.Errorf("expected a single body argument")
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			return planned{}, fmt.Errorf("invalid request body")
		}
		p["body"] = string(raw)
	}
	return planned{Payload: p, Line: c.Method + " " + u, ReadOnly: c.readOnly(), rename: c.Rename, question: c.Within != "" && !c.readOnly()}, nil
}

// An http discovery reads an OpenAPI 3 JSON document: {"openapi": "/openapi.json"}.
func (h *httpConn) PlanDiscover(spec json.RawMessage) (planned, error) {
	var s struct {
		OpenAPI string `json:"openapi"`
	}
	if err := json.Unmarshal(spec, &s); err != nil || s.OpenAPI == "" {
		return planned{}, fmt.Errorf("http discover needs {\"openapi\": URL or path}")
	}
	u, err := h.abs(s.OpenAPI)
	if err != nil {
		return planned{}, err
	}
	return planned{Payload: map[string]any{"method": "GET", "url": u}, Line: "GET " + u, ReadOnly: true}, nil
}

func (h *httpConn) Send(ctx context.Context, p map[string]any) (*Outcome, error) {
	method, _ := p["method"].(string)
	u, _ := p["url"].(string)
	if !sameOrigin(h.base, u) {
		return nil, fmt.Errorf("request must stay on the configured service origin")
	}
	var body io.Reader
	if b, ok := p["body"].(string); ok {
		body = strings.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return nil, fmt.Errorf("invalid service request")
	}
	req.Header.Set("Accept", "application/json")
	if to, ok := p["save"].(map[string]any); ok && to["from"] == nil {
		req.Header.Set("Accept", "*/*")
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range h.c.headers {
		req.Header.Set(k, v)
	}
	var authFailed func()
	if h.c.auth != nil {
		signed, failed, err := h.c.auth(ctx)
		if err != nil {
			return nil, err
		}
		authFailed = failed
		for k, v := range signed {
			req.Header.Set(k, v)
		}
	}
	if chain := chainFrom(ctx); len(chain) > 0 {
		req.Header.Set(ChainHeader, strings.Join(chain, ","))
	}
	resp, err := h.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("service request failed")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusUnauthorized && authFailed != nil {
		authFailed()
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxServiceResponse+1))
	if err != nil {
		return nil, fmt.Errorf("incomplete service response")
	}
	if len(raw) > maxServiceResponse {
		return nil, fmt.Errorf("service response exceeds 16 MiB")
	}
	if h.c.Open {
		if raw, err = readable(raw, resp.Header.Get("Content-Type")); err != nil {
			return nil, err
		}
	}
	if resp.StatusCode >= 300 {
		why := ""
		if h.c.Open {
			why = refusal(raw, resp.Header.Get("Location"))
		}
		return nil, fmt.Errorf("HTTP %d%s", resp.StatusCode, why)
	}
	// Keep the bounded wire text. Pretty printing a deeply nested document
	// could expand a small response far beyond the response limit.
	var parsed any
	if jsonutil.Decode(raw, &parsed) != nil {
		parsed = nil
	}
	return &Outcome{Text: string(raw), Data: parsed, TextIsData: parsed != nil}, nil
}

// readable is an answer as text. An older service may send a page or a table in Latin-1.
func readable(raw []byte, contentType string) ([]byte, error) {
	if utf8.Valid(raw) {
		return raw, nil
	}
	if kind, _, _ := mime.ParseMediaType(contentType); !strings.HasPrefix(kind, "text/") {
		return nil, errors.New("the answer isn't text")
	}
	text := make([]rune, len(raw))
	for i, b := range raw {
		text[i] = rune(b)
	}
	return []byte(string(text)), nil
}

// refusal is how a service that holds no key of ours says why it refused a call, or where it has moved.
func refusal(raw []byte, moved string) string {
	if moved != "" {
		return ", moved to " + textutil.Clip(textutil.FirstLine(moved), 300)
	}
	if why := strings.Join(strings.Fields(string(raw[:min(len(raw), 4<<10)])), " "); why != "" {
		return ": " + textutil.Clip(strings.ToValidUTF8(why, ""), 300)
	}
	return ""
}

func (h *httpConn) Tools(_ json.RawMessage, out *Outcome) ([]Discovered, error) {
	found, left, err := fromOpenAPI(out.Text)
	out.LeftOut = left
	return found, err
}

// ------------------------------------------------------------------- mcp ---

type mcpKind struct{}

// An mcp client is reached over Streamable HTTP at its "url".
type mcpConn struct {
	c         *Client
	url       string
	active    sync.RWMutex
	closed    bool
	mu        sync.Mutex
	session   *mcp.ClientSession
	transport *http.Transport
}

type mcpConfig struct {
	URL     string          `json:"url"`
	Command json.RawMessage `json:"command"` // refused: ytre starts no MCP server
}

func (mcpKind) Open(c *Client) (conn, error) {
	var cfg mcpConfig
	if err := json.Unmarshal(c.raw, &cfg); err != nil {
		return nil, err
	}
	if len(cfg.Command) > 0 {
		return nil, fmt.Errorf("an mcp client is reached at its url: no program is started for it")
	}
	if cfg.URL == "" {
		return nil, fmt.Errorf("mcp clients need url")
	}
	cfg.URL = c.openEndpoint(cfg.URL)
	if err := ValidateAddress(cfg.URL); err != nil {
		return nil, err
	}
	return newMCPConn(c, cfg.URL), nil
}

func newMCPConn(c *Client, endpoint string) *mcpConn {
	return &mcpConn{c: c, url: endpoint, transport: reach.Anywhere.Transport()}
}

// where names the server for people and for payloads.
func (m *mcpConn) where() string { return DisplayEndpoint(m.url) }

// mcpCall is the JSON of an mcp node's call: {"tool": "lookup"}.
type mcpCall struct {
	Tool string `json:"tool"`
}

// MCPTool is the tool an mcp node's call names on its server, or "".
func (n *Node) MCPTool() string {
	var c mcpCall
	if n.Behind == nil || json.Unmarshal(n.Behind.Call, &c) != nil {
		return ""
	}
	return c.Tool
}

func (m *mcpConn) Plan(call json.RawMessage, args map[string]any) (planned, error) {
	var c mcpCall
	if err := json.Unmarshal(call, &c); err != nil || c.Tool == "" {
		return planned{}, fmt.Errorf("mcp call needs {\"tool\": name}")
	}
	if args == nil {
		args = map[string]any{}
	}
	u := m.where()
	return planned{Payload: map[string]any{"method": "tools/call", "server": u, "tool": c.Tool, "arguments": args},
		Line: "MCP tools/call " + c.Tool + " at " + u}, nil
}

// An mcp discovery lists the server's tools: {}.
func (m *mcpConn) PlanDiscover(json.RawMessage) (planned, error) {
	u := m.where()
	return planned{Payload: map[string]any{"method": "tools/list", "server": u}, Line: "MCP tools/list at " + u, ReadOnly: true}, nil
}

type headerTransport struct {
	origin  string
	headers map[string]string
	base    http.RoundTripper
}

func (t headerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if !sameOrigin(t.origin, r.URL.String()) {
		return nil, fmt.Errorf("MCP request left its service origin")
	}
	r = r.Clone(r.Context())
	for k, v := range t.headers {
		r.Header.Set(k, v)
	}
	res, err := t.base.RoundTrip(r)
	if err != nil {
		return nil, err
	}
	// The SDK reads complete JSON and error bodies. An event stream can
	// outlive many calls, so it has no cumulative HTTP body limit.
	media, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if media != "text/event-stream" || res.StatusCode >= 300 {
		res.Body = http.MaxBytesReader(nil, res.Body, maxServiceResponse)
	}
	return res, nil
}

func (m *mcpConn) connect(ctx context.Context, u string) (*mcp.ClientSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if ctx.Err() != nil || m.c.lifetime.Err() != nil {
		return nil, fmt.Errorf("MCP connection cancelled")
	}
	if m.session != nil {
		return m.session, nil
	}
	if m.where() != u {
		return nil, fmt.Errorf("the approved server %q is no longer this client's", u)
	}
	t := &mcp.StreamableClientTransport{Endpoint: m.url,
		HTTPClient: reach.Client(headerTransport{origin: m.url, headers: m.c.headers, base: m.transport}, 0)} // each call has its own deadline
	client := mcp.NewClient(&mcp.Implementation{Name: "webapps", Version: Version}, nil)
	s, err := client.Connect(ctx, t, nil)
	if err != nil {
		return nil, fmt.Errorf("cannot connect to %s", u)
	}
	m.session = s
	return s, nil
}

// Let the SDK finish cancelling active calls before it sends the session's
// DELETE. Some peers wait for all calls to return before replying to DELETE.
func (m *mcpConn) close() {
	m.active.Lock()
	defer m.active.Unlock()
	m.closed = true
	m.reset(nil)
}

// Only reset the failed session. A concurrent call may have reconnected.
// Passing nil closes the whole withdrawn client.
func (m *mcpConn) reset(failed *mcp.ClientSession) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if failed == nil || m.session == failed {
		if m.session != nil {
			_ = m.session.Close()
			m.session = nil
		}
		m.transport.CloseIdleConnections()
	}
}

func (m *mcpConn) Send(ctx context.Context, p map[string]any) (*Outcome, error) {
	m.active.RLock()
	defer m.active.RUnlock()
	if m.closed {
		return nil, fmt.Errorf("MCP connection withdrawn")
	}
	u, _ := p["server"].(string)
	s, err := m.connect(ctx, u)
	if err != nil {
		return nil, err
	}
	switch p["method"] {
	case "tools/list":
		out, err := discoverMCP(func(cursor string) (*mcp.ListToolsResult, error) {
			return s.ListTools(ctx, &mcp.ListToolsParams{Cursor: cursor})
		})
		if err != nil && ctx.Err() == nil {
			m.reset(s) // discard the rejected pages in this session's tools cache
		}
		return out, err
	case "tools/call":
		tool, _ := p["tool"].(string)
		params := &mcp.CallToolParams{Name: tool, Arguments: p["arguments"]}
		if chain := chainFrom(ctx); len(chain) > 0 {
			params.Meta = mcp.Meta{ChainMeta: chain}
		}
		r, err := s.CallTool(ctx, params)
		if err != nil {
			// Cancelling this call must not close other calls' shared session.
			if ctx.Err() == nil {
				m.reset(s)
			}
			return nil, fmt.Errorf("MCP call failed")
		}
		text, rest := partsOf(r)
		if r.IsError {
			return nil, fmt.Errorf("%s", Redact(text))
		}
		return &Outcome{Text: text, Content: rest, Data: r.StructuredContent}, nil
	}
	return nil, fmt.Errorf("mcp: unknown method %v", p["method"])
}

// Bound the whole listing, even when a server returns empty pages or
// repeats a cursor. Never install a partial list as the new set of tools.
func discoverMCP(list func(string) (*mcp.ListToolsResult, error)) (*Outcome, error) {
	const maxPages = 1024
	seen := make(map[string]bool)
	var tools []*mcp.Tool
	remaining := maxServiceResponse
	for cursor := ""; ; {
		if seen[cursor] || len(seen) >= maxPages {
			return nil, fmt.Errorf("MCP tool listing did not end")
		}
		seen[cursor] = true
		page, err := list(cursor)
		if err != nil || page == nil {
			return nil, fmt.Errorf("MCP discovery failed")
		}
		// The SDK retains the complete page, including metadata and its cursor.
		raw, err := json.Marshal(page)
		if err != nil || len(raw) > remaining {
			return nil, fmt.Errorf("MCP tool listing too large or invalid")
		}
		remaining -= len(raw)
		tools = append(tools, page.Tools...)
		cursor = page.NextCursor
		if cursor == "" {
			break
		}
	}
	data := map[string]any{"tools": tools}
	raw, err := json.Marshal(data)
	if err != nil || len(raw) > maxServiceResponse {
		return nil, fmt.Errorf("MCP tool listing too large or invalid")
	}
	return &Outcome{Text: string(raw), Data: data, TextIsData: true}, nil
}

func (m *mcpConn) Tools(_ json.RawMessage, out *Outcome) ([]Discovered, error) {
	data, _ := out.Data.(map[string]any)
	list, _ := data["tools"].([]*mcp.Tool)
	found := make([]Discovered, 0, len(list))
	for _, t := range list {
		if t == nil || t.Name == "" {
			out.LeftOut = append(out.LeftOut, "a tool without a name")
			continue
		}
		ann := map[string]any{}
		if a := t.Annotations; a != nil {
			ann["readOnlyHint"], ann["idempotentHint"] = a.ReadOnlyHint, a.IdempotentHint
			if a.DestructiveHint != nil {
				ann["destructiveHint"] = *a.DestructiveHint
			}
			if a.OpenWorldHint != nil {
				ann["openWorldHint"] = *a.OpenWorldHint
			}
		}
		in, _ := t.InputSchema.(map[string]any)
		outS, _ := t.OutputSchema.(map[string]any)
		call, _ := json.Marshal(mcpCall{Tool: t.Name})
		found = append(found, Discovered{Name: t.Name, Node: &Node{Title: t.Title, Description: t.Description, InputSchema: in, OutputSchema: outS,
			Annotations: ann, Behind: &Behind{Call: call}}})
	}
	return found, nil
}
