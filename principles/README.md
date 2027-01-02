# ytre: principles

The rules ytre follows, **Y**. The idea, the shared rules (S), the boundary between indre and ytre (L), the rules for the docs (D), those for names, authority, connections and calls (I) and the terms are in indre's principles. ytre follows them at the version it is built against, which Go has on this computer:

```sh
less "$(go list -m -f '{{.Dir}}' github.com/matapao/indre)/principles/README.md"
```

## The idea, in ytre

ytre is the shell for web apps in the browser. It decides who gets which names, enforces it and shows the person what it decided. indre carries the connections.

- **An app is a folder of static files.** The browser runs it, on an origin of its own. It keeps its data on the person's computer, needs no server of its own and opens without the internet (Y1, Y2).
- **An app reaches only what it was granted.** Its own connections are its own. A connector the person shares with it is still the person's (Y2).
- **What goes out on the person's authority waits for the person.** The call is held, shown as it will be sent, and sent only when the person approves it. The answer is held the same way when it needs a look (Y3, Y4).
- **What an app can do has one name, whoever calls it.** The app declares its operations once. Its pages, on any device, and a turn it starts call the same name, with the same contract (Y7).
- **MCP is one way to use the names, and needs no AI.** Any system that speaks it gets the view it was granted (Y8).
- **ytre coordinates agent runtimes and runs no agents.** An agent runtime, such as Claude Code or Codex, does the work. ytre sets it up, gives each turn its tools, holds its calls to services and records what was decided. Everything essential works without one (Y9, Y10, Y11).
- **Other devices join the person's world.** A phone or another computer pairs with this one, and reaches the apps the person chose, over Wi-Fi or through a hub (Y4, Y5).
- **A distribution is ytre under another name.** It is data: names, addresses and icons. The code is the same (Y17).

## Rules

**Y1. The browser runs apps and owns the screen; the shell decides.**
- *Where:*
  - An app is a folder of static files in HTML, CSS and JavaScript or TypeScript, run in the browser. WebAssembly isn't part of the app model.
  - The shell holds connectors and rules, coordinates agent runtimes, and uses indre for its connections.

**Y2. Each app is its own origin, with only what it was granted.**
- *Where:* an origin and token per app; its own connections and the connectors the person lets it use; its rules apply only to its own tools.

**Y3. Every page is a stranger, and whatever acts for someone is a possible confused deputy.**
- *How:* check every browser request, even a local one. Text from apps, services and files can carry instructions, so writes and sends made on the person's authority wait for the person. I12 says which calls that covers.

**Y4. Confirmation happens where the person already looks.**
- *Where:* devices and AI chats approved on the computer with a code. What waits is shown in the conversation whose turn waits for it, or under **Activity**.

**Y5. Treat a secure context as a requirement.**
- *How:*
  - On the computer, each app is at a `localhost` name, which browsers treat as secure. Everywhere else, apps are served over HTTPS, on Wi-Fi too, but for what follows.
  - A device that scanned an app's own code comes to that app over HTTP on the computer's own networks, so that it has nothing to trust or install first. It gets the app's files and its pages' names alone. All that the names carry is sealed with a key that is in the code and in no request.
  - Through a hub with a page host, a device's browser also encrypts what it sends, for the computer alone.
- *Not covered:* the setup page of a computer that runs nothing else has a plain address, because no device trusts that computer yet. It seals what it sends. Direct access that was set up over HTTP before stays so until the person switches it off. Whoever can change the traffic on the network can change a page that is served over HTTP as it loads, and with it what the page does with that key.

**Y6. Prefer data over code; sandbox code from elsewhere.**
- *Where:* apps' sandboxed folders for content they host but don't trust; an app, whoever writes it, runs on its own origin with only its grants (Y2).

**Y7. One name for each action, whoever calls.**
- *How:* an app's operation and a service's tool are each a name with its contract (I3, I21), a plain description and a word on whether it only reads, changes or deletes. A page, a turn and an MCP client that was granted it call the same name.
- *Not covered:* the shell's own buttons and settings aren't names that others can call.

**Y8. MCP is a door onto the names, and ytre chooses the view.**
- *How:*
  - MCP needs no AI. A script, a program or another shell uses the names through it the way an agent runtime does (Y11).
  - A view per caller: each MCP client sees only the names granted to it, whatever the client is. One on the computer that holds a credential of its own sees the whole graph.
  - An operation has its app's name in front.
- *Where:* an AI chat may change only the apps it's allowed, and never uses one or reads its data, except in a turn, where the person lets that chat take part in turns.

**Y9. Whatever acts on someone's behalf gets a narrow view, limits and a record of what was decided.**
- *How:*
  - A limit on nested calls (I28) and a time limit on every call (S10).
  - A turn gets the tools it was given and one working folder. What was decided about its calls is in the hook's record (I12).
- *Not covered:* a turn has no token budget, and there is no lasting record of what it said and did.

**Y10. Keep the providers' own tools, and say plainly what limits them.**
- *How:*
  - An agent runtime's built-in tools stay on, with the app's folder as the working directory. It reads, edits and writes files there without asking.
  - Codex keeps its writes to that folder and the temporary ones by its own sandbox. On Windows the person's config for it decides.
  - Instructions and settings in the app's folder are left out, because a turn that can write there could otherwise grant itself rules.
  - What a turn does on ytre's own MCP server is ytre's to hold and approve (Y3).
  - In the person's own conversations, Claude Code's permission questions go to the person. In an app's turn nobody answers them, and it refuses.
- *Not covered:*
  - ytre promises no OS sandbox. Provider tools run as the person's OS user, and can read what that user can, as far as the provider allows it.
  - The person's own settings, tools and MCP servers for the agent runtime apply in a turn too.
  - What an agent runtime reports as it starts isn't compared with what was asked.
- Each provider's exact settings are described with the part that runs it.

**Y11. Nothing essential depends on a model.** Apps, their data, sharing and every setting work from the interface with no model involved.

**Y12. Keys are entered in Settings, never in a chat.** Secrets are never shown, logged or placed in a request the person approves, and ytre alone holds them (I8).

**Y13. Content addresses make integrity checkable.**
- *Where:* locked apps by SHA-256 per file; storage by content hash; catalogue packages checked against their hashes.

**Y14. Easy to install, and plain about what is signed.**
- *How:*
  - Installers for macOS, Windows and Linux. Opening a `.webapp` file or a link in the distribution's own scheme.
  - The Mac download can be signed and notarized, and the Microsoft Store signs its package. The description of each distribution says which of its downloads are signed.
- *Not covered:* the Linux installers and the setup programs for Windows aren't signed. ytre looks for no new version and checks no update. The Store updates its own.

**Y15. Plain words in English and Bokmål,** for anyone of any trade (S6).
- *Not covered:* the installers' own texts are in English, and so is what the shell refuses outside ordinary use.

**Y16. Anyone can add tools for an app, with no more reach than the app was granted.**
- *How:*
  - An app's `app.json` can name services and the tools behind them. Calls to them pass the hook as any other (I12), and it can't mark a service as internal.
  - It can't name a program to start, a file on the computer or a value from its environment.
  - What a turn or an AI chat saves to an app adds nothing to what the app reaches, but for an address for its page, which the person is shown first. From an AI chat that is refused too.

**Y17. A distribution is data on ytre's names, never a patch to ytre.** A distribution gives a build of ytre its name, domains, icons and signing identity. Anyone can make another, under another name or domain.
- *How:*
  - A distribution's identity is data kept in one place: its name, the names of its downloads, its domains, bundle and installer identities, install and data folders, link scheme and local address. Two distributions on one machine install side by side, because none of these are shared.
  - A build with no distribution takes ytre's own plain names.
  - The interface, its words and what an approval or a pairing code says are ytre's own, and the same in every distribution but for its name and icons (Y3, Y4).
  - Each distribution signs and ships its own builds (Y14).
  - The distribution's own site, the pages it serves for people's devices, and its hub each have a domain of their own (Y2).
  - Published names, such as file formats and the names of protocols, belong to neither ytre nor any distribution, and keep their spelling (S4, I4). Every distribution opens a `.webapp` file.
- *Where:* webapps.sh is the first distribution. Its identity and its description sit together in `distributions/webapps.sh`.

## References

| Reference | Rules |
|---|---|
| Plan 9: `acme`, `rio`, `exportfs`, `factotum`, Venti | Y1, Y7, Y8, Y12, Y13 |
| X Window System Protocol | Y1, Y17 |
| JupyterLite; "Local-first software" | Y1 |
| The same-origin policy; Secure Contexts; Local Network Access | Y2, Y5 |
| "The Confused Deputy" (Hardy) | Y3 |
| Bluetooth numeric comparison | Y4 |
| "The Rule of Least Power" | Y6 |
| Model Context Protocol; WebMCP | Y4, Y7, Y8 |
| "The Protection of Information in Computer Systems" (Saltzer and Schroeder) | Y9, Y10 |
| Progressive enhancement | Y11 |
| Git objects | Y13 |
| SLSA | Y14 |
| Android's architecture; VSCodium | Y17 |
