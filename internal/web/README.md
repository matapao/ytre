# web

What the shell tells a browser, and what it checks of a browser's requests. The code in [shell](../shell/README.md) that serves a page calls it for each rule and keeps its own logic. It holds no state.

| What | Files |
|---|---|
| The headers that keep an answer to its origin, its frames and its type, each a rule by name | [headers.go](headers.go) |
| Origin, Fetch Metadata, and the header only the person's page sends | [requests.go](requests.go) |
| What every origin the shell serves has under `/.webapps/`, and the modules any app's page imports | [paths.go](paths.go) |

**Promises**

- Each rule sets the same headers with the same values wherever it is used. The browser is asked to keep to them: an answer that is data or a picture never runs, an app's page loads from and connects to its own origin and the `data:` and `blob:` addresses it makes, and no page frames an answer but those its rule names. The rules for data, a picture and an app's page say nothing of frames, so any page may frame such an answer unless another of its rules says who.
- `OriginIs` takes exactly one Origin, compared as ASCII without case. `OriginIsOrAbsent` also takes none, for callers that aren't pages. A post from a page's own origin needs its exact Origin or its Fetch Metadata, and neither may say otherwise.
- The person's page is told apart by its one exact Origin, the header only its script sends, and Fetch Metadata that agrees. No other page can send that header, because the shell answers no preflight for it.
- A module is served from the shell's page as a script that is read as nothing else.
- Routing, grants, approvals, the MCP server, the envelopes of rooms, operations and state, resources and the drivers import nothing, at any depth, from here, [pagehost](../pagehost/README.md), [channel](../channel/README.md) or [pairpage](../pairpage/README.md).

**Relies on** the browser to keep to the headers, and to send Origin and Fetch Metadata as it does. A program that isn't a browser sends what it likes: the shell's tokens and keys stand between it and anything it may not reach.

**Doesn't**

- know which app, device or person asks. Its callers decide what a request may do.
- cover pagehost, pairpage and channel, which set their own headers as the pages they serve need.
- hold the handlers under `/.webapps/` that need the shell's devices, rooms and apps. Those stay in the shell, by the paths named here.

**Proved by** `headers_test.go` (each rule's exact headers), `requests_test.go` (which requests pass each check), `paths_test.go` (the modules), `boundary_test.go` (what imports none of it) and the shell's tests, which check the headers on its answers.
