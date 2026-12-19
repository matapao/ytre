# ytre: principles

The rules ytre follows, **Y**. The idea, the shared rules (S), the boundary between indre and ytre (L), the rules for the docs (D), indre's own (I) and the terms are in indre's principles. ytre follows them at the version it is built against, which Go has on this computer:

```sh
less "$(go list -m -f '{{.Dir}}' github.com/matapao/indre)/principles/README.md"
```

## The idea, in ytre

indre gives names, and carries out what is decided about them. ytre decides, and shows the person what it decided. It is the shell for web apps in the browser.

- **An app is a folder of static files.** The browser runs it, on an origin of its own. It keeps its data on the person's computer, needs no server of its own and opens without the internet (Y1, Y2).
- **An app reaches only what it was granted.** Its own connections are its own. A connector the person shares with it is still the person's (Y2).
- **What goes out on the person's authority waits for the person.** The call is held, shown as it will be sent, and sent only when the person approves it. The answer is held the same way when it needs a look (Y3, Y4).
- **Every action has one name, whoever calls it.** A person at a button, an app, a program and an agent runtime call the same name, with the same contract and the same rules (Y7).
- **MCP is one way to use the names, and needs no AI.** Any system that speaks it gets the view it was granted (Y8).
- **ytre coordinates agent runtimes and runs no agents.** An agent runtime, such as Claude Code or Codex, does the work. ytre sets it up, gives each turn its tools, holds its calls and records what came of it. Everything essential works without one (Y9, Y10, Y11).
- **Other devices join the person's world.** A phone or another computer pairs with this one, and reaches the apps the person chose, over Wi-Fi or through a hub (Y4, Y5).
- **A distribution is ytre under another name.** It is data: names, addresses, icons and words. The code is the same (Y17).

## Rules

**Y1. The browser runs apps and owns the screen; the shell decides.**
- *Where:*
  - An app is a folder of static files in HTML, CSS and JavaScript or TypeScript, run in the browser. WebAssembly isn't part of the app model.
  - The shell holds connectors and rules, coordinates agent runtimes, and uses indre for the rest.

**Y2. Each app is its own origin, with only what it was granted.**
- *Where:* an origin and token per app; its own connections and the connectors the person lets it use; its rules apply only to its own tools.

**Y3. Every page is a stranger, and whatever acts for someone is a possible confused deputy.**
- *How:* check every browser request, even a local one. Text from apps, services and files can carry instructions, so writes and sends made on the person's authority wait for the person.

**Y4. Confirmation happens where the person already looks.**
- *Where:* devices and AI chats approved on the computer with a code; outbox and inbox cards in the app that made the call.

**Y5. Treat a secure context as a requirement.**
- *How:*
  - Every road, Wi-Fi included, uses HTTPS under the world's own root (I25).
  - Serve each app from the shell's own address, so a page talks to the address it came from. Pages that cross to another are served over HTTPS.

**Y6. Prefer data over code; sandbox code from elsewhere.**
- *Where:* apps' sandboxed folders for content they host but don't trust; an app, whoever writes it, runs on its own origin with only its grants (Y2).

**Y7. One action registry, whoever calls.**
- *How:* each action is a name with its contract (I3, I21), a plain description and a read-only flag. A person at a button and any system, such as a program or an agent runtime, call the same name, so the person sees every call made on their authority.

**Y8. MCP is a door onto the names, and ytre chooses the view.**
- *How:*
  - MCP needs no AI. A script, a program or another shell uses the names through it the way an agent runtime does (Y11).
  - A view per grantee: each MCP client sees only the names granted to it, whatever the client is.
  - Prefix combined tool names and keep their order fixed.
  - indre serves the view (I14) and forwards cancellation, progress and `input_required`.
- *Where:* app turns get only the shell's MCP server; AI chats may change only the apps they're allowed, never use one or read its data.

**Y9. Whatever acts on someone's behalf gets a narrow view, a budget and a record.**
- *How:*
  - A hop limit on nested calls (I28) and a deadline on every call (S10), for graphs, apps and turns alike.
  - A turn also gets a token budget and one working folder. Its prompt, settings, start-up report, tools, calls and outcome are recorded, drawing on the hook's record (I12).

**Y10. Keep the providers' own tools, mediated rather than removed, and request every setting explicitly.**
- *Two modes per app,* declared in `app.json` and shown before installation:
  - **Default: provider tools, mediated.**
    - Built-in tools stay on, with the app's folder as the working directory.
    - Writes are confined to that folder by the provider's own sandbox where it has one, and network access stays off.
    - Permission questions go to the shell, which pre-approves none of the built-in tools.
    - The person's project-level and folder-level settings for the agent runtime are excluded. The app's folder is writable, so a turn could otherwise grant itself rules.
    - Only the shell's MCP server is loaded.
  - **Strict: the shell's tools only, as far as each provider allows,** for apps whose connectors carry sensitive accounts.
    - Where a provider can remove its built-in tools, they are removed.
    - Where it can't, the closest it offers applies (read-only), and the mode says it is weaker for that provider.
    - A strict turn that fails for lack of a provider tool fails visibly, and the person is asked once whether to switch that app to the default mode. Never widen automatically.
- *In both modes:*
  - Every setting is requested explicitly on every turn, including those a provider's default happens to match.
  - A turn proceeds only if what the agent runtime reports at start-up matches what was asked: its tools, MCP servers, permission mode and version (S2). The report goes into the turn's record (Y9).
  - What isn't covered is said plainly. ytre promises no OS sandbox. Provider tools run as the person's OS user. Reads outside the app's folder are confined only where the provider confines them. Anything the person's own settings for the agent runtime pre-approve also applies.
  - Each provider's exact settings are described with the part that runs it.

**Y11. Nothing essential depends on a model.** Every action can be called from the interface with no model involved.

**Y12. Keys are entered in Settings, never in a chat.** Secrets are never shown, logged or placed in a request the person approves, and they live in indre's key store (I8).

**Y13. Content addresses make integrity checkable.**
- *Where:* locked apps by SHA-256 per file; storage by content hash; catalogue packages checked against their hashes.

**Y14. Easy to install, and trusted the way its data is.**
- *How:*
  - One binary per OS. Installers for macOS, Windows and Linux. Opening a `.webapp` file or a link in the distribution's own scheme.
  - Every release is signed for each platform it ships on, and carries build provenance.
  - An update applies only after its signature and provenance check out.
  - A person can verify a download themselves.

**Y15. Plain words in English and Bokmål,** for anyone of any trade (S6).

**Y16. Anyone can define their own graphs, with no more reach than their author.**
- *How:*
  - A graph may call only names its author may call. A graph published to others offers them only what was granted for it (Y2, Y8).
  - A graph is an action like any other: named, described and shown to the person (Y7). Its writes and sends wait for the person, as any call's do (Y3).
  - A graph defined on someone's behalf is proposed to them before it is published.

**Y17. A distribution is data and its own face on ytre's names, never a patch to ytre.** A distribution gives a build of ytre its name, domains, signing identity, update channel, styling, words and the arrangement of its views. Anyone can make another, under another name or domain.
- *How:*
  - A distribution's identity is data kept in one place: its name, the names of its downloads, its domains, bundle, installer and signing identities, install and data folders, link scheme, update address, styling, words, and which views appear where. Two distributions on one machine install side by side, because none of these are shared.
  - A build with no distribution takes ytre's own plain names.
  - Its interface is ytre's own, restyled and rearranged, or one it builds on ytre's names. Either way it reaches only what it is granted (S11, Y7).
  - What an approval or a pairing code says, and that it is shown, come from ytre. A distribution styles and places them, and can't change what they say or skip them (Y3, Y4).
  - Each distribution signs and ships its own builds, and its updates are checked against its own identity (Y14).
  - The distribution's own site, the pages it serves for people's devices, and indre's network each have a domain of their own. Pages for people's devices sit under a name listed as a public suffix, so no two of them, and none of them and the distribution's site, are the same site (Y2).
  - Published names, such as file formats and wire names, belong to neither ytre nor any distribution, and keep their spelling (S4, I4). Every distribution opens a `.webapp` file.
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
| Android's architecture; VSCodium; the Public Suffix List | Y17 |
