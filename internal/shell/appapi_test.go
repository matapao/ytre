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
	"github.com/matapao/indre/mount"

	"github.com/matapao/ytre/internal/web"
)

// texts are what app_api gives, by the file each is in, and allTexts all of it.
var texts = map[string]string{"llms.txt": appAPI, "llms-rooms.txt": roomsAPI, "llms-work.txt": workAPI}

var allTexts = strings.Join(slices.Collect(maps.Values(texts)), "\n")

// said is what the texts have under a heading, to the next of its level or above. A heading can go on after a colon.
func said(t *testing.T, heading string) string {
	t.Helper()
	text := allTexts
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
	b, err := os.ReadFile(file) //nolint:gosec // a source file the test names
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
// task, each request, tool, module and event, all of app.js and of a room's calls, and every code a call fails with.
func TestAppAPI(t *testing.T) {
	e := newShell(t)
	own, chat := e.s.appTools(nil), e.s.assistantTools("a")
	if own[0].tool.Name != "app_api" || !reflect.DeepEqual(own[0].tool, chat[0].tool) {
		t.Fatalf("two descriptions of app_api: %+v and %+v", own[0].tool, chat[0].tool)
	}
	for part, text := range map[string]string{"": appAPI, "app": appAPI, "rooms": roomsAPI, "work": workAPI} {
		args := map[string]any{}
		if part != "" {
			args["part"] = part
		}
		r := own[0].run(args)
		if given, ok := r.Content[0].(*mcp.TextContent); r.IsError || !ok || given.Text != text {
			t.Errorf("app_api gives something else as %q", part)
		}
	}
	if r := own[0].run(map[string]any{"part": "tools"}); !r.IsError {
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
		if !strings.Contains(allTexts, name) || !strings.Contains(code(t, "words.ts"), `"`+name+`"`) {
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

	for name := range texts {
		if name != "llms.txt" && !strings.Contains(said(t, "## Interfaces"), "/"+name) {
			t.Errorf("app_api doesn't say where %s is", name)
		}
	}
	// The screens of one app, and what splits a page, are in the interface's own description alone.
	unsaid := []string{web.MLKEMModule, web.ScreensModule, web.LayoutModule}
	equal("the modules", matches(allTexts, `(/\.webapps/\w+\.js)\b`), slices.DeleteFunc(web.Modules(), func(path string) bool { return slices.Contains(unsaid, path) }))

	app, module := said(t, "## `/.webapps/app.js`"), code(t, "app.ts")
	equal("app.js", matches(between(t, app, "import {", "}"), `(\w+)`), matches(module, `(?m)^export (?:async )?function (\w+)\(`))
	equal("app.js's signatures", matches(app, `(?m)^(?:async )?([a-z]\w*)\(`), matches(module, `(?m)^export (?:async )?function (\w+)\(`))
	for _, kind := range []string{"Room", "Folder"} {
		equal(kind, matches(between(t, app, "interface "+kind+" {", "\n}"), `(?m)(?:^  |; )(?:async )?([a-z]\w*)[(:]`),
			matches(between(t, module, "export interface "+kind+" {", "\n}"), `(?m)^  (?:readonly )?([a-z]\w*)[(:]`))
	}
	equal("a member", matches(between(t, app, "interface Member {", "}"), `(\w+): `), matches(between(t, module, "export interface Member {", "\n}"), `readonly (\w+): `))
	equal("a room's status", matches(between(t, app, "  status: ", "\n"), `"(\w+)"`), matches(between(t, module, "export type Status = ", ";"), `"(\w+)"`))
	equal("app.js's codes", matches(between(t, app, "An error has a `code`: ", "\n"), "`(unavailable|[a-z]+)`(?: \\(| or |\\.|,)"),
		slices.DeleteFunc(matches(strings.Join(matches(module, `\bfail\(([^,]+),`), " "), `"(\w+)"`), func(code string) bool { return code == "closed" })) // join's own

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
		if !strings.Contains(text, address) {
			t.Errorf("%s doesn't have %s", m.heading, address)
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
	for _, m := range regexp.MustCompile("`(GET|POST|PUT|DELETE) (/[^\\s`?]+)").FindAllStringSubmatch(allTexts, -1) {
		requests++
		path := regexp.MustCompile(`\{\w+\}`).ReplaceAllString(m[2], "x")
		if _, at := mux.Handler(httptest.NewRequestWithContext(t.Context(), m[1], path, http.NoBody)); !strings.HasPrefix(at, m[1]+" ") || strings.HasSuffix(at, "/") {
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

// Every number the texts give is one the code has. A new number needs its place in the code here.
func TestAppAPINumbers(t *testing.T) {
	left := map[string]string{}
	for name, text := range texts {
		before, _, _ := strings.Cut(text, "\n## ")
		left[name] = flat(before)
	}
	for _, m := range regexp.MustCompile(`(?m)^(## [^:\n]+)`).FindAllString(allTexts, -1) {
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

		{"## `/.webapps/app.js`", "The document is one JSON value of at most 64 MiB", "state.go", []string{"const maxState = 64 << 20"}},
		{"## `/.webapps/app.js`", "A file has at most 512 MiB", "shell.go", []string{"r.Body, 512<<20"}},
		{"## `/.webapps/app.js`", "at most 128 characters, no `/` or `\\`, and doesn't start with a dot. A path has at most 32 names", "shell.go",
			[]string{`^[^./\\\x00][^/\\\x00]{0,127}$`, `strings.Count(filepath.ToSlash(p), "/") >= maxAppDepth`}},
		{"## `/.webapps/app.js`", "The host has the number 0. A guest has the lowest number from 1 that is free, and keeps it for 20 minutes", "app.ts",
			[]string{"host: Person = { n: 0,", "p = was?.n === i + 1 ? was : { n: i + 1,", "GRACE = 20 * 60;"}},
		{"## `/.webapps/app.js`", "at most 100, which it is unless given", "app.ts", []string{"MOST = 100;", "Math.min(MOST, Math.max(1, Math.floor(o.guests ?? MOST)))"}},
		{"## `/.webapps/app.js`", "been away for 30 seconds", "app.ts", []string{"AWAY = 30_000;", "now - (away.get(n) ?? now) >= AWAY"}},
		{"## `/.webapps/app.js`", "within 35 seconds, or 75 through a hub", "../stream/stream.go",
			[]string{"KeepAlive = 25 * time.Second", "WriteWait = 10 * time.Second", "if missed >= 2 {"}},
		{"## `/.webapps/app.js`", "let in to this app for a day", "welcome.go", []string{"welcomeLife = 24 * time.Hour"}},
		{"## `/.webapps/app.js`", "or 64 MiB from a device that comes through a hub", "../pagehost/worker.js", []string{"size > 64 * 1024 * 1024"}},
		{"## `/.webapps/app.js`", "as `d => d.best = 7` does, is `invalid`", "app.ts", []string{"made !== now && JSON.stringify(now) !== before"}},
		{"## `/.webapps/app.js`", "opens the link within 5 minutes", "welcome.go", []string{"welcomeTurn = 5 * time.Minute"}},
		{"## `/.webapps/app.js`", "at most 32 devices at a time", "welcome.go", []string{"welcomeMost = 32"}},
		{"## `/.webapps/app.js`", "With five pages or more in the room", "app.ts", []string{"here > 4 ? here ** 2 / 6 : 0"}},
		{"## `/.webapps/app.js`", "and 24 MiB in all its copies", "app.ts", []string{"MAX_COPIES = 24 << 20;"}},
		{"## `/.webapps/app.js`", "at most 64 rooms and 128 pages", "../rooms/rooms.go", []string{"appRoomLimit, totalRoomLimit = 64,", "appClients, totalClients = 128,"}},
		{"## `/.webapps/app.js`", "at most 8,192 messages and states a second and 64 MiB, and one page a quarter of that", "../rooms/socket.go",
			[]string{"queued, group.Connection)", "queued, group.Installation)"}},
		{"## `/.webapps/app.js`", "`state` is whole, and at most 4 KiB", "app.ts", []string{"MAX_STATE = 4 << 10;", "encode(next).length > MAX_STATE"}},
		{"## `/.webapps/app.js`", "A message has at most 4 MiB", "app.ts", []string{"MAX_MESSAGE = 4 << 20;", "bytes.length > MAX_MESSAGE"}},
		{"## `/.webapps/app.js`", "nobody has been there for 20 minutes", "../rooms/rooms.go", []string{"idleRoom = 20 * time.Minute"}},
		{"## `/.webapps/app.js`", "At most 1 MiB goes out and 8 MiB comes back, within 30 seconds", "https.go", []string{"r.Body, 1<<20", "readLimit(res.Body, 8<<20)", "timeout = 30 * time.Second"}},
		{"## `/.webapps/app.js`", "with 64 of the app's requests at once", "../resources/resources.go", []string{"const MaxPerApp = 64", "r.uses[s] >= MaxPerApp"}},

		{"llms-rooms.txt", "without a good one gets 401", "../gates/approvals.go", []string{`http.Error(w, "approver token required", http.StatusUnauthorized)`}},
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
		{"## Resources and wires", "the first name has the id 1, the next 2", "wires.ts", []string{"names.map((_, i) => i + 1)"}},
		{"## Resources and wires", "at most 255 characters", "wires.go", nil}, // indre's, tried below, as are the names of an app
		{"## Resources and wires", "`flags` is `1` for bytes that a newer message replaces while they wait", "wires.ts", []string{"Droppable = 1", "if (replace) s.outgoing.pop()"}},
		{"## Resources and wires", "`false` while 64 KiB wait on a name", "wires.ts", []string{"Window = 65536", "if (s.queued + extra > Window) return false"}},
		{"## Resources and wires", "`flags` `4` on a name that was read too slowly", "wires.go", []string{`Flags: wire.Error, Bytes: []byte("reader too slow")`}},
		{"## Resources and wires", "A message has at most 64 KiB", "wires.ts", []string{"if (bytes.length > Window) invalid()"}},
		{"## Resources and wires", "at most 2,048 messages and 16 MiB a second", "wires.go", []string{"group.Connection.Allows(frames, size, 0)"}},
		{"## Resources and wires", "at most 16 connected pages and 128 names in all of them together", "wires.go", []string{"b.s.wires.OpenWith(b.installation, names)"}},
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
	var names mount.Table
	defer names.Close()
	bind := func(app string, n, long int) error {
		_, err := names.Open(app, slices.Repeat([]string{strings.Repeat("a", long)}, n))
		return err
	}
	if bind("a", 128, 255) != nil || bind("a", 1, 1) == nil || bind("b", 1, 256) == nil {
		t.Error("an app's names aren't what app_api says")
	}
	for range 16 {
		if bind("c", 1, 1) != nil {
			t.Error("an app has fewer pages on its wires than app_api says")
		}
	}
	if bind("c", 1, 1) == nil {
		t.Error("an app has more pages on its wires than app_api says")
	}
	for heading, text := range left {
		if more := matches(text, `(.{0,40}\b\d.{0,20})`); len(more) > 0 {
			t.Errorf("%s: numbers without their place in the code: %q", heading, more)
		}
	}
}
