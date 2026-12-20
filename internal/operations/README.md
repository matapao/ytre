# operations

What an app's pages can do, as MCP tools, and the connection they serve and call them on. An app declares its operations in `app.json` under `operations`, each an MCP Tool object: `name`, `title`, `description`, `inputSchema`, `outputSchema` and `annotations`. Its pages reach them as `<app>.<operation>`. A call is one MCP `tools/call` request, carried as its bytes to a page that serves the operation, and its answer back the same way. [operations.ts](../../ui/operations.ts) is the page's side, loaded from `/.webapps/operations.js`.

A page opens one connection at `/.webapps/operations` on its app's origin: a WebSocket with the subprotocol `webapps.operations.v1`, or a [stream](../stream/README.md) where a worker encrypts its fetches. Each message is a JSON line, a newline and a body that passes through unread. [pages.go](pages.go) describes the messages. A page may call its own app's operations and follow its own app's state. A turn the app started may call the operations the app named for it, through the [shell](../shell/README.md)'s MCP server. Pages on this computer, on other devices over Wi-Fi or a hotspot, and through the hub meet in the same place.

**Promises**

- A declaration is read strictly. A schema uses only `type`, `properties`, `required`, `additionalProperties`, `items`, `enum`, `const`, `minimum`, `maximum`, `minLength`, `maxLength` and `pattern`, and both schemas describe an object. An operation that isn't `readOnlyHint` requires `idempotencyKey`, a string, or `expectedVersion` in its input, so a retry is safe.
- Go and `operations.js` judge a schema and a value the same way: strings by their characters, numbers as doubles, patterns as a page reads them with the `u` flag, and only those both read alike.
- A page connects with a token in its first message: the app's own, or on a device the device's for that app. It calls its own app's operations alone, and serves only those `app.json` declares.
- A request and its answer arrive with the bytes they were sent with. A turn's call reaches the page as a page's call does, with a stamp of its own.
- A call is offered to the page that said last that it serves the operation. A page that doesn't take it within 5 seconds is passed over, and only the page that took it gets the request, so each call runs once.
- With no page serving an operation, a call fails at once as `nobody`. When the page running it goes away, the call fails as `lost`: whether it was carried out is unknown.
- What each side sends is kept until the other acknowledges it, and a connection that comes back within 60 seconds resumes where it was. After that its session ends, with its calls.
- A save of the app's document, a change to its folders through the shell and the end of the app's turn each send a CloudEvent of type `webapps.state.changed` to the pages that follow the app. One that starts to follow gets the document's revision first. Its `from` is a stamp, the same for the same device or page and saying nothing of either. An answer carries none.
- A line is at most 8 KiB and a body 1 MiB. A session keeps at most 1024 messages or 16 MiB waiting for acknowledgment, and all sessions together 256 MiB. There are at most 256 sessions, 64 for one app, and 64 calls waiting for one page. A stream sends at most 256 KiB ahead of what was read, and a call lasts at most an hour.

**Relies on** the [shell](../shell/README.md) for tokens, origins and stamps.

**Doesn't** read a request or an answer, check a result (`operations.js` does, in the page that answers and in the page that called, and the shell for a turn), keep anything on disk, or deliver to a page that isn't connected. Calls from other apps and AI chats, and approvals, are not here yet.

**Proved by** `schema_test.go` with the examples in `testdata/schemas.json`, which `ui/tests/operations.mjs` checks too; `pages_test.go` (bytes and SHA-256, no holder, a holder asleep and gone, resuming, streams, state, declarations, and two pages serving one operation); `../shell/operations_test.go` (tokens, origins and devices through the hub), `../shell/mcp_test.go` (a turn's call) and `../shell/direct_test.go` (a device's page on Wi-Fi with no hub).
