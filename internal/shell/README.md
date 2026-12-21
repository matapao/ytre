# shell

The program a person runs: it serves their apps, keeps what each was granted, and shows them what waits for a decision. It puts the other parts together, and `serve` in [serve.go](serve.go) starts them.

The shell listens on the computer. Its own page has the person's token. Each app has an origin under `localhost`, and a token that works from that origin, for that app alone.

| What | Files |
|---|---|
| Origins, tokens, the page and what it may ask | [origins.go](origins.go), [shell.go](shell.go), [state.go](state.go), [files.go](files.go), [https.go](https.go), [request.go](request.go), [page.go](page.go), [name.go](name.go), [eventstream.go](eventstream.go) |
| Starting, opening it for a launcher, and pairing a browser on the computer | [launch.go](launch.go), [openpage.go](openpage.go), [window.go](window.go), [browser.go](browser.go), [rest.go](rest.go), [adopt.go](adopt.go), [profile_unix.go](profile_unix.go), [profile_windows.go](profile_windows.go), [console_windows.go](console_windows.go), [console_other.go](console_other.go), [packaged_windows.go](packaged_windows.go), [packaged_other.go](packaged_other.go) |
| Adding, replacing and deleting apps, and what each may reach | [catalogue.go](catalogue.go), [offered.go](offered.go), [install.go](install.go), [swap.go](swap.go), [reset.go](reset.go), [reach.go](reach.go), [network_review.go](network_review.go) |
| Versions, locks, edits, copies and backups | [revisions.go](revisions.go), [versions.go](versions.go), [convert.go](convert.go), [seal.go](seal.go), [making.go](making.go), [source.go](source.go), [storage.go](storage.go), [exports.go](exports.go), [backup_restore.go](backup_restore.go) |
| Turns, their tools, sessions and questions | [turns.go](turns.go), [turntools.go](turntools.go), [turnops.go](turnops.go), [local_edits.go](local_edits.go), [session.go](session.go), [questions.go](questions.go), [work.go](work.go), [parts.go](parts.go) |
| The MCP server's endpoints, and what an app's page and an AI chat may use | [mcp.go](mcp.go), [apptools.go](apptools.go), [assistants.go](assistants.go), [authserver.go](authserver.go), [signinpage.go](signinpage.go) |
| Connectors, sign-in and grants | [connectors.go](connectors.go), [sources.go](sources.go), [registry.go](registry.go), [oauth.go](oauth.go), [resources.go](resources.go), [wires.go](wires.go), [wire_access.go](wire_access.go), [revocations.go](revocations.go) |
| Other devices | [remote.go](remote.go), [direct.go](direct.go), [directroot.go](directroot.go), [seat.go](seat.go), [relay.go](relay.go), [channel.go](channel.go), [control.go](control.go), [wrap.go](wrap.go), [enroll.go](enroll.go), [ownroot.go](ownroot.go) |
| A computer that runs nothing else, such as a Raspberry Pi: its setup page, its place, clock and language, and the device that manages it | [setup.go](setup.go), [place.go](place.go), [managing.go](managing.go) |
| Views, and layouts saved as tiles | [webviews.go](webviews.go), [views.go](views.go) |
| Live rooms, operations and public pages | [rooms.go](rooms.go), [operations.go](operations.go), [public.go](public.go) |

**Promises**

- An app reaches its own document, folders, connections, turns and held calls, and nothing of another app's. Access is checked when it is used, and again when it changes.
- The open page, `open.html` in the data folder, is a file only the account can read. Opening it signs one page in as the person, and each use replaces its key. What it opens on, an app or what to add, is written into it for a launcher that proves it holds the token, and holds for one opening. Any other browser on the computer gets a code, and is signed in once the person enters that code in a page that is.
- The shell starts no window, browser or copy of itself. `Open` decides what a launcher starts and opens, and the [launcher](../../installers/launcher/README.md) starts it.
- A shell from the Windows package ends by itself when nobody uses it, so Windows can update it: 5 minutes after its last use, or 24 hours after a page in a browser used it, while no device or AI chat can reach it, nothing waits for the person and its turns can end.
- Each installation is its own. An app replaced from another source starts with no data, versions, grants, rules or devices from the one before.
- An install or an update takes effect whole. One that was cut off is put right at the next start.
- Each install, turn that changed an app and going back is a version: the app's files as a package has them, each kept once by its SHA-256, named by the SHA-256 of a manifest of their paths, sums and sizes. An app keeps every version until it is deleted or replaced from another source, and then its files go too, but those another app's versions have. A history from an earlier release becomes versions the first time it is read, and is left as it was.
- A locked app is served only while every file has the SHA-256 it was locked with. A lock set by the maker is lifted by nothing but a newer version from the same source. Locks don't depend on the shell's keys.
- A save names the version it replaces, and is refused if there is a newer one.
- The shell serves one MCP server. Its endpoints hand each caller to the same handler: `/mcp` on the computer, with a turn's token, which its driver sends as a bearer token, or a local credential; and the AI chats' address. A caller lists only what it was granted, and a session serves only the caller that opened it. On the computer there is no OAuth metadata.
- An app's turn is granted the tools, functions and declared operations the app gave it, while it runs. A call to an operation goes to a page of the app that serves it. One to an operation that changes something waits for the person unless the app declares it as neither deleting or overwriting nor reaching outside, and one to an operation that only reads waits when it is declared as reaching outside. At most 24 turns run at once, 6 of them one app's, and one lasts at most 3 hours. A turn starts in no folder that holds, or is in one that holds, a Git repository (`.git`, or the `HEAD` of a bare one) or a driver's own settings. An app installed from a folder leaves out what a name that starts with a dot holds, as one from a package does.
- Creator, a turn and an AI chat put an app in place through the same checks. Network access they add is shown to the person first.
- The person reviews each action an app registered, for the one app they chose. That conversation is kept apart from Home, Creator, other apps, devices and AI chats. An action can't approve a call or call a tool.
- An AI chat may create and change the apps it was given, and read their code and versions. It never uses one, reads its data or sees an approval. The name its MCP client gives itself is kept to show the person, and nothing decides by it or by a label. No Go code reads a user agent.
- A key entered in Settings, or copied from an agent runtime's own setup, is written and used and never shown again.
- Assistant and Creator read a source the person added, at its address and under it, without asking, and the read is logged. What is sent to it as a question waits for the person. A source holds no key, and a redirect isn't followed.
- A shell enrolls at a hub with its public key alone.
- A View is content alone, checked before it is shown and before it is saved. The page draws it without scripts, network access or links, and it never holds a key or an address with a query.
- A device reaches the apps the person chose, after the person approved it: with the code it shows, or as they made its code, for a device with no one at it, under the name they gave it then. A device not approved within 10 minutes goes, a code to pair one lasts 5 minutes, and a device is one for 30 days from when it paired. A device that opens the link it paired with again is sent to its home. A browser paired on the computer is remembered for 90 days. Its pages serve the apps its grant names and no others, and its home keeps those apps' pages open: it asks every 10 seconds which of them serve, and opens one that doesn't again, 30 seconds or more after it last opened it. A guest sees one View and no app.
- A computer is managed from a device only when it runs the shell and nothing else. The first device that shows it has the computer's password may then add and delete apps, answer what waits, pair devices and AI chats, and change the settings. It starts no turn or program, and adds no connector. No code or link gives a device this.
- What the setup page sends is sealed to a key the shell makes as it starts. The computer's password is mixed into the key and never sent, and five wrong ones in a minute are the most that are answered.
- A device or page that stops reading loses its connection: after 30 seconds for what the shell says of other devices, and 10 minutes for a turn or any other reply through the hub. [rooms](../rooms/README.md) has its own limit.
- Without a hub, everything here works on the computer and on its own network.
- A new profile has apps and **Add a web app**, and nothing else is on.

**Relies on** the [graph](../graph/README.md) and [gates](../gates/README.md) for calls, [drivers](../drivers/README.md) for turns, [rooms](../rooms/README.md), [stream](../stream/README.md), [operations](../operations/README.md), [resources](../resources/README.md), [channel](../channel/README.md), [pagehost](../pagehost/README.md) for a device's first page, [hubconfig](../hubconfig/README.md) for what it may say at a hub, [web](../web/README.md) for what it tells a browser and checks of what it sends, [network](../network/README.md) and [identity](../identity/README.md), and on indre for every connection, name and certificate. The browser keeps one origin from another. The computer's account keeps the data folder from other people.

**Doesn't**

- keep out someone who poses as a computer while it is set up. Its setup page has a plain address, because no device trusts the computer's certificate yet;
- protect against programs that run as the person, or against the person's own browser extensions;
- encrypt the data folder, so connector keys are in files only the account can read;
- hold a call a page makes to an address it was granted. The address is approved as the app is installed, and the calls are not in the record;
- keep a lasting record of turns.

**Proved by** the tests in this folder. `mcp_test.go` tries the MCP server's endpoints and a turn's operations, `origins_test.go` and `tenancy_test.go` try the isolation between apps, `guards_test.go` what an app may set on its connections, its sign-in addresses and its icon, `install_test.go`, `reset_test.go` and `delete_test.go` replace and remove apps, `install_test.go` also tries the turns' limits and the folder Creator's turns start in, `work_test.go` the folders an app's turns start in, `versions_test.go` keeps, converts and compares their versions, `remediation_test.go` opens the open page, `window_test.go` opens it for a launcher and starts the shell, `browser_test.go` pairs a browser, `remote_test.go`, `seat_test.go`, `holding_test.go` and `wrap_test.go` are the devices, with the page's side of a device's home in `ui/tests/holding.mjs`, `adopt_test.go` ends a packaged shell nobody uses, `setup_test.go` sets a computer up and manages it, `hub_permissions_test.go` runs against a NATS server, and [kinds_test.go](../../kinds_test.go) at the root finds no user agent read and no driver named here.
