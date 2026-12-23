# ui

The shell's page, and the files an app's page may load from it. TypeScript here is compiled to [internal/shell/page/js](../internal/shell/page/js), which is committed and served from the program. Nothing there is edited by hand.

- [shell.ts](shell.ts) puts the page together, and [layout.ts](layout.ts) reads and writes what it shows as its address.
- [cards.ts](cards.ts) shows what waits for the person, with the request as it will be sent: in the conversation whose turn waits for it, or else under **Activity**.
- [sources.ts](sources.ts) has the person's sources to pick from and add, for New and Settings.
- [view.ts](view.ts) draws a View from its content, and [webviews.ts](webviews.ts) checks, makes, saves and shares it. An app made from a View gets a copy of `view.ts`, which has its own few words.
- [setup-page.ts](setup-page.ts) sets up a computer that runs nothing else, from a phone on its hotspot, and [network.ts](network.ts) does it on the computer's own screen and in the settings. [seal.ts](seal.ts) seals what the page sends with [ciphers.ts](ciphers.ts), because a page at a plain address is denied the browser's own cryptography.
- [mlkem.ts](mlkem.ts) is ML-KEM-768, the browser's own where it has one. What the setup page sends, a page's call and a phone's connection through the hub use it beside P-256, never alone.
- [qr.ts](qr.ts) draws every QR code on the page, so a link's key stays there.
- [diff.ts](diff.ts) compares a file's text before and after a version, line by line, for [editor.ts](editor.ts). The shell sends the texts and compares nothing.
- [holding.ts](holding.ts) is what a device's home keeps open: the page of each app the device may serve, opened the way [stage.ts](stage.ts) opens an app there.
- [keep.ts](keep.ts) keeps on a device the apps the person chose for it, each stored by [keeping.ts](keeping.ts) at its own address. While the computer is away, [keep-worker.ts](keep-worker.ts) answers with the files, and [kept.ts](kept.ts) is the device's home.
- [words.ts](words.ts) has the interface's own words in English and Bokmål. Any Norwegian browser gets Bokmål. Pages the server writes itself, such as pairing, have theirs beside their code, in the same languages. The shell explains a refusal in English. For one that a person meets in ordinary use, the request gives [api.ts](api.ts) the page's words instead.
- [actions.ts](actions.ts), [operations.ts](operations.ts), [resources.ts](resources.ts), [rooms.ts](rooms.ts) with [qr.ts](qr.ts) and [wires.ts](wires.ts) are for apps, on their own origins. The shell's token and API never get there.

**Promises.** Text from an app, a service or a model is set as text, never as HTML. A decision names one item and the digest the person saw. An app's page hands over only the actions its maker registered. An app whose code changed loads again by itself only where the person hasn't used it since it loaded, or chose **Live preview**.

**Runs on** Safari 15.5, Chrome 105, Firefox 121, Samsung Internet 20 and later. [floor.mjs](tests/floor.mjs) has a list of names that came after them and refuses those in every served file. A later member of an older type, such as `URLSearchParams.size`, it finds by the type, in the sources here only. What is on neither list goes unnoticed. [menu.ts](menu.ts) stands in for popovers where a browser has none.

**Relies on** the shell for every check. The page shows and asks, and decides nothing about access.

**Proved by** [tests](tests), which run the compiled files in Node: the interface and its words, the layout, actions, operations, resources, rooms, sealed rooms, wires, steering a screen, pairing, installing the window, how a page signs in, the page's own cryptography, QR codes, comparing a version's files, what a device's home keeps open, what a device keeps, setting up a computer and the names the oldest browsers have.

```sh
pnpm install --frozen-lockfile --ignore-scripts && pnpm run check && pnpm run build && pnpm test
```
