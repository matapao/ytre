package shell

import (
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/matapao/ytre/internal/web"
)

// said is what appAPI has under a heading, to the next of its level or above.
func said(t *testing.T, heading string) string {
	t.Helper()
	_, text, ok := strings.Cut(appAPI, "\n"+heading+"\n")
	if !ok {
		t.Fatalf("app_api has no %q", heading)
	}
	level, _, _ := strings.Cut(heading, " ")
	return regexp.MustCompile(fmt.Sprintf(`(?m)^#{1,%d} `, len(level))).Split(text, 2)[0]
}

// code is the source of one of the page's modules.
func code(t *testing.T, file string) string {
	t.Helper()
	b, err := os.ReadFile("../../ui/" + file)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// between is what text has from one mark to the next, and matches what a pattern's first group is in it.
func between(t *testing.T, text, from, to string) string {
	t.Helper()
	_, text, ok := strings.Cut(text, from)
	text, _, end := strings.Cut(text, to)
	if !ok || !end {
		t.Fatalf("nothing from %q to %q", from, to)
	}
	return text
}

func matches(text, pattern string) []string {
	names := map[string]bool{}
	for _, m := range regexp.MustCompile(pattern).FindAllStringSubmatch(text, -1) {
		names[m[1]] = true
	}
	return slices.Sorted(maps.Keys(names))
}

// Both kinds of caller get the same app_api, and it is what the code has: each field of app.json, request, tool, module
// and limit it names, all of a room's calls and events, and every code a call fails with.
func TestAppAPI(t *testing.T) {
	e := newShell(t)
	own, chat := e.s.appTools(nil), e.s.assistantTools("a")
	if own[0].tool.Name != "app_api" || !reflect.DeepEqual(own[0].tool, chat[0].tool) {
		t.Fatalf("two descriptions of app_api: %+v and %+v", own[0].tool, chat[0].tool)
	}
	if r := own[0].run(nil); r.IsError || r.Content[0].(*mcp.TextContent).Text != appAPI {
		t.Error("app_api gives something else")
	}
	equal := func(what string, text, code []string) {
		t.Helper()
		if len(code) == 0 || !slices.Equal(text, code) {
			t.Errorf("%s: app_api has %q, the code %q", what, text, code)
		}
	}
	has := func(heading, text string) {
		t.Helper()
		if !strings.Contains(strings.Join(strings.Fields(said(t, heading)), " "), text) {
			t.Errorf("%s: app_api doesn't say %q", heading, text)
		}
	}

	var fields []string
	for f := range reflect.TypeFor[AppInfo]().Fields() {
		if name, _, _ := strings.Cut(f.Tag.Get("json"), ","); name != "" && name != "url" {
			fields = append(fields, name)
		}
	}
	slices.Sort(fields)
	equal("app.json", matches(said(t, "### app.json"), "(?m)^\\| `(\\w+)` \\|"), fields)
	has("## Package", fmt.Sprintf("at most %d MiB, and unpacked %d MiB, 10,000 files and folders, and %d names", maxPackage>>20, maxExpanded>>20, maxAppDepth))
	has("## Where an app runs", fmt.Sprintf("up to %d MiB and 2,000 files", maxKept>>20))
	has("## Document", fmt.Sprintf("at most %d MiB", maxState>>20))
	if maxAppEntries != 10000 || maxKeptFiles != 2000 {
		t.Error("app_api has other numbers of files")
	}

	h := http.Header{}
	web.App(h, "http://x")
	has("## Pages", strings.Replace(h.Get("Content-Security-Policy"), "ws://x", "<the origin's WebSocket>", 1))
	features := strings.Split(between(t, code(t, "home.ts"), `APP_ALLOW = "`, `"`), "; ")
	slices.Sort(features)
	equal("the frame's features", matches(between(t, said(t, "## Pages"), "The frame allows ", "."), "`([a-z-]+)`"), features)

	rooms, client := said(t, "## Rooms"), code(t, "rooms.ts")
	equal("rooms", matches(between(t, rooms, "interface Rooms {", "\n}"), `(?m)(?:^  |; )([a-z]\w*)[(:]`),
		slices.DeleteFunc(matches(between(t, client, "export class Rooms {", "\n}"), `(?m)^  (?:async |get )?([a-z]\w*)(?:<[^>]*>)?(?:\(| ?[:=])`),
			func(name string) bool { return name == "constructor" || name == "start" })) // connect starts it
	equal("the rooms' events", matches(rooms, "(?m)^\\| `\"(\\w+)\"`"), matches(between(t, client, "type Events = {", "\n}"), `(?m)^  (\w+): `))
	server, err := os.ReadFile("../rooms/rooms.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, why := range append(matches(string(server), `c\.fail\(e, "([a-z-]+)"`), matches(client, `new RoomsError\("([a-z-]+)"`)...) {
		if why != "unknown-type" && !strings.Contains(rooms, "`"+why+"`") { // no call of the client's gets that one
			t.Errorf("app_api doesn't have the rooms' code %q", why)
		}
	}
	for _, why := range append(matches(between(t, code(t, "operations.ts"), " Codes: ", "*/"), `([a-z]+)`), "timeout", "signal", "input", "output", "write") {
		if !regexp.MustCompile("[`(,] ?" + why + `\b`).MatchString(said(t, "## Operations")) {
			t.Errorf("app_api doesn't say what %q is in a call", why)
		}
	}
	for file, m := range map[string]struct {
		heading string
		names   []string
	}{
		"rooms.ts":      {"## Rooms", []string{"connect", "offer", "pageLink", "joinFromLocation", "canSeal"}},
		"qr.ts":         {"## Pages on other devices", []string{"qrImage", "qrModules"}},
		"operations.ts": {"## Operations", []string{"serve", "call", "list", "follow", "use", "end"}},
		"actions.ts":    {"## Actions", []string{"registerActions"}},
		"resources.ts":  {"## Resources and wires", []string{"resources"}},
		"wires.ts":      {"## Resources and wires", []string{"connect"}},
	} {
		has(m.heading, "/.webapps/"+strings.TrimSuffix(file, ".ts")+".js")
		for _, name := range m.names {
			if !regexp.MustCompile("(?m)(?:^|`)"+name+`\(`).MatchString(said(t, m.heading)) ||
				!regexp.MustCompile(`(?m)^export (?:async )?function `+name+`\b`).MatchString(code(t, file)) {
				t.Errorf("%s of %s isn't in both", name, file)
			}
		}
	}

	mux := http.NewServeMux()
	e.s.srv.Routes(mux)
	e.s.Routes(mux)
	requests := 0
	for _, m := range regexp.MustCompile("(?m)(?:^|`)(GET or POST|GET|POST|PUT|DELETE) +(/[^\\s`?]+)").FindAllStringSubmatch(appAPI, -1) {
		path := regexp.MustCompile(`<\w+>`).ReplaceAllString(m[2], "x")
		for method := range strings.SplitSeq(m[1], " or ") {
			requests++
			if _, at := mux.Handler(httptest.NewRequest(method, path, http.NoBody)); !strings.HasPrefix(at, method+" ") || strings.HasSuffix(at, "/") {
				t.Errorf("app_api has %s %s, which %q would answer", method, m[2], at)
			}
		}
	}
	if requests < 25 {
		t.Errorf("only %d requests were found", requests)
	}

	var tools []string
	for _, a := range chat {
		tools = append(tools, a.tool.Name)
	}
	tools = append(tools, e.s.installTool(nil).tool.Name)
	slices.Sort(tools)
	equal("its MCP tools", matches(said(t, "## Adding an app"), "(?m)(?:^\\| |, )`(\\w+_\\w+)`"), tools)
}
