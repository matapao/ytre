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

	"github.com/matapao/indre/group"

	"github.com/matapao/ytre/internal/web"
)

// said is what the two texts have under a heading, to the next of its level or above. A heading can go on after a colon.
func said(t *testing.T, heading string) string {
	t.Helper()
	text := appAPI + "\n" + workAPI
	at := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(heading) + `(?::.*)?$`).FindStringIndex(text)
	if at == nil {
		t.Fatalf("app_api has no %q", heading)
	}
	level, _, _ := strings.Cut(heading, " ")
	return regexp.MustCompile(fmt.Sprintf(`(?m)^#{1,%d} `, len(level))).Split(text[at[1]:], 2)[0]
}

// code is a file of the shell's, or of the page's.
func code(t *testing.T, file string) string {
	t.Helper()
	if strings.HasSuffix(file, ".ts") || strings.HasSuffix(file, ".md") {
		file = "../../ui/" + file
	}
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// between is what text has from one mark to the next, matches what a pattern's first group is in it, and flat the text
// with one space wherever it has any.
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

func flat(text string) string { return strings.Join(strings.Fields(text), " ") }

func jsonFields(v reflect.Type) []string {
	var names []string
	for f := range v.Fields() {
		if name, _, _ := strings.Cut(f.Tag.Get("json"), ","); name != "" && name != "-" {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// Both kinds of caller get the same app_api, and what it gives has the names the code has: each field of app.json and of a
// task, each request, tool, module and event, all of a room's calls, and every code a call fails with.
func TestAppAPI(t *testing.T) {
	e := newShell(t)
	own, chat := e.s.appTools(nil), e.s.assistantTools("a")
	if own[0].tool.Name != "app_api" || !reflect.DeepEqual(own[0].tool, chat[0].tool) {
		t.Fatalf("two descriptions of app_api: %+v and %+v", own[0].tool, chat[0].tool)
	}
	for part, text := range map[string]string{"": appAPI, "app": appAPI, "work": workAPI} {
		args := map[string]any{}
		if part != "" {
			args["part"] = part
		}
		if r := own[0].run(args); r.IsError || r.Content[0].(*mcp.TextContent).Text != text {
			t.Errorf("app_api gives something else as %q", part)
		}
	}
	if r := own[0].run(map[string]any{"part": "rooms"}); !r.IsError {
		t.Error("app_api has a part it doesn't list")
	}
	equal := func(what string, text, built []string) {
		t.Helper()
		if len(built) == 0 || !slices.Equal(text, built) {
			t.Errorf("%s: app_api has %q, the code %q", what, text, built)
		}
	}

	var fields []string
	for _, item := range matches(said(t, "### app.json"), "(?m)^- ((?:`\\w+`(?:, | and )?)+):") {
		fields = append(fields, matches(item, "`(\\w+)`")...)
	}
	slices.Sort(fields)
	equal("app.json", fields, slices.DeleteFunc(jsonFields(reflect.TypeFor[AppInfo]()), func(name string) bool { return name == "url" }))

	icon := strings.ToLower(between(t, said(t, "### app.json"), "- `icon`: ", "\n"))
	for ext := range iconTypes {
		if kind := strings.Replace(ext[1:], "jpg", "jpeg", 1); !strings.Contains(icon, kind) {
			t.Errorf("app_api doesn't say that an icon can be %s", kind)
		}
	}
	for _, name := range []string{"Settings", "Other devices", "Hub", "Direct", "Let devices in when they scan", "Add a web app", "Waiting for you"} {
		if !strings.Contains(appAPI+workAPI, name) || !strings.Contains(code(t, "words.ts"), `"`+name+`"`) {
			t.Errorf("%q isn't in both app_api and the interface", name)
		}
	}

	// The text says this in words.
	h := http.Header{}
	web.App(h, "http://x")
	if got := h.Get("Content-Security-Policy"); got != "default-src 'self'; base-uri 'self'; form-action 'self'; object-src 'none'; "+
		"script-src 'self' 'unsafe-inline' 'wasm-unsafe-eval' data: blob:; style-src 'self' 'unsafe-inline' data: blob:; "+
		"img-src 'self' data: blob:; media-src 'self' data: blob:; font-src 'self' data: blob:; "+
		"worker-src 'self' blob:; frame-src 'self' blob:; connect-src 'self' data: blob: ws://x" {
		t.Errorf("an app's pages have another policy than *What loads* tells: %s", got)
	}
	features := strings.Split(between(t, code(t, "home.ts"), `APP_ALLOW = "`, `"`), "; ")
	slices.Sort(features)
	equal("the frame's features", matches(between(t, said(t, "## Pages"), "The frame allows ", "."), "`([a-z-]+)`"), features)

	rooms, client := said(t, "## Rooms"), code(t, "rooms.ts")
	equal("rooms", matches(between(t, rooms, "interface Rooms {", "\n}"), `(?m)(?:^  |; )(?:async )?([a-z]\w*)[(:]`),
		slices.DeleteFunc(matches(between(t, client, "export class Rooms {", "\n}"), `(?m)^  (?:async |get )?([a-z]\w*)(?:<[^>]*>)?(?:\(| ?[:=])`),
			func(name string) bool { return name == "constructor" || name == "start" })) // connect starts it
	equal("the rooms' events", matches(rooms, "(?m)^- `\"(\\w+)\"`"), matches(between(t, client, "type Events = {", "\n}"), `(?m)^  (\w+): `))
	for _, why := range append(matches(code(t, "../rooms/rooms.go"), `c\.fail\(e, "([a-z-]+)"`), matches(client, `new RoomsError\("([a-z-]+)"`)...) {
		if why != "unknown-type" && !strings.Contains(rooms, "`"+why+"`") { // no call of the client's gets that one
			t.Errorf("app_api doesn't have the rooms' code %q", why)
		}
	}
	operations := said(t, "## Operations")
	equal("a call's codes", matches(between(t, operations, "has a `code`: ", "\n"), "`([a-z]+)`"), matches(between(t, code(t, "operations.ts"), " Codes: ", "*/"), `([a-z]+)`))
	for file, m := range map[string]struct {
		heading string
		names   []string
	}{
		"rooms.ts":      {"## Rooms", []string{"connect", "joinFromLocation", "canSeal"}},
		"qr.ts":         {"## Pages on other devices", []string{"qrImage", "qrModules"}},
		"operations.ts": {"## Operations", []string{"serve", "call", "list", "follow", "use", "end"}},
		"actions.ts":    {"## Actions", []string{"registerActions"}},
		"resources.ts":  {"## Resources and wires", []string{"resources"}},
		"wires.ts":      {"## Resources and wires", []string{"connect"}},
	} {
		if file == "rooms.ts" { // two sections have it
			m.names = append(m.names, "offer", "pageLink")
		}
		address := "/.webapps/" + strings.TrimSuffix(file, ".ts") + ".js"
		text := said(t, m.heading) + said(t, "## Pages on other devices")
		if !strings.Contains(text, address) || !strings.Contains(said(t, "## Interfaces"), "`"+address+"`") {
			t.Errorf("app_api doesn't have %s", address)
		}
		for _, name := range m.names {
			if !regexp.MustCompile("(?m)(?:^|`)(?:async )?"+name+`\(`).MatchString(text) || !regexp.MustCompile(`(?m)^export (?:async )?function `+name+`\b`).MatchString(code(t, file)) {
				t.Errorf("%s of %s isn't in both", name, file)
			}
		}
	}

	work := said(t, "## Work")
	fields = nil
	for _, item := range matches(between(t, work, "`POST /shell/work`", "The answer is a stream"), "(?m)^- (`\\w+`(?:, `\\w+`)*):") {
		fields = append(fields, matches(item, "`(\\w+)`")...)
	}
	slices.Sort(fields)
	equal("a task", fields, jsonFields(reflect.TypeFor[workRequest]()))
	node := reflect.TypeFor[workRoute]().Field(2).Type.Elem()
	equal("a route's node", matches(between(t, work, `"nodes": [{`, "}]"), `"(\w+)"`), jsonFields(node))
	turns := code(t, "turns.go") + code(t, "turnops.go") + code(t, "turntools.go")
	var events []string
	for _, name := range matches(turns, `\.emit(?:Locked)?\("(\w+)"`) {
		if name != "progress" && name != "call_end" { // for the person's own chats
			events = append(events, name)
		}
	}
	equal("a task's events", matches(between(t, work, "The answer is a stream", "Requests about tasks"), "(?m)^- `(\\w+)`: "), events)

	mux := http.NewServeMux()
	e.s.srv.Routes(mux)
	e.s.Routes(mux)
	requests := 0
	for _, m := range regexp.MustCompile("`(GET|POST|PUT|DELETE) (/[^\\s`?]+)").FindAllStringSubmatch(appAPI+workAPI, -1) {
		requests++
		path := regexp.MustCompile(`\{\w+\}`).ReplaceAllString(m[2], "x")
		if _, at := mux.Handler(httptest.NewRequest(m[1], path, http.NoBody)); !strings.HasPrefix(at, m[1]+" ") || strings.HasSuffix(at, "/") {
			t.Errorf("app_api has %s %s, which %q would answer", m[1], m[2], at)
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
	equal("its MCP tools", matches(said(t, "## Adding an app"), "`(\\w+_\\w+)`"), tools)
}

// Every number the two texts give is one the code has. A new number needs its place in the code here.
func TestAppAPINumbers(t *testing.T) {
	left := map[string]string{}
	for _, m := range regexp.MustCompile(`(?m)^(## [^:\n]+)`).FindAllString(appAPI+"\n"+workAPI, -1) {
		left[m] = flat(said(t, m))
	}
	for _, n := range []struct {
		heading, says, file string
		has                 []string
	}{
		{"## Package", "at most 128 MiB, and unpacked 512 MiB, 10,000 files and folders, and 32 names in a path", "catalogue.go",
			[]string{"maxPackage = 128 << 20", "maxExpanded = 512 << 20", "maxAppEntries = 10000", "maxAppDepth = 32"}},
		{"## Package", "at most 63 lowercase letters, digits and dashes, the first no dash", "../operations/operations.go", []string{"^[a-z0-9][a-z0-9-]{0,62}$"}},
		{"## Package", "such as `1.0.0`", "seal.go", []string{"func versionParts("}},
		{"## Pages", "an address with no file is a 404", "origins.go", []string{"http.NotFound(w, r)"}},
		{"## Pages", "in Safari 15.5, Chrome 105, Firefox 121, Samsung Internet 20 and later", "README.md", []string{"**Runs on** Safari 15.5, Chrome 105, Firefox 121, Samsung Internet 20 and later."}},
		{"## Interfaces", "doesn't have is a 404", "origins.go", []string{"http.NotFound(w, r)"}},
		{"## Interfaces", "of up to 100 MiB and 2,000 files", "keep.go", []string{"maxKept = 100 << 20", "maxKeptFiles = 2000"}},
		{"## Interfaces", "without a good one gets 401", "../gates/approvals.go", []string{`http.Error(w, "approver token required", http.StatusUnauthorized)`}},

		{"## Rooms", "`participants` is 8 and `observers` 4 unless given, and a room has at most 253 members. `code: true` gives it a code of five letters", "../rooms/rooms.go",
			[]string{"participants: 8, observers: 4", "if n > 253 {", "codeLen = 5"}},
		{"## Rooms", "up to 24 lowercase letters, digits and dashes, and `name` up to 24 characters", "../rooms/rooms.go", []string{"clean(d.Name, 24)"}},
		{"## Rooms", "been away for 2.5 seconds", "../rooms/rooms.go", []string{"leaderGrace = 2500 * time.Millisecond"}},
		{"## Rooms", "a number from 0 to 255", "../rooms/event.go", []string{"channel is 0 to 255"}},
		{"## Rooms", "within 5 minutes or `ttl` seconds, at most a day", "../rooms/rooms.go", []string{"ticketLife = 5 * time.Minute", "min(d.TTL, int(maxLifetime/time.Second))"}},
		{"## Rooms", "away after up to 35 seconds, or 75 through a hub", "../stream/stream.go",
			[]string{"KeepAlive = 25 * time.Second", "WriteWait = 10 * time.Second", "if missed >= 2 {"}},
		{"## Rooms", "for `grace` seconds: 90 unless given to `open`, at most a day", "../rooms/rooms.go",
			[]string{"defaultGrace = 90 * time.Second", "maxLifetime = 24 * time.Hour", "min(d.Grace, int(maxLifetime/time.Second))"}},
		{"## Rooms", "after 0.25 seconds, then after twice as long each time and at most 10 seconds", "rooms.ts", []string{"Math.min(10_000, 250 * 2 ** this.#tries++)"}},
		{"## Rooms", "code 4001 (the member connected elsewhere), 4002 (the room ended) or 1008 (a message that breaks the protocol)", "rooms.ts",
			[]string{"unless the page left, the room ended (4002), the same member // connected elsewhere (4001) or the page broke the protocol (1008)."}},
		{"## Rooms", "nobody has been connected for 20 minutes, or when it has had no members for 2 minutes", "../rooms/rooms.go", []string{"idleRoom = 20 * time.Minute", "unjoined = 2 * time.Minute"}},
		{"## Rooms", "A message has at most 128 KiB, a state 8 KiB, `meta` 4 KiB, and bytes 5 MiB. An app has at most 64 rooms, 128 connections and 512 members, and a room 128 unused links",
			"../rooms/rooms.go", []string{"maxText = 128 << 10", "maxState = 8 << 10", "maxMeta = 4 << 10", "maxFrame = 5 << 20", "maxTickets = 128",
				"appClients, totalClients = 128,", "appMembers, totalMembers = 512,", "appRoomLimit, totalRoomLimit = 64,"}},
		{"## Rooms", "A connection carries at most 2,048 messages, states and pieces of bytes a second, in and out together, and 16 MiB", "../rooms/socket.go",
			[]string{"c.traffic.fits(now, 1, n, queued, group.Connection)", "c.group.traffic.fits(now, count, n, queued, group.Installation)"}},

		{"## Pages on other devices", "row by row, 1 where it is dark", "qr.ts", []string{"The modules of a code row by row, 1 where it is dark."}},
		{"## Pages on other devices", "for a day. A link like that can be opened for 5 to 10 minutes, and `show` gets a new one every 5. At most 32 devices are let in", "welcome.go",
			[]string{"welcomeLife = 24 * time.Hour", "invitation(key, now, 1)", "welcomeTurn = 5 * time.Minute", "welcomeMost = 32"}},
		{"## Document", "at most 64 MiB, over the revision in `If-Match`, which it has to have. 204: saved", "state.go", []string{"const maxState = 64 << 20", "if ifMatch != rev {", "return documentETag(b), 204, nil"}},
		{"## Document", "412: that isn't the revision now, as when another page saved first. 400: not JSON, or too large. 500: not saved", "state.go", []string{`"", 412, errStale`, "writeJSON(w, 400,", `"", 500, err`}},
		{"## Folders", "at most 128 characters, no `/` or `\\`, and doesn't start with a dot. A path has at most 32 names", "shell.go",
			[]string{`^[^./\\\x00][^/\\\x00]{0,127}$`, `strings.Count(filepath.ToSlash(p), "/") >= maxAppDepth`}},
		{"## Folders", "404, here and for a list: not there", "shell.go", []string{`writeJSON(w, 404, map[string]any{"error": "no such folder"})`, `writeJSON(w, 404, map[string]any{"error": "not there"})`}},
		{"## Folders", "at most 512 MiB, and makes the folders in its path. 204: saved", "shell.go", []string{"r.Body, 512<<20", "w.WriteHeader(204)"}},
		{"## Folders", "409: a task that the app sent works in it", "shell.go", []string{`return 409, map[string]any{"error": "a turn still works there"}`}},
		{"## Outside addresses", "At most 1 MiB goes out and 8 MiB comes back, within 30 seconds", "https.go", []string{"r.Body, 1<<20", "readLimit(res.Body, 8<<20)", "timeout = 30 * time.Second"}},
		{"## Outside addresses", "with 64 of the app's requests at once", "../resources/resources.go", []string{"const MaxPerApp = 64", "r.uses[s] >= MaxPerApp"}},
		{"## Adding an app", "an image of at most 1 MiB", "catalogue.go", []string{"maxIcon = 1 << 20"}},

		{"## Operations", "a list of at most 128 MCP tools", "../operations/operations.go", []string{"const MaxOperations = 128"}},
		{"## Operations", "`timeout` is in milliseconds, at most an hour", "operations.ts", []string{"Math.min(3600_000, Math.round(o.timeout))"}},
		{"## Operations", "a page remembers 256 of them", "operations.ts", []string{"const MEMO = 256;"}},
		{"## Operations", "`busy` (64 calls at once)", "operations.ts", []string{"const MAX_CALLS = 64;"}},
		{"## Operations", "a result are at most 1 MiB", "operations.ts", []string{"const MAX_BODY = 1 << 20;"}},
		{"## Actions", "At most 64 actions. A name is up to 48 lowercase letters, digits and underscores, and starts with a letter. A description has at most 400 characters", "actions.ts",
			[]string{"rows.length > 64", "/^[a-z][a-z0-9_]{0,47}$/", "row.description.length > 400"}},
		{"## Actions", "at most 12. Each input is required, and text of at most 16,384 characters", "actions.ts", []string{"row.fields.length > 12", "args[key].length <= 16384"}},
		{"## Actions", "at most 64 KiB as JSON", "actions.ts", []string{"value.length > 65536"}},
		{"## Work", "`work-chat` is taken", "work.go", []string{`const workChat = "work-chat"`}},
		{"## Work", `which the runtime reads as "Context item 1:" and so on`, "work.go", []string{`fmt.Sprintf("Context item %d:\n%s", i+1, item)`}},
		{"## Connections", "A call has 120 seconds", "registry.go", []string{`"timeout_sec": 120`}},
		{"## Connections", "its answer is at most 16 MiB", "../graph/kinds.go", []string{"const maxServiceResponse = 16 << 20"}},
		{"## Calls that wait for the person", "`GET /boxes?all=1` also gives what was decided", "../gates/approvals.go", []string{`s.boxes.List(r.URL.Query().Get("all") == "", app)`}},
		{"## Calls that wait for the person", ", for up to an hour after the call ended", "../gates/boxes.go", []string{"heldLifetime = time.Hour"}},
		{"## Resources and wires", "An app has at most 64", "../resources/resources.go", []string{"const MaxPerApp = 64", "len(items) >= MaxPerApp"}},
		{"## Resources and wires", "The first name has the id 1, the next 2", "wires.ts", []string{"names.map((_, i) => i + 1)"}},
		{"## At a public home", "at most 1,024 characters", "steer.ts", []string{"value.length > 1024"}},
	} {
		text, ok := left[n.heading]
		if !ok || !strings.Contains(text, n.says) {
			t.Errorf("%s: app_api doesn't say %q", n.heading, n.says)
		}
		left[n.heading] = strings.Replace(text, n.says, "", 1)
		in := flat(code(t, n.file))
		for _, has := range n.has {
			if !strings.Contains(in, has) {
				t.Errorf("%s: %q isn't what %s has, without %q", n.heading, n.says, n.file, has)
			}
		}
	}
	for limit, times := range map[group.Limit]int{group.Connection: 1, group.Installation: 4} {
		if frames, bytes := 2048*times, times*16<<20; !limit.Allows(frames, bytes, 0) || limit.Allows(frames+1, 0, 0) || limit.Allows(0, bytes+1, 0) {
			t.Errorf("a room's traffic isn't what app_api says, %d times", times)
		}
	}
	for heading, text := range left {
		if more := matches(text, `(.{0,40}\b\d.{0,20})`); len(more) > 0 {
			t.Errorf("%s: numbers without their place in the code: %q", heading, more)
		}
	}
}
