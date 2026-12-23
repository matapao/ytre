# ui

The shell's page, and the files an app's page may load from it. TypeScript here is compiled to [internal/shell/page/js](../internal/shell/page/js), which is committed and served from the program. Nothing there is edited by hand.

The pages are in [internal/shell/page](../internal/shell/page): `index.html` is the shell's, `setup.html` sets a computer up, `kept.html` is a device's home while the computer is away, and `license.html`, with [license.ts](license.ts), says what the license covers. They share `shell.css`. `manifest.json` is for installing the page or adding it to a home screen, and `shell.ts` links it. A device's home in an Apple browser gets one that lets the page on the home screen in ([homescreen.go](../internal/shell/homescreen.go)). `notices.txt` has the licenses of the parts others made, and [notices.py](../installers/notices.py) writes it. [page.go](../internal/shell/page.go) serves them with the distribution's name, program and addresses in place of `@NAME@`, `@PROGRAM@`, `@SITE@`, `@PRIVACY@` and `@TERMS@`.

- [shell.ts](shell.ts) puts the page together, and [layout.ts](layout.ts) reads and writes what it shows as its address.
- [stage.ts](stage.ts) shows the open apps, one alone or several side by side. [home.ts](home.ts) has the tiles, and the frame every app opens in. [tour.ts](tour.ts) says what is where the first time.
- [overview.ts](overview.ts) is the first page of the settings. [parts.ts](parts.ts) has the switches for Creator and the agent runtimes, [remote.ts](remote.ts) other devices and AI chats, [connectors.ts](connectors.ts) the connectors, and [activity.ts](activity.ts) what has happened.
- [catalogue.ts](catalogue.ts) adds a web app, and sends one as a file. In Creator, [creator.ts](creator.ts) is the first page, [editor.ts](editor.ts) has an app's preview, conversation and versions, and [source.ts](source.ts) its files. [storage.ts](storage.ts) keeps an app in a folder too.
- [chat.ts](chat.ts) is a conversation with an agent runtime, Assistant's or an app's in Creator. [progress.ts](progress.ts) shows what a turn does, [reply.ts](reply.ts) formats what it says, and [permissions.ts](permissions.ts) and [questions.ts](questions.ts) show what it asks. [assistant.ts](assistant.ts) is what Assistant may do in the window, and [work.ts](work.ts) its conversation with an open app, through the actions the app registered.
- [cards.ts](cards.ts) shows what waits for the person, with the request as it will be sent: in the conversation whose turn waits for it, or else under **Activity**.
- [sources.ts](sources.ts) has the person's sources to pick from and add, for New and Settings.
- [view.ts](view.ts) draws a View from its content, and [webviews.ts](webviews.ts) checks, makes, saves and shares it. An app made from a View gets a copy of `view.ts`, which has its own few words.
- [setup-page.ts](setup-page.ts) sets up a computer that runs nothing else, from a phone on its hotspot, and [network.ts](network.ts) does it on the computer's own screen and in the settings. [seal.ts](seal.ts) seals what the page sends with [ciphers.ts](ciphers.ts), because a page at a plain address is denied the browser's own cryptography. [setup.ts](setup.ts) is the form both show.
- [mlkem.ts](mlkem.ts) is ML-KEM-768, the browser's own where it has one. What the setup page sends, a page's call and a phone's connection through the hub use it beside P-256, never alone. It is compiled to [internal/channel](../internal/channel) too.
- [qr.ts](qr.ts) draws every QR code on the page, so a link's key stays there. [scan.ts](scan.ts) reads one that it drew, from a camera's picture. Both are compiled to [internal/pagehost](../internal/pagehost) too, for a device's first page.
- [diff.ts](diff.ts) compares a file's text before and after a version, line by line, for [editor.ts](editor.ts). The shell sends the texts and compares nothing.
- [holding.ts](holding.ts) is what a device's home keeps open: the page of each app the device may serve, opened the way [stage.ts](stage.ts) opens an app there.
- [keep.ts](keep.ts) keeps on a device the apps the person chose for it, each stored by [keeping.ts](keeping.ts) at its own address. While the computer is away, [keep-worker.ts](keep-worker.ts) answers with the files, and [kept.ts](kept.ts) is the device's home.
- [steer.ts](steer.ts) lets phones steer a public home, and [pair.ts](pair.ts) lets each of them in.
- [browser.ts](browser.ts) signs in another browser on the computer. [install.ts](install.ts) installs the launcher's window as an app of its own.
- [dom.ts](dom.ts) makes elements, times and lists, [menu.ts](menu.ts) menus, and [icons.ts](icons.ts) the icons. Every frame that shows an app's page is put in through `dom.ts`, which gives it the page once the frame is laid out in its place. Chrome may otherwise leave the frame empty when that page goes on to another at once.
- [words.ts](words.ts) has the interface's own words in English and Bokmål. Any Norwegian browser gets Bokmål. Pages the server writes itself, such as pairing, have theirs beside their code, in the same languages. The shell explains a refusal in English. For one that a person meets in ordinary use, the request gives [api.ts](api.ts) the page's words instead.
- [actions.ts](actions.ts), [operations.ts](operations.ts), [resources.ts](resources.ts), [rooms.ts](rooms.ts) with [qr.ts](qr.ts) and [wires.ts](wires.ts) are for apps, on their own origins. The shell's token and API never get there.

**Promises.** Text from an app, a service or a model is set as text, never as HTML. A decision on a call names it and the digest the person saw, and one on a device or an AI chat its code and revision. An answer to an agent runtime names the request alone. The answer to a call or an agent runtime is taken only once the request has been in its place for half a second. On a request, a character that shows nothing or turns the text around it is shown by its number, unless it is the style of an emoji, joins two of them, or is a joiner beside a character of the scripts from Arabic to Sinhala, which are written with it. An app's page hands over only the actions its maker registered. An app whose code changed loads again by itself only where the person hasn't used it since it loaded, or chose **Live preview**. A window that was open while the shell was updated says so once the list of apps names another build of the page, and loads it only when the person asks. What the page reads again and again, such as the list of apps and what waits, it gives up after at most 30 seconds without the whole answer and asks for anew. A subject or a room from `resources.js` whose connection ended for good gets a new one the next time the app opens it.

**Runs on** Safari 15.5, Chrome 105, Firefox 121, Samsung Internet 20 and later. [floor.mjs](tests/floor.mjs) has a list of names that came after them and refuses those in every served file. A later member of an older type, such as `URLSearchParams.size`, it finds by the type, in the sources here only. What is on neither list goes unnoticed. [menu.ts](menu.ts) stands in for popovers where a browser has none.

**Relies on** the shell for every check. The page shows and asks, and decides nothing about access.

**Doesn't**

- keep the person's token out of the browser's storage. It is in the tab's session storage, and another tab of the page is given it when it asks. An app's page has an origin of its own and can't ask;
- keep a conversation once its tab closes. The last one about an app in Creator comes back for as long as the shell has it;
- say everything in the person's language: what the shell refuses outside ordinary use is in English;
- list what was allowed always, or take it back.

**Proved by** [tests](tests). [interface.mjs](tests/interface.mjs) runs the page in headless Chrome, with answers made up by the test: the home, the settings, conversations, approvals, adding and deleting apps, Views, an app's actions, a device's home, also while the computer is away, and setting up a computer. It fails when a frame that shows gets its page before it is laid out. Without Chrome that is skipped, except in CI, where it steers a screen too. The other tests run the compiled files in Node: the layout, operations, resources, rooms, sealed rooms, wires, steering a screen, pairing, installing the window, how a page signs in, the page's own cryptography, QR codes, reading one from drawn pictures of a screen, comparing a version's files, what a device's home keeps open, what a device keeps, which characters are shown by number and the names the oldest browsers have. None runs in Safari, Firefox or Samsung Internet.

```sh
pnpm install --frozen-lockfile --ignore-scripts && pnpm run check && pnpm run build && pnpm test
```
