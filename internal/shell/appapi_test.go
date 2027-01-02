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

// texts are what app_api gives, by the file each is in, and allTexts all of it.
var texts = map[string]string{"llms.txt": appAPI, "llms-data.txt": dataAPI, "llms-work.txt": workAPI}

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
// task, each request, tool, module and event, all of app.js and screens.js, and every code a call fails with.
func TestAppAPI(t *testing.T) {
	e := newShell(t)
	own, chat := e.s.appTools(nil), e.s.assistantTools("a")
	if own[0].tool.Name != "app_api" || !reflect.DeepEqual(own[0].tool, chat[0].tool) {
		t.Fatalf("two descriptions of app_api: %+v and %+v", own[0].tool, chat[0].tool)
	}
	for part, text := range map[string]string{"": appAPI, "app": appAPI, "data": dataAPI, "work": workAPI} {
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
	// What the others are made of has no text of its own.
	unsaid := []string{web.MLKEMModule, web.NamesModule}
	equal("the modules", matches(allTexts, `(/\.webapps/\w+\.js)\b`), slices.DeleteFunc(web.Modules(), func(path string) bool { return slices.Contains(unsaid, path) }))

	app, module := said(t, "## `/.webapps/app.js`"), code(t, "app.ts")
	equal("app.js", matches(between(t, app, "import {", "}"), `(\w+)`), matches(module, `(?m)^export (?:async )?(?:function|const) (\w+)\b`))
	equal("app.js's functions", matches(app, `(?m)^(?:async )?([a-z]\w*)\(`), matches(module, `(?m)^export (?:async )?function (\w+)\(`))
	equal("app.js's constants", matches(app, `(?m)^([a-z]\w*): `), matches(module, `(?m)^export const (\w+)\b`))
	equal("Folder", matches(between(t, app, "interface Folder {", "\n}"), `(?m)^  (?:async )?([a-z]\w*)\(`),
		matches(between(t, module, "export interface Folder {", "\n}"), `(?m)^  ([a-z]\w*)\(`))
	equal("Page", matches(between(t, app, "interface Page {", "}"), `(\w+): `), matches(between(t, module, "export interface Page {", "\n}"), `readonly (\w+): `))
	equal("a status", matches(between(t, app, "status: ", ")"), `"(\w+)"`), matches(between(t, module, "export type Status = ", ";"), `"(\w+)"`))
	for _, name := range []string{"send", "here"} {
		_, options, _ := strings.Cut(between(t, app, "\n"+name+"(", "\n"), "o?: ")
		equal(name+"'s options", matches(options, `[{,] (\w+)\?: `), matches(between(t, module, "export function "+name+"(", " {\n"), `[{;] (\w+)\?: `))
	}
	equal("app.js's codes", matches(between(t, app, "An error has a `code`: ", "\n"), "`(unavailable|[a-z]+)`(?: \\(| or |\\.|,)"),
		matches(strings.Join(matches(module, `\bfail\(([^,]+),`), " "), `"(\w+)"`))

	screens, client := said(t, "## `/.webapps/screens.js`"), code(t, "screens.ts")
	const field = `(?m)^  (\w+)\??: `
	for kind, text := range map[string]string{
		"Options": between(t, screens, "interface Options {", "\n}"),
		"Scene":   "\n " + strings.ReplaceAll(between(t, screens, "interface Scene {", "}"), ", ", "\n  "),
		"Place":   "\n " + strings.ReplaceAll(between(t, screens, "interface Place {", "}"), ", ", "\n  "),
	} {
		equal(kind, matches(text, field), matches(between(t, client, "export interface "+kind+" {", "\n}"), field))
	}
	equal("Screens", matches(between(t, screens, "interface Screens {", "\n}"), `(?m)(?:^  |; )([a-z]\w*)[(:]`),
		matches(between(t, client, "// ---- What the app uses ----", "/** The sheet lies over the app"), `(?m)^  (?:get |set )?([a-z]\w*)(?:<[^>]*>)?\(`))
	equal("the screens' events", matches(between(t, screens, "`on` tells of ", "\n"), "`\"(\\w+)\"`"), matches(between(t, client, "export interface ScreensEvents {", "\n}"), `(?m)^  (\w+): \{`))

	split, lines := said(t, "## Split views"), code(t, "split.ts")
	const member = `(?m)(?:^  |; )([a-z]\w*)\??[(:]`
	public := func(names []string, not ...string) []string { // but what only the modules beside it use
		return slices.DeleteFunc(names, func(name string) bool { return slices.Contains(not, name) })
	}
	equal("a split's options", matches(between(t, split, "interface Options {", "\n}"), field), public(matches(between(t, lines, "export interface SplitOptions {", "\n}"), field), "menu"))
	equal("Pane", matches(between(t, split, "interface Pane {", "\n}"), member), public(matches(between(t, lines, "export interface Pane {", "\n}"), field), "d", "about"))
	equal("Act", matches(between(t, split, "interface Act { ", " }"), `(\w+)\??: (?:\w|\()`), matches(between(t, lines, "export interface Act {", "\n}"), field))
	equal("Split", matches(between(t, split, "interface Split {", "\n}"), member),
		public(matches(between(t, lines, "export class Split {", "\n}\n"), `(?m)^  (?:get |set )?([a-z]\w*)\(`), "constructor", "controls"))
	equal("its layouts", matches(between(t, split, "- `layout` is ", "\n"), "`([a-z-]+)`"), matches(between(t, lines, "LAYOUTS = [", "]"), `"([a-z-]+)"`))
	equal("its colours", matches(split, "`--webapps-([a-z-]+)`"), matches(lines, `var\(--webapps-([a-z-]+),`))

	operations := said(t, "## Operations")
	equal("a call's codes", matches(between(t, operations, "has a `code`: ", "\n"), "`([a-z]+)`"), matches(between(t, code(t, "operations.ts"), " Codes: ", "*/"), `([a-z]+)`))
	for file, m := range map[string]struct {
		heading string
		names   []string
	}{
		"qr.ts":         {"## QR codes", []string{"qrImage", "qrModules"}},
		"operations.ts": {"## Operations", []string{"serve", "call", "list", "follow", "use", "end"}},
		"actions.ts":    {"## Actions", []string{"registerActions"}},
		"screens.ts":    {"## `/.webapps/screens.js`", []string{"openScreens"}},
		"split.ts":      {"## Split views", []string{"openSplit"}},
	} {
		address := "/.webapps/" + strings.TrimSuffix(file, ".ts") + ".js"
		text := said(t, m.heading)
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
		{"## Package", "a list of up to 4 such images", "shell.go", []string{"const maxShots = 4"}},
		{"## Package", "cut to 16:10", "page/shell.css", []string{"aspect-ratio: 16 / 10;"}},
		{"## Package", "cut to 13:6", "page/shell.css", []string{"aspect-ratio: 13 / 6;"}},
		{"## Package", "an MP4 file with H.264", "shell.go", []string{`lowerExt(*film) != ".mp4"`}},
		{"## Package", "such as `1.0.0`", "seal.go", []string{"func versionParts("}},
		{"## Pages", "an address with no file is a 404", "origins.go", []string{"http.NotFound(w, r)"}},
		{"## Pages", "in Safari 15.5, Chrome 105, Firefox 121, Samsung Internet 20 and later", "README.md", []string{"**Runs on** Safari 15.5, Chrome 105, Firefox 121, Samsung Internet 20 and later."}},
		{"## Interfaces", "doesn't have is a 404", "origins.go", []string{"http.NotFound(w, r)"}},
		{"## Interfaces", "of up to 100 MiB and 2,000 files", "keep.go", []string{"maxKept = 100 << 20", "maxKeptFiles = 2000"}},

		{"## `/.webapps/app.js`", "The document is one JSON value of at most 64 MiB", "state.go", []string{"const maxState = 64 << 20"}},
		{"## `/.webapps/app.js`", "A file has at most 512 MiB", "shell.go", []string{"r.Body, 512<<20"}},
		{"## `/.webapps/app.js`", "at most 128 characters, no `/` or `\\`, and doesn't start with a dot. A path has at most 32 names", "shell.go",
			[]string{`^[^./\\\x00][^/\\\x00]{0,127}$`, `strings.Count(filepath.ToSlash(p), "/") >= maxAppDepth`}},
		{"## `/.webapps/app.js`", "such as `screen.4821.steer`", "app.ts", nil},
		{"## `/.webapps/app.js`", "`screen.4821.steer` is in `screen.4821`", "app.ts", []string{`name === namespace || name.startsWith(namespace + ".")`}},
		{"## `/.webapps/app.js`", "words of letters, digits, `-` and `_` with dots between, at most 200 characters", "app.ts", []string{"MAX_NAME = 200;", "name.length > MAX_NAME"}},
		{"## `/.webapps/app.js`", "A message has at most 5 MB", "app.ts", []string{"MAX_MESSAGE = 5_000_000;", "bytes.length > MAX_MESSAGE"}},
		{"## `/.webapps/app.js`", "what it says of itself, at most 8 KiB", "app.ts", []string{"MAX_ABOUT = 8 << 10;", "over(said, MAX_ABOUT)"}},
		{"## `/.webapps/app.js`", "`n` is the lowest number from 1 that was free", "../names/here.go", []string{"n = l.lowest()", "n := 1 for taken[n] {"}},
		{"## `/.webapps/app.js`", "or opened again in the same browser, within 20 minutes", "app.ts", []string{"AGAIN = 20 * 60;", "Date.now() - p.at < AGAIN * 1000"}},
		{"## `/.webapps/app.js`", "for `keep` seconds: 30 unless given, at most 20 minutes", "app.ts", []string{"KEEP = 30;", "keep = KEEP", "keep = Math.min(AGAIN, keep)"}},
		{"## `/.webapps/app.js`", "is connected, and 2 minutes more", "../names/names.go", []string{"unused = 2 * time.Minute"}},
		{"## `/.webapps/app.js`", "within 35 seconds, or 75 through a hub", "../stream/stream.go",
			[]string{"KeepAlive = 25 * time.Second", "WriteWait = 10 * time.Second", "if missed >= 2 {"}},
		{"## `/.webapps/app.js`", "let in to this app for a day", "welcome.go", []string{"welcomeLife = 24 * time.Hour"}},
		{"## `/.webapps/app.js`", "or 64 MiB from a device that comes through a hub", "../pagehost/worker.js", []string{"size > 64 * 1024 * 1024"}},
		{"## `/.webapps/app.js`", "as `d => d.best = 7` does, is `invalid`", "app.ts", []string{"made !== now && JSON.stringify(now) !== before"}},
		{"## `/.webapps/app.js`", "opens the link within 5 minutes", "welcome.go", []string{"welcomeTurn = 5 * time.Minute"}},
		{"## `/.webapps/app.js`", "at most 32 devices at a time", "welcome.go", []string{"welcomeMost = 32"}},
		{"## `/.webapps/app.js`", "With five pages or more on a list", "app.ts", []string{"of > 4 ? of ** 2 / 6 : 0"}},
		{"## `/.webapps/app.js`", "at most 128 pages connected and 64 invitations at a time", "../names/names.go",
			[]string{"appClients, totalClients = 128,", "appInvitations, totalInvitations = 64,"}},
		{"## `/.webapps/app.js`", "at most 256 names, 32 of them with `*` or `>`, and is on at most 64 lists and follows as many", "../names/names.go",
			[]string{"pageNames, pagePatterns = 256, 32", "pageLists = 64"}},
		{"## `/.webapps/app.js`", "at most 8,192 messages a second and 64 MiB, and one page a quarter of that", "../names/socket.go",
			[]string{"queued, group.Connection)", "queued, group.Installation)"}},
		{"## `/.webapps/app.js`", "At most 1 MiB goes out and 8 MiB comes back, within 30 seconds", "https.go", []string{"r.Body, 1<<20", "readLimit(res.Body, 8<<20)", "timeout = 30 * time.Second"}},
		{"## `/.webapps/app.js`", "with 64 of the app's requests at once", "../resources/resources.go", []string{"const MaxPerApp = 64", "r.uses[s] >= MaxPerApp"}},

		{"## `/.webapps/screens.js`", "what the app can show, 1 to 32", "screens.ts", []string{"MOST_SCENES = 32;", "scenes.length > MOST_SCENES"}},
		{"## `/.webapps/screens.js`", "one of, at most 32", "screens.ts", []string{"o.choices.length > MOST_SCENES"}},
		{"## `/.webapps/screens.js`", "0 by itself", "screens.ts", []string{"find((p) => p.you)?.n ?? 0"}},
		{"## `/.webapps/screens.js`", "for all the others, at most 6 KiB", "screens.ts", []string{"STATE = 6 << 10;"}},
		{"## `/.webapps/screens.js`", "An `id` has up to 24 lowercase letters, digits and dashes", "screens.ts", []string{"ID = /^[a-z0-9-]{1,24}$/;"}},
		{"## `/.webapps/screens.js`", "at most 4 at a time", "split.ts", []string{"MAX_PANES = 4;"}},
		{"## `/.webapps/screens.js`", "`\"here:2\"` for the next person at this device, `\"pad:0\"` for the browser's gamepad 0, and `\"device:3\"` for the device with the number 3", "screens.ts",
			[]string{`"here:2" for the next at the same device, "pad:0" for the browser's gamepad 0, "device:3" for member 3`}},
		{"## `/.webapps/screens.js`", "At most 16 pages are together. The place of one that is away is kept for 2 minutes", "screens.ts", []string{"MOST = 16;", "GRACE = 120;"}},

		{"llms-data.txt", "without a good one gets 401", "../gates/approvals.go", []string{`http.Error(w, "approver token required", http.StatusUnauthorized)`}},
		{"## Split views", "split between up to 4 panes", "split.ts", []string{"MAX_PANES = 4;"}},
		{"## Split views", "an SVG path in 24 by 24", "split.ts", []string{`"0 0 24 24"`}},
		{"## Split views", "in percent, and a pane has at least 10", "split.ts", []string{"MIN_SHARE = 10;"}},
		{"## QR codes", "row by row, 1 where it is dark", "qr.ts", []string{"The modules of a code row by row, 1 where it is dark."}},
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
		{"## Resources", "An app has at most 64", "../resources/resources.go", []string{"const MaxPerApp = 64", "len(items) >= MaxPerApp"}},
		{"## At a public home", "at most 1,024 characters", "steer.ts", []string{"value.length > 1024"}},
		{"## At a public home", "on its side at 3.8 seconds: in 960 by 600, it is 400 wide, 181 high and 20 from the left and bottom edges", "story.ts",
			[]string{"WIDE = 208, HIGH = 458.5,", "THERE = 3.8, LIES = 400 / 960, EDGE = 20 / 960;"}},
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
			t.Errorf("what an app's pages send and get isn't what app_api says, %d times", times)
		}
	}
	for heading, text := range left {
		if more := matches(text, `(.{0,40}\b\d.{0,20})`); len(more) > 0 {
			t.Errorf("%s: numbers without their place in the code: %q", heading, more)
		}
	}
}
