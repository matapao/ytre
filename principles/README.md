# ytre: design principles

What ytre is meant to be and do as the policy and the face on top of [indre](https://github.com/matapao/indre), and why each rule holds. The idea, the shared principles (S), the boundary between the two (L), the principles for the docs (D), indre's own (I) and the glossary are in [indre's principles](https://github.com/matapao/indre/blob/main/principles/README.md). ytre follows them at the version it is built against, which Go has on this computer:

```sh
less "$(go list -m -f '{{.Dir}}' github.com/matapao/indre)/principles/README.md"
```

Each principle has three parts: **rule**, **why** (the earlier idea, today's form of it, and what was learned) and **where** it applies.

## ytre principles (policy and face)

**Y1. The browser runs apps and owns the screen; the shell decides.**
- *Why:*
  - Microkernels separate running code from deciding what's allowed.
  - X11 and Plan 9's `rio`: whatever owns the screen is the server.
  - JupyterLite moved execution into the browser.
- *Where:*
  - An app is a folder of static files in HTML, CSS and JavaScript or TypeScript, run in the browser. WebAssembly isn't part of the app model.
  - The shell holds connectors and rules, coordinates agent runtimes, and uses indre for the rest.

**Y2. Each app is its own origin, with only what it was granted.**
- *Why:* the browser origin as namespace; capabilities.
- *Where:* an origin and token per app; its own connections and the connectors the person lets it use; its rules apply only to its own tools.

**Y3. Every page is a stranger, and whatever acts for someone is a possible confused deputy.**
- *Why:* the browser's founding security rule. The confused deputy (Hardy, 1988) was a program; phishing is the same problem in a person's inbox, and prompt injection in a model's context.
- *How:* check every browser request, even a local one. Text from apps, services and files can carry instructions, so writes and sends made on the person's authority wait for the person.

**Y4. Confirmation happens where the person already looks.**
- *Why:* Bluetooth numeric comparison; `factotum` prompts; MCP's person-in-the-loop.
- *Where:* devices and AI chats approved on the computer with a code; outbox and inbox cards in the app that made the call.

**Y5. Treat a secure context as a requirement.**
- *Why:* browsers keep adding HTTPS-only features. MDN lists these among them, all of which matter here:
  - Screen Wake Lock (phones held as input devices)
  - device orientation and motion (tilt)
  - Web Crypto
  - WebTransport
  - service workers (offline)
  - the Gamepad API (enforced in Firefox)
- *How:*
  - Every road, Wi-Fi included, uses HTTPS under the world's own root (I25).
  - Serve each app from the shell's own address. Chrome's Local Network Access checks apply only when a request crosses into a more private address space (a public page reaching the local network or loopback), so a page talking to the address it came from never prompts. Pages that do cross must be served over HTTPS.

**Y6. Prefer data over code; sandbox code from elsewhere.**
- *Why:* the principle of least power; REST's code-on-demand is optional for good reason.
- *Where:* apps' sandboxed folders for content they host but don't trust; an app, whoever writes it, runs on its own origin with only its grants (Y2).

**Y7. One action registry, whoever calls.**
- *Why:*
  - acme let humans and programs edit the same windows.
  - REST hypermedia described the next step to any client; WebMCP brings the same idea into browsers.
- *How:* each action is a name with its contract (I3, I21), a plain description and a read-only flag. A person at a button and any system, such as a program or an agent runtime, call the same name, so the person sees every call made on their authority.

**Y8. MCP is a door onto the names, and ytre chooses the view.**
- *How:*
  - MCP needs no AI. A script, a program or another shell uses the names through it the way an agent runtime does (Y11).
  - A view per grantee: each MCP client sees only the names granted to it, whatever the client is.
  - Prefix combined tool names and keep their order fixed.
  - indre serves the view (I14) and forwards cancellation, progress and `input_required`.
- *Where:* app turns get only the shell's MCP server; AI chats may change only the apps they're allowed, never use one or read its data.

**Y9. Whatever acts on someone's behalf gets a narrow view, a budget and a record.**
- *Why:* when calls are composed on someone's behalf, nobody sees the whole chain the way one sees a pipe.
- *How:*
  - A hop limit on nested calls (I28) and a deadline on every call (S10), for graphs, apps and turns alike.
  - A turn also gets a token budget and one working folder. Its prompt, settings, start-up report, tools, calls and outcome are recorded, drawing on the hook's record (I12).

**Y10. Keep the providers' own tools, mediated rather than removed, and request every setting explicitly.**
- *Why:*
  - Claude Code and Codex are built around their own tools, so removing them by default breaks the product. That's "don't break userspace," applied to userspace you don't own.
  - Saltzer and Schroeder's protection principles give the method:
    - **Psychological acceptability:** protection that breaks the work gets switched off.
    - **Complete mediation**.
    - **Least privilege**.
    - **Fail-safe defaults**.
  - A harness is driven like a device: its settings are stated, not inherited. A product's defaults are its own choice and change with its releases. Codex's non-interactive mode, for one, defaults to a read-only sandbox.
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
  - Each provider's exact settings are described with the part that runs it ([where the docs live](https://github.com/matapao/indre/blob/main/principles/README.md#where-the-docs-live)).

**Y11. Nothing essential depends on a model.**
- *Why:* the web's progressive enhancement.
- *How:* every action can be called from the interface with no model involved. Models add speed and automation when the internet is there.

**Y12. Keys are entered in Settings, never in a chat.** Secrets are never shown, logged or placed in a request the person approves, and they live in indre's key store (I8).
- *Why:* `factotum`.

**Y13. Content addresses make integrity checkable.**
- *Why:* Venti; git.
- *Where:* locked apps by SHA-256 per file; storage by content hash; catalogue packages checked against their hashes.

**Y14. Easy to install is what spreads, and the software is trusted the way its data is.**
- *Why:*
  - "Worse is better"; Plan 9 lost on adoption, not quality.
  - Thompson's "Reflections on Trusting Trust": what runs is only as trustworthy as the chain that built it. Today that chain is shown with signed releases and build provenance.
  - A daemon that listens on the network and updates itself is a supply-chain target.
- *How:*
  - One binary per OS. Installers for macOS, Windows and Linux. Opening a `.webapp` file or a link in the distribution's own scheme.
  - Every release is signed for each platform it ships on, and carries build provenance.
  - An update applies only after its signature and provenance check out.
  - A person can verify a download themselves.

**Y15. Plain words in three languages,** for anyone of any trade (S6).

**Y16. Anyone can define their own graphs, with no more reach than their author.**
- *Why:* capabilities: delegation only narrows (I9). A graph that could reach what its author can't would be a confused deputy (Y3).
- *How:*
  - A graph may call only names its author may call. A graph published to others offers them only what was granted for it (Y2, Y8).
  - A graph is an action like any other: named, described and shown to the person (Y7). Its writes and sends wait for the person, as any call's do (Y3).
  - A graph defined on someone's behalf is proposed to them before it is published.

**Y17. A distribution is data and its own face on ytre's names, never a patch to ytre.** A distribution gives a build of ytre its name, domains, signing identity, update channel, styling, words and the arrangement of its views. Anyone can make another, under another name or domain.
- *Why:*
  - X11 kept the display server apart from window managers and desktops, so one server carried many looks. Linux distributions build one kernel into many systems.
  - Several browsers are built from Chromium, each with its own interface. VS Code keeps its name, data folder and web addresses in one product file, which is the main thing VSCodium replaces to ship its own build. Design tokens and CSS custom properties carry a look as data.
  - Google started Project Treble (2017) to separate vendor code from the Android framework, because vendors' changes to the framework slowed every update.
  - GitHub moved its users' pages from github.com to github.io in 2013 and listed github.io as a public suffix, so a user's page shares no cookies with GitHub's own site or with other users' pages.
- *Learning:* a distribution that changes only data, or builds its own face on public names, takes every release of ytre as it comes. One that patches ytre's code becomes a fork and falls behind.
- *How:*
  - A distribution's identity is data kept in one place: its name, the names of its downloads, its domains, bundle, installer and signing identities, install and data folders, link scheme, update address, styling, words, and which views appear where. Two distributions on one machine install side by side, because none of these are shared.
  - A build with no distribution takes ytre's own plain names.
  - Its interface is ytre's own, restyled and rearranged, or one it builds on ytre's names. Either way it reaches only what it is granted (S11, Y7).
  - What an approval or a pairing code says, and that it is shown, come from ytre. A distribution styles and places them, and can't change what they say or skip them (Y3, Y4).
  - Each distribution signs and ships its own builds, and its updates are checked against its own identity (Y14).
  - The distribution's own site, the pages it serves for people's devices, and indre's network each have a domain of their own. Pages for people's devices sit under a name listed as a public suffix, so no two of them, and none of them and the distribution's site, are the same site (Y2).
  - Published names, such as file formats and wire names, belong to neither ytre nor any distribution, and keep their spelling (S4, I4). Every distribution opens a `.webapp` file.
- *Where:* webapps.sh is the first distribution. Its identity and its description sit together in ytre ([where the docs live](https://github.com/matapao/indre/blob/main/principles/README.md#where-the-docs-live)).
