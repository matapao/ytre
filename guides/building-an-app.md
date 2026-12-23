# Building an app

An app is a folder with `index.html`, its local assets and an `app.json` manifest.

```json
{"id":"counter","name":"Counter","version":"1.0.0"}
```

Use a lowercase ID with letters, digits and dashes. Reserve `shell` for ytre.
Bundle the assets the page needs offline. Add `graph` for tools, `https` for exact network grants and
`operations` for what the app’s pages can do, as MCP tools. An app’s turn calls one that changes something only
once the person approves it, unless it is marked `destructiveHint: false` and `openWorldHint: false`. One marked
`readOnlyHint` waits for the person only when it is also marked `openWorldHint`.
A maker lock (`"editable": false`) allows only newer versions from the original source.
Read the app token from the URL fragment and send `Authorization: Bearer <token>` only to the
app’s own origin. The [app API](../internal/shell/apptools.go) describes the available operations.

| Need | Interface |
| --- | --- |
| Persist a document | `/shell/apps/<id>/state`. Save with the current ETag and handle conflicts. |
| Work with files | `/shell/folders/<app>/<folder>` |
| Use a declared GET or POST address | `/shell/apps/<id>/https/<name>` |
| Offer an existing control to Assistant | [registerActions](../ui/actions.ts) on the local app page |
| Delegate a task and follow it | `/shell/work` and `/shell/turns`. ytre selects the runtime. |
| Use a service in a task | Register its MCP server or web API at `/shell/connections`, or use a connector the person shares with the app. |
| Separate connector sessions | `/shell/apps/<id>/resources` and [named resources](../ui/resources.ts) |
| Share live state | [Rooms](../ui/rooms.ts) via `/.webapps/rooms.js`. Sealed rooms require a link with the key in its fragment. |
| Let other devices open a page of the app, such as a phone that steers it | `offer(page, show)` via `/.webapps/rooms.js`. Draw the link it gives as a code in the app’s own style. `qrImage(link)` from `/.webapps/qr.js` gives a picture of it, for an app that doesn’t draw its own. It is empty while no other device reaches the app, and changes with how they do: directly, through the hub or at a public name. On the person’s own computer, a device must be paired and given the app, unless the person lets devices on their network in to the app as they scan. The app does nothing different either way, and can’t ask for it. The link changes every few minutes then, so draw each one. At a public name anyone with the link can open it. |
| Serve and call the app’s operations, and follow its state | `serve`, `call`, `list` and `follow` from [operations](../internal/operations/README.md) via `/.webapps/operations.js` |

Use **Edit → Share** to export a `.webapp` ZIP with the manifest at its root.
A site can publish a [catalogue](../internal/shell/catalogue.go) at `/.well-known/webapps.json`.
Include each package’s SHA-256. Users can paste the site address into **Add a web app**.
