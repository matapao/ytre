package graph

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// obj is an input schema with no properties.
func obj() map[string]any { return map[string]any{"type": "object", "properties": map[string]any{}} }

// No client starts a program: an agent runtime or an MCP server run as a
// command is refused, in the graph file as in an app's.
func TestNoClientStartsAProgram(t *testing.T) {
	for _, client := range []string{
		`{"kind":"runtime","runtime":"claude","program":"/usr/local/bin/claude"}`,
		`{"kind":"mcp","command":["claude","mcp","serve"]}`,
		`{"kind":"mcp","url":"https://mcp.example/mcp","command":["server"]}`,
	} {
		if _, err := Load("", []byte(`{"name":"g","clients":{"local":`+client+`}}`)); err == nil {
			t.Fatalf("loaded %s", client)
		}
	}
	if _, err := Load("", []byte(`{"name":"g","clients":{"remote":{"kind":"mcp","url":"https://mcp.example/mcp"}}}`)); err != nil {
		t.Fatal(err)
	}
}

// A dot names an app's client: the graph file's own have none.
func TestGraphFileClientNames(t *testing.T) {
	if _, err := Load("", []byte(`{"name":"g","clients":{"corp.db":{"kind":"http","base_url":"https://db.example"}}}`)); err == nil {
		t.Fatal("a dotted client in the graph file")
	}
}

func TestMCPDiscoveryPages(t *testing.T) {
	tool := func(name string) *mcp.Tool { return &mcp.Tool{Name: name, InputSchema: obj()} }
	out, err := discoverMCP(func(cursor string) (*mcp.ListToolsResult, error) {
		switch cursor {
		case "":
			return &mcp.ListToolsResult{NextCursor: "more", Tools: []*mcp.Tool{tool("first")}}, nil
		case "more":
			return &mcp.ListToolsResult{Tools: []*mcp.Tool{tool("last")}}, nil
		default:
			t.Fatal("unexpected cursor")
			return &mcp.ListToolsResult{}, nil
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	list, err := (&mcpConn{}).Tools(nil, out)
	if err != nil || len(list) != 2 || !strings.Contains(out.Text, "first") || !strings.Contains(out.Text, "last") {
		t.Fatal("missing page", err)
	}

	calls := 0
	out, err = discoverMCP(func(string) (*mcp.ListToolsResult, error) {
		calls++
		if calls > 2 {
			t.Fatal("repeated cursor requested again")
		}
		return &mcp.ListToolsResult{NextCursor: "again"}, nil
	})
	if err == nil || out != nil {
		t.Fatal("accepted endless empty pages")
	}
	out, err = discoverMCP(func(cursor string) (*mcp.ListToolsResult, error) {
		big := tool("large")
		big.Description = strings.Repeat("x", maxServiceResponse/2)
		next := ""
		if cursor == "" {
			next = "second"
		}
		return &mcp.ListToolsResult{Tools: []*mcp.Tool{big}, NextCursor: next}, nil
	})
	if err == nil || out != nil {
		t.Fatal("accepted oversized aggregate listing")
	}
	out, err = discoverMCP(func(string) (*mcp.ListToolsResult, error) {
		return &mcp.ListToolsResult{Meta: mcp.Meta{"large": strings.Repeat("x", maxServiceResponse)}}, nil
	})
	if err == nil || out != nil {
		t.Fatal("ignored cached metadata")
	}
}

// What a tool answers besides text comes back as MCP gives it, with its place
// in the text. An address it names isn't opened.
func TestMCPAnswerInParts(t *testing.T) {
	var answer []mcp.Content
	srv := mcp.NewServer(&mcp.Implementation{Name: "fixture", Version: "1"}, nil)
	srv.AddTool(&mcp.Tool{Name: "draw", InputSchema: obj()}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return &mcp.CallToolResult{Content: answer}, nil
	})
	mux := http.NewServeMux()
	mux.Handle("/mcp", mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, nil))
	mux.HandleFunc("/", func(_ http.ResponseWriter, r *http.Request) { t.Error("opened", r.URL.Path) })
	api := httptest.NewServer(mux)
	defer api.Close()
	size := int64(3)
	parts := []mcp.Content{
		&mcp.ImageContent{MIMEType: "image/png", Data: []byte("\x89PNG"), Annotations: &mcp.Annotations{Audience: []mcp.Role{"user"}}},
		&mcp.AudioContent{MIMEType: "audio/wav", Data: []byte("RIFF")},
		&mcp.ResourceLink{URI: api.URL + "/far", Name: "far", Size: &size},
		&mcp.EmbeddedResource{Resource: &mcp.ResourceContents{URI: api.URL + "/note", MIMEType: "text/plain", Text: "Buy milk"}},
	}
	answer = slices.Concat([]mcp.Content{&mcp.TextContent{Text: "Here: "}}, parts, []mcp.Content{&mcp.TextContent{Text: ", done"}})
	g, err := Load("", []byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	const name = "owner.api"
	if err := g.Replace(name, map[string]*Client{name: fixtureClient(t, fmt.Sprintf(`{"kind":"mcp","url":%q}`, api.URL+"/mcp"))},
		map[string]*Node{"draw": {Behind: &Behind{Client: name, Call: json.RawMessage(`{"tool":"draw"}`)}}}); err != nil {
		t.Fatal(err)
	}
	r, err := g.Plan(g.Node("draw"), nil)
	if err != nil {
		t.Fatal(err)
	}
	out, err := r.SendContext(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if want := "Here: [image][audio][link][resource], done"; out.Text != want {
		t.Errorf("the text is %q, not %q", out.Text, want)
	}
	got, _ := json.Marshal(out.Content)
	if want, _ := json.Marshal(parts); string(got) != string(want) {
		t.Errorf("the parts are %s, not %s", got, want)
	}
}

func TestMCPBodyLimit(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", r.Header.Get("Accept"))
		if r.URL.Path == "/error" {
			w.WriteHeader(http.StatusBadGateway)
		}
		block := strings.Repeat("x", 32<<10)
		for range maxServiceResponse/len(block) + 1 {
			if _, err := io.WriteString(w, block); err != nil {
				return
			}
		}
	}))
	defer api.Close()
	client := &http.Client{Transport: headerTransport{origin: api.URL, base: api.Client().Transport}}
	for _, test := range []struct {
		path, media string
		limited     bool
	}{
		{"/", "application/json", true},
		{"/", "text/event-stream; charset=utf-8", false},
		{"/error", "text/event-stream", true},
	} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, api.URL+test.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Accept", test.media)
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		n, err := io.Copy(io.Discard, res.Body)
		_ = res.Body.Close()
		if test.limited {
			var tooLarge *http.MaxBytesError
			if !errors.As(err, &tooLarge) || n != maxServiceResponse {
				t.Fatalf("%v: %d, %v", test, n, err)
			}
		} else if err != nil || n <= maxServiceResponse {
			t.Fatalf("truncated event stream: %d, %v", n, err)
		}
	}
}
