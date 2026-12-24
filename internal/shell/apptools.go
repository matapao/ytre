package shell

// The shell's own tools, over MCP, for whatever system the person lets use
// them: the shell's chat, an app's editor, and anything that speaks MCP and has
// the shell added as a server (/mcp), such as an agent runtime. None of it
// needs AI. With them a system reads what an app's page can use, and puts an
// app it made among the person's apps, where its icon shows on the shell's
// home. They say what ytre offers, never how an app looks.

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/matapao/ytre/internal/gates"
	"github.com/matapao/ytre/internal/identity"
)

type appTool struct {
	tool *mcp.Tool
	run  func(args map[string]any) *mcp.CallToolResult
	// runIn: in place of run, for one that waits as long as its request does and checks for itself who may use it.
	runIn func(ctx context.Context, args map[string]any) *mcp.CallToolResult
}

// appTools are the shell's own tools: an app installed from a folder, the apps
// installed, and the connectors (connectors.go).
func (s *shell) appTools(edits *turnEdits) []appTool {
	tools := []appTool{
		appAPITool(),
		{
			tool: &mcp.Tool{Name: "list_apps", Title: "The installed apps", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
				Description: identity.Say("The web apps installed in {product}: each one's id, name, version and description."),
				InputSchema: map[string]any{"type": "object"}},
			run: func(map[string]any) *mcp.CallToolResult {
				var out strings.Builder
				for _, app := range s.Apps() {
					fmt.Fprintf(&out, "%s: %s %s. %s\n", app.ID, app.Name, app.Version, app.Description)
				}
				if out.Len() == 0 {
					return textResult("No apps are installed.")
				}
				return textResult(out.String())
			},
		},
	}
	if edits != nil && edits.turn.spec.Make != "" {
		// Creator has the API reference and the open project's read and save operations.
		return append(tools[:1], edits.tools(s)...)
	}
	tools = append(tools, s.installTool(edits))
	if edits != nil {
		tools = append(tools, edits.tools(s)...)
	}
	return append(tools, s.connectorTools(edits != nil)...)
}

func (s *shell) installTool(edits *turnEdits) appTool {
	description := identity.Say("Install a web app in {product} from a folder on this computer, or update the one installed with its id. ")
	install := s.installApp
	if edits != nil {
		description = "Install a new app from a complete local folder. For an existing app use read_app and deploy_app. "
		install = func(folder string) (AppInfo, error) { return edits.install(s, folder) }
	}
	return appTool{
		tool: &mcp.Tool{Name: "install_app", Title: "Install an app",
			Description: description +
				"The folder holds app.json and the app's page, index.html, with what the page loads beside it (relative paths): " +
				"any framework or library it uses too, so it works offline. " +
				`app.json: {"id": lowercase letters, digits and dashes, "name", "version", "description", "icon": an image file in the folder}. ` +
				identity.Say("{product} serves the folder as the app's own site, and its icon shows on the {product} home."),
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{
				"folder": strProp("The app's folder: an absolute path"),
			}, "required": []string{"folder"}}},
		run: func(args map[string]any) *mcp.CallToolResult {
			folder, _ := args["folder"].(string)
			app, err := install(folder)
			if err != nil {
				return errorResult("%s", err)
			}
			return textResult(fmt.Sprintf("Installed %s %s (%s). It is on the %s home now.", app.Name, app.Version, app.ID, identity.This.Name))
		},
	}
}

// Only run a local tool after decoding its entire argument object.
func toolHandler(run func(context.Context, map[string]any) *mcp.CallToolResult) mcp.ToolHandler {
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, err := gates.DecodeArguments(req.Params.Arguments)
		if err != nil {
			return errorResult("%s", err), nil
		}
		return run(ctx, args), nil
	}
}

type toolServer interface {
	AddTool(*mcp.Tool, mcp.ToolHandler)
}

func (s *shell) addAppTools(srv toolServer, edits *turnEdits) {
	for _, t := range s.appTools(edits) {
		srv.AddTool(t.tool, toolHandler(func(_ context.Context, args map[string]any) *mcp.CallToolResult { return t.run(args) }))
	}
}

// installApp installs the app in folder and adds what its graph declares, as
// the shell does for its apps as it starts.
func (s *shell) installApp(folder string) (AppInfo, error) {
	if folder == "" || !filepath.IsAbs(folder) {
		return AppInfo{}, errors.New("the folder must be an absolute path")
	}
	return s.addApp(folder, folder, true)
}

// appAPITool is app_api, the same for every caller.
func appAPITool() appTool {
	return appTool{
		tool: &mcp.Tool{Name: "app_api", Title: "What an app can use", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
			Description: identity.Say("What a {product} app's page can use: app.json, its origin and token, and the API for its document, actions, ") +
				"work, folders, operations, live rooms, connections to services and calls waiting for the person.",
			InputSchema: objectSchema(map[string]any{})},
		run: func(map[string]any) *mcp.CallToolResult { return textResult(appAPI) },
	}
}

// appAPI is what an app's page can use, as app_api tells it.
var appAPI = identity.Say(`A {product} app is a folder of static files: app.json and index.html, with what the page loads beside it (relative paths):
any framework or library it uses too, copied or built into the folder, so it loads nothing from elsewhere and works offline.
{product} serves it at an origin of its own, at /apps/<id>/, and opens it with #token=<the app's token> in its address: the
page takes the token from location.hash, keeps it (sessionStorage), and sends it with every call below as
"Authorization: Bearer <token>", to its own origin. Its id is in its address (location.pathname is /apps/<id>/): the
page reads it from there rather than writing it in, so a copy of the app, under an id of its own, works as well. An app
reaches only its own document, turns, folders, connections and calls. A device that keeps the app opens it while this
computer is away too: with no token in the address, and nothing below answers. Show what the page can without them.

app.json
- id: lowercase letters, digits and dashes. name, version, description. icon: an image file in the folder.
- editable (optional): false when its maker keeps it as it is: it is installed locked, runs only as it came, and is
  updated only from where it came.
- https (optional): [{"name", "method": "GET" | "POST", "url"}]: exact addresses the page may reach, each through
  GET or POST /shell/apps/<id>/https/<name>. The browser blocks direct external requests. Bundle assets
  locally and keep credentials out of the app. Changing these grants requires the owner's review in {product}.
  The service gets the body, its Content-Type and, as Authorization, what the page gives as X-Authorization. The page
  gets the service's status, Date, Content-Type and body. At most 1 MiB goes out and 8 MiB comes back, within 30 seconds,
  with 64 requests of the app's at once. A refusal by {product} itself has X-Webapps-Shell: refused.
- sandboxed (optional): ["folder"]: folders of the app with pages it shows but doesn't trust, such as a game it
  hosts. Their pages have an opaque origin, so they can't reach the app's data. Only the app's own pages may frame them.
  On a device that uses a hub, such a page may get no other file: put its scripts, styles and pictures in the page itself.
  A frame with a sandbox attribute gets no page of the app's there: leave the attribute out, as the folder does the same,
  or give the frame its page in srcdoc.
- graph and localTools (optional): tools the app came with, and whether they work in it. Keep them as they are.
- operations (optional): what its pages can do, as MCP tools: [{"name", "title"?, "description", "inputSchema",
  "outputSchema", "annotations"?}]. Names use lowercase letters, digits and underscores. Schemas use only type,
  properties, required, additionalProperties, items, enum, const, minimum, maximum, minLength, maxLength and pattern,
  and describe an object. One that changes something (no "readOnlyHint": true) requires "idempotencyKey" (a string)
  or "expectedVersion" in its input, so a call made again can be told from a new one. The person reads the description
  where they choose what asks them: begin it with one plain sentence that says what the operation does.
- approvals (optional): what you suggest asks the person when an AI works in the app, by the name of an operation or of
  a service: {"add_note": "nothing", "mail": "both"}. "send" asks before a call goes, "answer" before its answer comes
  in. For a name left out, what changes something is suggested to ask before it goes. Everything asks both ways until
  the person takes the suggestion or chooses otherwise. What deletes is never suggested to go unasked.

Its document
- GET /shell/apps/<id>/state: the app's one JSON document (null before the first save), its revision in the ETag header.
- PUT /shell/apps/<id>/state with "If-Match: <that ETag>" and the whole document (JSON, at most 64 MiB): 204 and the
  new ETag, or 412 when another page saved first (read it again and make the change again). Any other answer means it
  wasn't saved, such as when the computer's disk is nearly full: tell the person.

Actions and optional work
- import { registerActions } from "/.webapps/actions.js" offers what the page can do to the assistant beside the app:
  registerActions([{name:"add_note", description:"Save a note.", fields:["text"], run:async ({text}) => saveNote(text)}]),
  once per page. Names use lowercase letters, digits and underscores and start with a letter. Inputs are strings.
- GET /shell/work returns {available}. POST /shell/work gives a task to an agent runtime on the person's computer, with
  {"description":text, "context"?:[text, which the driver reads as "Context item 1:", "Context item 2:" and so on],
   "label"?:text, "destination"?:text, "folder"?:folder ("none" for temporary), "thread"?:earlier session in this folder,
   "files"?:[{"path": of a file in the folder, named to the driver}],
   "resources"?:[tool names], "skipUnavailable"?:true to start without those that are gone, which "turn" then names,
   "actions"?:[{"name","description","input":JSON Schema}], "operations"?:[names of its declared operations],
   "route"?:{"entry":id, "mostAsks"?:number, "nodes":[{"id", "title"?, "description"?, "context"?:[text], "exports"?:[the
   tools, actions and nodes it uses], "answer"?:true, "input"?:JSON Schema}]}: the entry node does the task, and asks each
   node with "answer" as a tool named by its id,
   "keep"?:true to continue when the page closes}. The shell binds the app, and the person's Settings choose the driver. "work-chat" is reserved.
  With "choice":{"options":[{"id","title","detail"?}]} and the description alone, done's text is {"id","reason"?} as JSON.
  This returns a Server-Sent Events stream. What the task sends to a service or an operation, and what comes back, waits
  for the person until they allow it for the app. That is theirs to choose in {product}, and no request of the app's does it.
  Events: turn {turn, unavailable?}, session {session}, ask {state, node, ask}: a node asked, activity {text: a line the driver says, "Using" and the name of one of these
  tools, "Running a command", "Using a tool", or "Waiting for you" and for what, held?: the <item> of /boxes it waits on},
  tool {name}, call {id, name, arguments}: a function the page answers with POST /shell/turns/answer {"id", "result"}
  or {"id", "error"}; done {ok, text, error?, session?, cancelled?}.
- GET /shell/turns?app=<id>: its turns. GET /shell/turns?turn=<turn>&after=<event id>: one's stream again.
  POST /shell/turns/stop {"turn"}.

Its folders
- /shell/folders/<id>/<folder>?op=list|read&path=<path in it> (GET), ?op=write|mkdir&path=… (POST; write's body is
  the file, at most 512 MiB), DELETE: the folder gone. A path written to has at most 32 names.

Its connections: services a turn uses as tools, whose keys and sign-in {product} keeps
- GET /shell/connections?app=<id>: {connections: its own, shared: the person's own and other apps' they let it use on
  their behalf}, each with its tools' names, which a turn's tools name.
- POST /shell/connections {"app", "id", "kind": "mcp", "url", "title"?, "headers"?, "inputs"?, "enabled": true}: an MCP
  server.
- POST /shell/connections {"app", "id", "kind": "http", "base_url", "title"?, "headers"?, "inputs"?, "auth"?, "nodes", "enabled": true}:
  a web API. nodes are its calls by name: {"title", "description", "inputSchema", "annotations"?: {"readOnlyHint": true},
  "behind": {"call": {"method", "path": "/orders/{id}", "query": [arguments sent there; the rest go in the body]}}}.
  Where headers, addresses and auth say {name}, {product} fills in the input of that name. auth is how it signs in with
  OAuth: {"grant": "code", "authorizationUrl", "tokenUrl", "revocationUrl"?: asked to end a sign-in that is lost here,
  "scopes", "clientId": "{name}", "clientSecret"?: an input's name}.
- POST /shell/connections/<id>/<connection>/<action>: enable, disable, remove, rediscover (reads an MCP server's tools
  again, and enables it), signin (gives the address to open), signout, headers {"headers"}, inputs {"inputs"}, meta {"meta"}. {product}
  keeps headers and inputs and never shows them back. "" removes one, and a change to them, the address or auth signs the
  connection out. meta is the app's own notes on it, any JSON, which both kinds take when they are added too. A signin is
  refused on a paired device: the service sends the person back to the computer {product} runs on.
- A call to one has 120 seconds, and its answer is at most 16 MiB.
- In the list, signedIn says whether a connection with auth is signed in, signingIn that the person is doing it now, and
  signInError why it failed or ended.

Its operations, between its pages
- import { serve, call, list, follow, use } from "/.webapps/operations.js". It takes the token from the address;
  use(token) gives it one kept elsewhere. It connects again by itself. await list() is what app.json declares.
- const stop = await serve("add_note", async ({text}, {from, signal, input, write}) => ({count})) answers calls to
  add_note from the app's pages, here or on a paired device, while this page is open. Arguments are checked against
  inputSchema before the handler runs, and its result against outputSchema. from is the same for the same caller and
  says nothing more. signal is aborted when the call is cancelled or its time is up.
- await call("add_note", {text}, {timeout:10000}) is the result. timeout is in milliseconds, an hour at most. Without
  one, a call waits while this page isn't connected. signal, an AbortSignal, cancels it. A failure has a code: nobody
  (no page serves it now), unavailable (no page took it, or this one has no token), busy (64 calls at once), lost
  (whether it ran is unknown), refused, invalid, timeout, cancelled or failed.
- To call again after lost or timeout and not do it twice, give args an idempotencyKey you made and the same one each
  time: the page that answered gives its first result again while it stays open. A missing one is filled in, new for
  each call.
- Arguments and a result are at most 1 MiB. Longer data goes as bytes. call's input, a Uint8Array or an async iterable of
  them, is what the handler reads with for await (const bytes of input). What it sends with await write(bytes) comes
  to call's output, a function, in order and before the result.
- follow(e => …) hears the document's revision, then each change. e.subject is "document", "folders/<name>", or
  "folders" when work the app sent ended. Read the state again and render from it, whoever made the change.
- Work the app sends with "operations":[names] may call those operations, as the tools <id>.<name>, while it runs. Each
  call goes to a page that serves it, with from the turn's own, and waits for the person as one to a service does.

Live between its pages (a game on two phones, a quiz on a screen), without a server of its own
- import { connect, joinFromLocation } from "/.webapps/rooms.js"; const rooms = await connect().
- To start: const o = await rooms.open({participants:8, observers:4, code:true}), then
  await rooms.join({room:o.room, owner:o.owner, name, role}). o.code is a short code to type.
- With sealed:canSeal() in place of code, only the pages in the room can read what it sends. canSeal is exported by the
  same module. Everyone else joins by a link from rooms.link, which carries the key.
- To join: const at = joinFromLocation(); if it isn't null, await rooms.join({...at, name}). Or rooms.join({code, name}).
- To come back after a reload: keep {room, resume} from what join returned in sessionStorage, with key: rooms.key if the
  room is sealed, and join with that. The place is kept for 90 seconds, or open's grace, in seconds, a day at most.
- const l = await rooms.link({role}): l.url opens this page on another device and joins once, within 5 minutes, or
  link's ttl, in seconds, a day at most. The leader makes it, or the opener with room and owner. await rooms.qr(l.url) is
  its QR code as a data URL. The other device must be able to open the app: paired with {product}, or by a link it shared.
  A link the app makes itself, with what it needs after the #, is given as await pageLink(href), from the same module.
- rooms.send(data, {to:"all" | "leader" | a member's number}). rooms.state(data) sets this member's state, whole: who
  joins or comes back gets everyone's. rooms.you and each of rooms.members are {n, name, role, observer, connected,
  state}, n being the member's number. rooms.leading says whether this page leads.
- rooms.sendBytes(bytes, {to, droppable:true}) sends a Uint8Array, and returns false when it didn't go. What is
  droppable, such as a video's frames, is left out for a page that is behind.
- rooms.on("message", ({from, data}) => …), and "bytes" {from, bytes}, "members" {members, leader}, "leader" {leader},
  "state" {from, data}, "closed" {reason}, "connection" {connected, code}, "refused" {code, message}: something sent
  wasn't taken. At most, a message is 128 KiB, a state 8 KiB and bytes 5 MiB.
- It connects again by itself, and "connection" says connected:true once the page is back in its place. It doesn't after
  code 4001 (the member connected elsewhere) or 1008, or after "closed" (the room ended, or the place was given up):
  connect() again. Nothing is kept after the room ends, so save what should last in the document. Let the leader decide
  what counts, and send the whole state, not steps.

Optional resources for independent channels within this installation
- GET /shell/apps/<id>/resources returns {resources:[{id,kind,name,target,method?}]} for all its pages.
- POST there with {"kind":"connector","name":"work","target":"books_find"} using an available tool's graphName.
  The returned id selects a private HTTP pool or MCP session on that connector, with its existing permissions and
  account. Bind it in tools as {"name":"books_find","instance":id,"as":"work_find","mode":"ask"}. Use the optional
  alias in graph exports. The same tool may have different aliases for different instances. Omitting instance uses
  this app's default channel.
- Or POST {"kind":"https","name":"work","target":"feedback","method":"POST"} for an exact app.json address.
  Send the id as X-WebApps-Instance on that address's /https request. The header stays in {product}.
- Up to 64 named instances per app. Names are unique per kind. DELETE /shell/apps/<id>/resources/<instance> to
  cancel and release. A restart, replacement or withdrawn grant ends the affected IDs. Never reuse an old ID.
- On this computer, import { resources } from "/.webapps/resources.js" is one client for them, the document, folders and
  rooms: const r = resources(token, {doc:{kind:"document"}, work:{kind:"service", tool:"books_find", instance:id}}),
  then await r.open("doc"). And import { connect } from "/.webapps/wires.js" carries bytes between the app's pages that
  give the same name: const w = await connect(token, ["pad"]), then w.send(1, bytes) and (await w.read(1)).bytes.
- For a call with an instance, show its name, keep cards separate by item ID and send the instance and displayed
  digest with the person's decision. A standing approval for an instance ends when it does.

Its calls waiting for the person: what its work sends, and what comes back, unless they allowed that for the app. A tool
named as {"name", "mode":"ask"} is one the app wants them to see each call of: it waits whatever they allowed
- GET /boxes: those waiting, each {id, call, box: "outbox" for the request or "inbox" for its answer, status, node,
  request: {summary, arguments, digest}, content?: {text}}. With ?all=1 also those decided, for up to an
  hour after the call ended.
- POST /boxes/<id>/approve or /reject. Approve a request with {"arguments"} to send those instead, and an answer with
  {"text"} to deliver that instead.
- One with interrupted: true was sent, and nothing says that it was carried out: it was cut off, or an operation answered
  with an error. Ask the person whether it arrived, and POST /shell/held/<id>/settle {"arrived": true or false}. Its
  settled then says so.
- The page can reject any of them. It can approve those with inApp: true, once the person has turned that on for the app,
  under Approvals in {product}. The rest they decide in {product} itself, under "Waiting for you": show that it waits there.
- One with borrowed: true uses a shared connection, on the person's authority. The page can never approve it.`)
