package graph

// The runtime: what calling a node does. A node opens other nodes, or plans a
// request through its client's kind; a planned request is sent exactly as
// planned. Discovery is a request too: what it finds is held as Discovered
// nodes and becomes part of the graph only when committed.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/matapao/ytre/internal/resources"
	"github.com/matapao/ytre/internal/textutil"
)

// Outcome is what came back from a request.
type Outcome struct {
	Text       string        // what the caller reads
	Content    []mcp.Content // what an MCP tool answered besides text, as MCP gives it; Text says where each part was
	Data       any           // structured result, when there is one
	TextIsData bool          // the complete JSON is already present in Text
	LeftOut    []string      // a discovery's: what it found and can't offer, each with why, once Found has read it
}

// Request binds a display copy to an immutable wire payload. Settings and
// credentials are private to the client and never part of the display.
type Request struct {
	Node     string         `json:"node"`
	Title    string         `json:"title,omitempty"`
	Client   string         `json:"client"`
	Kind     string         `json:"kind"`
	Line     string         `json:"line"`
	Payload  map[string]any `json:"payload"`
	Headers  []string       `json:"headers,omitempty"` // header names only; values are never shown
	Discover bool           `json:"discover,omitempty"`
	// Arguments: what the caller gave the node, as it gave them (or as the
	// person approved them instead). Not part of the digest.
	Arguments map[string]any `json:"arguments,omitempty"`
	Effect    string         `json:"effect"` // read | write | destructive write
	Digest    string         `json:"digest"`

	// For people: what this is, in plain words. Not part of the digest.
	Service string   `json:"service"`
	Action  string   `json:"action"` // Look up | Change | Delete or overwrite | Send for processing | Ask | Discover tools
	Summary string   `json:"summary,omitempty"`
	Fields  []Field  `json:"fields,omitempty"`
	AskedBy string   `json:"askedBy,omitempty"`
	Chain   []string `json:"chain,omitempty"` // the calls this one is part of, outermost first, ending with this one

	// Where a call made in an app's turn comes from, and whether an answer
	// without a warning goes back to it with no one asked.
	Origin    *Origin `json:"-"`
	AutoInbox bool    `json:"-"`

	Owner    string `json:"owner,omitempty"`    // the app providing this tool
	Incoming bool   `json:"incoming,omitempty"` // Service asks this from outside, and it waits in the inbox
	Caller   string `json:"-"`                  // authenticated rule and quota scope
	Target   string `json:"-"`                  // the precise tool, service and account
	Source   string `json:"-"`                  // what an app's turn uses it of: a service, or the app's own operations (SourceOf)
	Tool     string `json:"-"`                  // that tool of the source, as it is defined now
	Secret   bool   `json:"-"`
	graph    *Graph
	node     *Node
	client   *Client
	account  string
	channel  *channel
	lifetime context.Context
	wire     map[string]any
	conn     conn
	timeout  time.Duration
	spec     json.RawMessage // discovery spec, for reading what was found
	inside   func() bool     // a call that stays on the person's devices: whether it may still go
	args     map[string]any  // what the caller gave the node, its secrets too
}

// Edited is what the person made of the arguments they were shown, with the
// secrets they weren't shown where they left the mark for them.
func (r *Request) Edited(args map[string]any) (map[string]any, error) {
	out, err := unhide(args, r.Arguments, r.args)
	if err != nil {
		return nil, err
	}
	m, _ := out.(map[string]any)
	return m, nil
}

// InsideCall is a call that stays on the person's devices but waits for them:
// an app's turn calling an operation of the app's or beginning a conversation
// in a provider's cloud, or an AI chat changing an app.
type InsideCall struct {
	Node, Owner      string         // the tool's name, and the app that serves it
	Incoming         bool           // as Request's
	Service, Summary string         // whose it is and what it does, as the person is shown it
	Effect           string         // as Request's
	Input            map[string]any // its input's schema, for the names of its fields
	Args             map[string]any
	Body             []byte      // the exact request, whose SHA-256 is the digest the person approves
	About            []string    // what a standing permission is for alone, where that is less than the tool
	Source, Tool     string      // as Request's: an operation of the app's own (OperationSource), whose answer is input like any other
	Current          func() bool // whether it may still go
}

// Inside is c as a request the gates hold.
func Inside(c InsideCall) *Request {
	sum := sha256.Sum256(c.Body)
	target := []any{"operation", c.Node, c.Owner}
	for _, x := range c.About {
		target = append(target, x)
	}
	r := &Request{Node: c.Node, Owner: c.Owner, Incoming: c.Incoming, Kind: "operation", Line: "tools/call " + c.Node, Service: c.Service, Summary: c.Summary,
		Effect: c.Effect, Action: actionOf[c.Effect], Digest: hex.EncodeToString(sum[:]), Target: digest(target), Source: c.Source, Tool: c.Tool,
		lifetime: context.Background(), inside: c.Current}
	r.Arguments, _ = Review(c.Args).(map[string]any)
	r.Payload = map[string]any{"arguments": r.Arguments}
	r.Secret = digest(c.Args) != digest(r.Arguments)
	if c.Input != nil {
		r.Fields = fieldsOf(c.Input, r.Arguments)
	}
	return r
}

// IsInside says whether r stays on the person's devices (Inside).
func (r *Request) IsInside() bool { return r.inside != nil }

// Origin is where a call in the gates comes from: an app's turn.
type Origin struct {
	App, Folder, Turn string
	Installation      string // nonempty once an app has been replaced
	Instance          string // shell-issued connector instance, empty for the app default
	Device            string // the paired device the turn was started from, empty for this computer
	Asks              bool   // the app wants the person asked about each such call, whatever they chose for it
	CanSend           func() bool
	// Save keeps a file a service answered with in the caller's folder, and
	// gives its path there. Nil for a caller without one.
	Save func(path string, file []byte) (string, error)
}

// Identity is the scope of a connector channel, independent of turn or folder.
func (o *Origin) Identity() resources.Identity {
	if o == nil {
		return resources.Identity{}
	}
	return resources.Identity{App: o.App, Installation: o.Installation, Instance: o.Instance}
}

// A call chain travels with every request (as _meta for MCP, a header for
// HTTP), so a call that comes back through a processor is recognised: a node
// already in its own chain would loop, and a chain longer than MaxDepth is
// refused. Each entry is "<server instance>/<node>". The person approves a
// request without its chain, so what a caller sent of it goes on as passedOn.
const (
	ChainMeta   = "webapps/chain"
	ChainHeader = "Webapps-Shell-Chain"
	MaxDepth    = 8
)

type chainCtx struct{}

func chainFrom(ctx context.Context) []string {
	c, _ := ctx.Value(chainCtx{}).([]string)
	return c
}

// passedOn is what an entry of a call's chain is to the next service: a hash of
// it, in the shape of an entry, so that it can hold none of a caller's words.
func passedOn(entry string) string {
	h := digest(entry)
	return h[:8] + "/" + h[8:]
}

// Passed says whether chain, as it came in, has self in it: as self was sent,
// or as the servers since then passed it on.
func Passed(chain []string, self string) bool {
	for range MaxDepth {
		if slices.Contains(chain, self) {
			return true
		}
		self = passedOn(self)
	}
	return false
}

var pathParam = regexp.MustCompile(`\{([^}]+)\}`)

func expandEnv(s string) string { return os.Expand(s, os.Getenv) }

// Plan builds the request a call would send, or nil when the call sends
// nothing: opening configured nodes, or a discovery already in the graph.
func (g *Graph) Plan(n *Node, args map[string]any) (*Request, error) {
	g.mu.RLock()
	if g.closed || n == nil || g.nodes[n.Name] != n {
		g.mu.RUnlock()
		return nil, fmt.Errorf("tool changed or no longer available")
	}
	b := n.Behind
	if b == nil || len(b.Opens) > 0 || (len(b.Discover) > 0 && g.revealed[n.Name]) {
		g.mu.RUnlock()
		return nil, nil //nolint:nilnil // no request is the call that sends nothing, and its callers check for it
	}
	c := g.clients[b.Client]
	g.mu.RUnlock()
	if c == nil {
		return nil, fmt.Errorf("%s: nothing reachable behind it", n.Name)
	}
	if c.Kind == "http" && len(b.Discover) == 0 && !closedHTTPFields(n.InputSchema, args) {
		return nil, fmt.Errorf("the request does not match the HTTP tool's declared fields")
	}
	account := accountOf(c)
	r := &Request{graph: g, node: n, client: c, account: account, Owner: g.AppOf(n), Target: digest([]any{n.Name, n.importer, n, c.Name, account}), Node: n.Name, Title: n.Title, Client: c.Name, Kind: c.Kind, conn: c.conn, timeout: timeoutOf(c),
		Service: c.Service(), Summary: n.Summary(), lifetime: c.lifetime}
	r.Headers = slices.Sorted(maps.Keys(c.Headers))
	plan := func(args map[string]any) (planned, error) {
		if len(b.Discover) > 0 {
			return c.conn.PlanDiscover(b.Discover)
		}
		return c.conn.Plan(b.Call, args)
	}
	sent := args
	if b.Template != "" {
		sent = map[string]any{"input": FillTemplate(b.Template, args)}
	}
	r.Discover, r.spec = len(b.Discover) > 0, b.Discover
	p, err := plan(sent)
	if err != nil {
		return nil, err
	}
	// The person reviews the plan of the same call without its secrets, which
	// are what a field's name says is one, here or at the service. A template
	// puts its arguments and its own words in one field.
	r.args = args
	r.Arguments, _ = Review(args).(map[string]any)
	privateTemplate := b.Template != "" && private(p.rename["input"], "")
	if privateTemplate {
		for _, match := range pathParam.FindAllStringSubmatch(b.Template, -1) {
			if _, supplied := args[match[1]]; supplied {
				r.Arguments[match[1]] = hidden
			}
		}
	}
	for key, name := range p.rename {
		if v, supplied := args[key]; supplied && private(name, v) {
			r.Arguments[key] = hidden
		}
	}
	shown := r.Arguments
	switch {
	case privateTemplate:
		shown = map[string]any{"input": hidden}
	case b.Template != "":
		shown = map[string]any{"input": FillTemplate(b.Template, r.Arguments)}
	}
	view, err := plan(shown)
	if err != nil {
		return nil, err
	}
	r.Fields = fieldsOf(n.InputSchema, r.Arguments)
	r.Secret = privateTemplate || digest(args) != digest(r.Arguments)
	r.wire = p.Payload
	if wireArgs, ok := r.wire["arguments"]; ok {
		r.wire["arguments"] = copyValue(wireArgs, nil)
	}
	r.Payload, r.Line = view.Payload, view.Line
	if h, ok := c.conn.(*httpConn); ok {
		u, _ := view.Payload["url"].(string)
		r.Payload["url"] = h.display(u)
		r.Line = fmt.Sprint(view.Payload["method"], " ", r.Payload["url"])
	}
	r.Effect = effectOf(n, p.ReadOnly || r.Discover)
	switch {
	case r.Discover:
		r.Action, r.Summary = "Discover tools", "Ask "+r.Service+" what it offers and make those tools available."
	case b.Template != "":
		r.Action = "Send for processing"
	case p.question && r.Effect == "write":
		r.Action = "Ask"
	default:
		r.Action = actionOf[r.Effect]
	}
	r.Digest = digest([]any{r.Target, r.wire})
	return r, nil
}

// actionOf is what a call of each effect does, as the person is shown it.
var actionOf = map[string]string{"read": "Look up", "write": "Change", "destructive write": "Delete or overwrite"}

func accountOf(c *Client) string {
	// ConfigDigest already includes a literal endpoint. If it is a
	// template, bind the actual destination the client opened too.
	if c.endpoint != "" {
		return digest([]any{c.ConfigDigest(), c.headers, c.endpoint})
	}
	return digest([]any{c.ConfigDigest(), c.headers})
}

// Borrowed marks an app's use of a connector belonging to another app or
// the person. The app's own rules cannot approve those calls.
func (r *Request) Borrowed() bool {
	o := r.Origin
	return o != nil && o.App != "" && o.App != "shell" && o.App != r.Owner
}

// BindCaller selects the app's channel and binds the approval to its grant.
// Keep the original permission keys for apps using the default channel.
func (r *Request) BindCaller() {
	id := r.Origin.Identity()
	if id.App == "" || r.client == nil || r.channel != nil || id.Instance != "" && !r.node.IsCall() {
		return
	}
	a := r.graph.channel(r.node, r.client, id, r.Borrowed(), false)
	if a == nil {
		return
	}
	r.channel, r.conn, r.lifetime = a, a.conn, a.lifetime
	r.Source, r.Tool = sourceOf(r.node, r.client, r.account, id.Installation, a.revision)
	switch {
	case id.Instance != "":
		r.Target = digest([]any{r.Target, id, a.revision})
	case a.borrowed:
		r.Target = digest([]any{r.Target, id.App, id.Installation, a.revision})
	case id.Installation != "":
		r.Target = digest([]any{r.Target, id.Installation, nil})
	default:
		return
	}
	r.Digest = digest([]any{r.Target, r.wire})
}

// sourceOf names what a person's choice for an app is about: the service c
// with its account, as grant shares it with the app, and its tool n as it is
// defined. Each is another name once any of that changes. It is the same for
// all the app's instances, which share the account.
func sourceOf(n *Node, c *Client, account, installation, grant string) (source, tool string) {
	source = digest([]any{"service", c.Name, account, installation, grant})
	return source, digest([]any{source, n.Name, n.importer, n})
}

// SourceOf is what a call of n by app's turns will have as its Source and
// Tool. installation is as in the turn's origin.
func (g *Graph) SourceOf(n *Node, app, installation string) (source, tool string) {
	owner, name := g.Owner(n)
	c := g.Client(name)
	if c == nil {
		return "", ""
	}
	grant := ""
	if owner != app && c.SharingRevision != nil {
		grant = c.SharingRevision(app)
	}
	return sourceOf(n, c, accountOf(c), installation, grant)
}

// OperationSource is the Source and Tool of an operation an app declares as
// definition. host is the app as it is installed now.
func OperationSource(host string, definition []byte) (source, tool string) {
	source = digest([]any{"operations", host})
	return source, digest([]any{source, string(definition)})
}

// EffectOf is what a call of n does, as far as its definition says.
func EffectOf(n *Node) string { return effectOf(n, n.ReadOnly()) }

// Hints may increase caution. Only a known read operation can authorize a read.
func effectOf(n *Node, kindReadOnly bool) string {
	if n.Annotations["destructiveHint"] == true {
		return "destructive write"
	}
	if kindReadOnly && n.Annotations["readOnlyHint"] != false {
		return "read"
	}
	return "write"
}

// Current checks the original grant and generation, even when a new definition
// with the very same name now exists.
func (r *Request) Current() bool {
	if r.inside != nil {
		return r.inside() && (r.Origin == nil || r.Origin.CanSend == nil || r.Origin.CanSend())
	}
	if r.client == nil || r.account != accountOf(r.client) || !maps.Equal(r.client.headers, r.client.resolvedHeaders()) ||
		r.client.CanSend != nil && !r.client.CanSend() {
		return false
	}
	if r.Origin != nil && r.Origin.CanSend != nil && !r.Origin.CanSend() {
		return false
	}
	// A channel can disappear during either authorization callback. Check it
	// and the tool together once those callbacks have released their locks.
	g := r.graph
	g.mu.RLock()
	defer g.mu.RUnlock()
	if g.closed || g.nodes[r.Node] != r.node || g.clients[r.Client] != r.client || r.Discover && g.revealed[r.Node] {
		return false
	}
	id := r.Origin.Identity()
	if r.channel == nil {
		return id == (resources.Identity{})
	}
	return r.client.channels[id] == r.channel && r.channel.current(r.client)
}

// OnWithdrawal runs f when the connector, grant or instance is withdrawn.
// Call the returned function to unsubscribe after delivery.
func (r *Request) OnWithdrawal(f func()) func() bool {
	return context.AfterFunc(r.lifetime, f)
}

// SendContext transmits only the plan whose bytes and target were approved.
func (r *Request) SendContext(parent context.Context) (*Outcome, error) {
	if r.inside != nil {
		return nil, fmt.Errorf("a call that stays inside is sent by its caller")
	}
	if !r.Current() || digest([]any{r.Target, r.wire}) != r.Digest {
		return nil, fmt.Errorf("grant or tool changed, request cancelled")
	}
	chain := slices.Clone(r.Chain)
	for i := range len(chain) - 1 { // the last is this call's own
		chain[i] = passedOn(chain[i])
	}
	ctx, cancel := context.WithTimeout(context.WithValue(parent, chainCtx{}, chain), r.timeout)
	defer cancel()
	stop := r.OnWithdrawal(cancel)
	defer stop()
	if r.lifetime.Err() != nil {
		return nil, fmt.Errorf("the client was withdrawn")
	}
	return r.conn.Send(ctx, r.wire)
}

// Text is the request for a person: plain words first, then the exact
// technical request.
func (r *Request) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s · %s", r.Action, r.Service)
	if r.Summary != "" {
		fmt.Fprintf(&b, "\n%s", r.Summary)
	}
	for _, f := range r.Fields {
		fmt.Fprintf(&b, "\n  %s: %s", f.Label, f.Value)
	}
	fmt.Fprintf(&b, "\n\nTechnical: %s (tool %s)", r.Line, r.Node)
	return b.String()
}

// Found is the result of a discovery, read from what came back. It is
// committed to the graph only when delivered. out.LeftOut has what isn't in it.
func (r *Request) Found(out *Outcome) ([]Discovered, error) {
	found, err := r.conn.Tools(r.spec, out)
	if err != nil {
		return nil, err
	}
	// Freeze disambiguated names, default schemas and complete calls before
	// review. Commit must use these names or refuse a later collision.
	r.graph.mu.RLock()
	next := r.graph.copyIndexes()
	found, left, err := next.prepare(r.node, found)
	r.graph.mu.RUnlock()
	if err != nil {
		return nil, err
	}
	out.LeftOut = append(out.LeftOut, left...)
	if len(found) == 0 && len(out.LeftOut) > 0 {
		return nil, fmt.Errorf("it has nothing that can be used here: %s", textutil.Clip(strings.Join(out.LeftOut, "; "), 2000))
	}
	return found, nil
}

// Commit installs the complete discovery only if the same parent is active.
// Reject ambiguous results rather than silently replacing another tool.
func (g *Graph) Commit(n *Node, found []Discovered) error {
	g.mu.Lock()
	if g.closed {
		g.mu.Unlock()
		return fmt.Errorf("the graph is closed")
	}
	next := g.copyIndexes()
	_, left, err := next.prepare(n, found)
	if err == nil && len(left) > 0 {
		err = errors.New(left[0])
	}
	if err == nil {
		g.publish(next)
	}
	changed := g.changed
	g.mu.Unlock()
	if err == nil && changed != nil {
		changed("tools")
	}
	return err
}

// prepare adds found to g, a copy of the graph, as what n reveals. left has
// each that the graph can't have, with why.
func (g *Graph) prepare(n *Node, found []Discovered) (prepared []Discovered, left []string, err error) {
	if n == nil || n.Behind == nil || g.nodes[n.Name] != n || len(n.Behind.Discover) == 0 || g.revealed[n.Name] {
		return nil, nil, fmt.Errorf("discovery source changed")
	}
	prepared = make([]Discovered, 0, len(found))
	for _, d := range found {
		if d.Node == nil || d.Node.Behind == nil {
			return nil, nil, fmt.Errorf("invalid discovered tool")
		}
		name := d.Name
		if d.Node.Name == "" && (g.lookup(name) != nil || reservedTool(Canon(name))) {
			name += "_" + n.Name
		}
		child, err := cloneNode(d.Node)
		if err != nil {
			return nil, nil, err
		}
		child.Behind.Client = n.Behind.Client
		if err := g.add(name, child, n.Name); err != nil {
			left = append(left, textutil.Clip(err.Error(), 300))
			continue
		}
		if err := g.addEdge(n.Name, child.Name); err != nil {
			return nil, nil, err
		}
		prepared = append(prepared, Discovered{Name: child.Name, Node: child})
	}
	g.revealed[n.Name] = true
	return prepared, left, nil
}

// Children are the nodes n reveals.
func (g *Graph) Children(n *Node) []*Node {
	g.mu.RLock()
	defer g.mu.RUnlock()
	names := slices.Sorted(maps.Keys(g.edges[n.Name]))
	out := make([]*Node, 0, len(names))
	for _, m := range names {
		out = append(out, g.nodes[m])
	}
	return out
}

// FillTemplate puts each {name} in tmpl that args has as its text: a string as
// it is, a number as it was written, anything else as JSON. Another {name}
// stays as it was.
func FillTemplate[V any](tmpl string, args map[string]V) string {
	return pathParam.ReplaceAllStringFunc(tmpl, func(m string) string {
		v, ok := args[m[1:len(m)-1]]
		if !ok {
			return m
		}
		if text, ok := paramText(v); ok {
			return text
		}
		b, _ := json.Marshal(v)
		return string(b)
	})
}

// partsOf splits what a tool answered into its text and the parts that aren't
// text. The text says where each of those was.
func partsOf(r *mcp.CallToolResult) (string, []mcp.Content) {
	var text strings.Builder
	var rest []mcp.Content
	for _, part := range r.Content {
		kind := ""
		switch part := part.(type) {
		case *mcp.TextContent:
			text.WriteString(part.Text)
			continue
		case *mcp.ImageContent:
			kind = "image"
		case *mcp.AudioContent:
			kind = "audio"
		case *mcp.ResourceLink:
			kind = "link"
		case *mcp.EmbeddedResource:
			kind = "resource"
		default: // MCP has no other kind in a tool's answer
			text.WriteString("[unknown]")
			continue
		}
		text.WriteString("[" + kind + "]")
		rest = append(rest, part)
	}
	return text.String(), rest
}

// Field is one argument as an approver reads it.
type Field struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	Value string `json:"value"`
	Hint  string `json:"hint,omitempty"`
}

// humanize turns "order_id" or "orderId" into "Order id".
func humanize(s string) string {
	s = strings.TrimSpace(strings.Join(Terms(s), " "))
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func requiredFields(schema map[string]any) map[string]bool {
	required := map[string]bool{}
	switch r := schema["required"].(type) {
	case []any:
		for _, x := range r {
			required[fmt.Sprint(x)] = true
		}
	case []string:
		for _, x := range r {
			required[x] = true
		}
	}
	return required
}

// Both the tool signature and the approval form show required arguments first.
func orderedArgs(schema, args map[string]any) ([]string, map[string]bool) {
	required := requiredFields(schema)
	keys := slices.Collect(maps.Keys(args))
	sort.Slice(keys, func(i, j int) bool {
		if required[keys[i]] != required[keys[j]] {
			return required[keys[i]]
		}
		return keys[i] < keys[j]
	})
	return keys, required
}

// Signature lists a tool's arguments, marking optional ones with a question mark.
func (n *Node) Signature() string {
	props, _ := n.InputSchema["properties"].(map[string]any)
	keys, required := orderedArgs(n.InputSchema, props)
	for i, k := range keys {
		if !required[k] {
			keys[i] += "?"
		}
	}
	return n.Name + "(" + strings.Join(keys, ", ") + ")"
}

func fieldsOf(schema, args map[string]any) []Field {
	props, _ := schema["properties"].(map[string]any)
	keys, _ := orderedArgs(schema, args)
	var out []Field
	for _, k := range keys {
		f := Field{Name: k, Label: humanize(k)}
		if p, ok := props[k].(map[string]any); ok {
			if t, ok := p["title"].(string); ok && t != "" {
				f.Label = t
			}
			if d, ok := p["description"].(string); ok && d != "" {
				// a short description is a better label than the key
				if _, hasTitle := p["title"]; !hasTitle && len(d) <= 40 && !strings.Contains(strings.TrimSuffix(d, "."), ".") {
					f.Label = strings.TrimSuffix(d, ".")
				} else {
					f.Hint = d
				}
			}
		}
		switch v := args[k].(type) {
		case string:
			f.Value = v
		default:
			raw, _ := json.MarshalIndent(v, "", "  ")
			f.Value = string(raw)
		}
		out = append(out, f)
	}
	return out
}

func firstSentence(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	if i := strings.Index(s, ". "); i > 0 && i < 160 {
		return s[:i+1]
	}
	return textutil.Clip(s, 160)
}
