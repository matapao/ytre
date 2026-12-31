# Building an app

[llms.txt](../../internal/shell/llms.txt) has what a web app consists of, what its pages can and can't do and the module most
apps use, [llms-data.txt](../../internal/shell/llms-data.txt) split views, QR codes and how to reach the saved data without
that module, and [llms-work.txt](../../internal/shell/llms-work.txt) the interfaces for tools, agent runtimes and services.
Each stands alone.
ytre serves them at `/llms.txt`, `/llms-data.txt` and `/llms-work.txt`, also at a public home, and gives them as the MCP
tool `app_api`.

An app is a folder with `index.html`, its local assets and an `app.json` manifest. Links in it, and names that start
with a dot or hold `\` or `:`, are left out. A package made elsewhere with `\` or `:` in a name is refused.

```json
{"id":"counter","name":"Counter","version":"1.0.0"}
```

Use a lowercase ID with letters, digits and dashes. Reserve `shell` for ytre.
Bundle the assets the page needs offline. Add `graph` for tools, as the
[graph file](../../internal/graph/README.md) has them, `https` for exact network grants and
`operations` for what the app’s pages can do, as MCP tools. What an app’s turn sends to one, or to a
service, waits for the person, and so does the answer, until they choose otherwise for the app under **Approvals**.
Mark one that deletes or overwrites `destructiveHint: true`: it then asks until the person allows that one tool.
Begin each description with one plain sentence: the person reads it there. `approvals` is what you suggest asks them,
by operation or service, and they can take it with one press.
A maker lock (`"editable": false`) allows only newer versions from the original source. It is set as the app is
installed, and refused in a change saved to an app.
Read the app token from the URL fragment and send `Authorization: Bearer <token>` only to the
app’s own origin. `/.webapps/app.js` does that itself. The texts above have each request.
A device that keeps the app also opens it while the computer is away. Its address then has no token and nothing
answers its requests, so show what the page can without them.

| Need | Interface |
| --- | --- |
| Save data, use declared addresses, and send messages between the app’s pages on any devices | [app.ts](../../ui/app.ts) via `/.webapps/app.js`, in one import |
| Let a phone steer a screen, or several devices take part together | Names, in the same module. A page sends on a name the app makes up, such as `screen.4821.steer`, and every page that listens to it gets that. `here` and `who` say which pages are in a namespace, such as `screen.4821`, and `invite` gives a link into it, with a QR code. On the person’s own computer, a device must be paired and given the app, unless the person lets devices in to the app as they scan. The app does nothing different either way, and can’t ask for it. The link changes every few minutes then, so draw each one. At a public address anyone with the link can open it. Knowing a name lets nobody in. |
| Show the app on several screens, each with what its person chooses | `openScreens` from [screens.ts](../../ui/screens.ts) via `/.webapps/screens.js`, with a sheet of its own for choosing and joining. The app draws at the places it is told, or gives an element for each view, such as a frame with a page of its own, and the module puts it in place. |
| Split a page between several views, as the shell splits its window | `openSplit` from [split.ts](../../ui/split.ts) via `/.webapps/split.js`. `openScreens` lays its scenes out with it. An app that also runs outside ytre can carry copies of both files: `screens.js` there is one screen by itself, and in ytre uses ytre’s own. |
| Draw any text as a QR code | `qrImage(text)` from [qr.ts](../../ui/qr.ts) via `/.webapps/qr.js` |
| Persist a document | `/shell/apps/<id>/state`. Save with the current ETag and handle conflicts, and a refusal when the computer’s disk is nearly full. |
| Work with files | `/shell/folders/<app>/<folder>`. Of two writes to one file, the last stays. |
| Use a declared GET or POST address | `/shell/apps/<id>/https/<name>` |
| Offer an existing control to Assistant | [registerActions](../../ui/actions.ts) on the local app page |
| Delegate a task and follow it | `/shell/work` and `/shell/turns`. ytre selects the runtime. |
| Use a service in a task | Register its MCP server or web API at `/shell/connections`, or use a connector the person shares with the app. |
| Separate connector sessions | `/shell/apps/<id>/resources` and [named resources](../../ui/resources.ts) via `/.webapps/resources.js`, on the computer itself |
| Serve and call the app’s operations, and follow its state | `serve`, `call`, `list` and `follow` from [operations](../../internal/operations/README.md) via `/.webapps/operations.js` |

Use **Edit → Share** to export a `.webapp` ZIP with the manifest at its root. It is at most
128 MB, and unpacked at most 512 MB, 10,000 files and folders and 32 names to a path.
A site can publish a [catalogue](../../internal/shell/catalogue.go) at `/.well-known/webapps.json`.
Include each package’s SHA-256. Users can paste the site address into **Add a web app**.

An app can have [installers](../../installers/README.md) of its own for macOS, Windows and Linux, which
`APP=./counter installers/build.sh` makes. Each installs ytre, or updates the one that is there, and adds the app to it.
