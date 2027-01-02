# names

Messages between an app's pages, by names the pages make up: a phone that steers a screen, or several devices that take part. A page listens to names and sends on them. A namespace is the names that begin with the same words. A page can say that it is here in one, and follow who is.

A page talks over a WebSocket with the subprotocol `webapps.names.v1`, or over a [stream](../stream/README.md) where a worker has to encrypt the traffic. Both run the same code. Over plain HTTP the WebSocket has the subprotocol `webapps.names.sealed.v1`, and every message is sealed whole ([seal.go](seal.go)). What a page asks for is JSON, answered in the order it was asked ([asks.go](asks.go)). A message is binary: flags, a page's number, the name, and the app's bytes as they are. [names.ts](../../ui/names.ts) is the client. An app loads what [app.ts](../../ui/app.ts) makes of it, from `/.webapps/app.js`.

The app's own pages have all its names. Any other page has those that begin with its own number, and the namespaces it was invited to. Which it is, the shell says, from the token the page has and the device it is on.

**Promises**

- Knowing a name isn't enough to use it. A page that isn't the app's own is refused every name but those that begin with its number and those in a namespace it was invited to. A page invites to names of its own alone, and an invitation is to one namespace. It is a secret the page made, of which only the hash is kept here.
- A message has the number of the page it is from, which is the start of the hash of a key that page has. No page can send, or be here, as another.
- A message reaches every other page that listens to its name, in the order it was sent, and the app's bytes pass on unchanged. One for a single page never reaches another, also when that page is gone.
- Who follows a namespace gets the whole list, then each change. One that missed a change gets the whole list again. Every page has the same order: whoever has been connected the longest comes first, and one that was away comes after those that were there meanwhile.
- A page has the lowest number from 1 that is free on a list. It keeps that, and what it said, while it is away for as long as it asked, at most 24 hours. The others aren't told that it was away if it had connected again before its old connection was known to be gone, and says within 5 seconds that it is still here.
- An invitation lasts while a page gives it or one that came by it is connected, and 2 minutes more.
- A reader that is 32 messages behind misses droppable ones. One that is 512 behind, or takes nothing for 10 seconds, is closed, and can come back.
- Names, patterns, lists, places, invitations, connections and what pages say of themselves have limits for each page, each app and all apps together ([names.go](names.go)). A message is at most 5 MiB, a request 128 KiB and what a page says of itself 12 KiB. Traffic has limits for each page, each app and all of them.
- A request over a limit is answered with `limit`, and with `full` when as many are here as the page itself allows. A page that sends too much is closed with 1013. What is over the app's share reaches nobody, and the page that sent it is told. Nothing answers a message that is taken.
- Where the shell gives a key for a page's socket, the socket carries nothing that can be read on the way but sizes, times and why it closed. What was changed, repeated, left out or taken from another connection ends it. Who gets the key later can read what was recorded.
- A page that breaks the protocol is closed with 1008, and one whose key connects again with 4001. When its app is removed or replaced, each page is told so and closed, and nothing of that app is left.
- Nothing is written to disk, and nothing is kept past the pages.

**Relies on** the shell for which app and installation a connection belongs to and whether its page is the app's own, checked again as it connects, and on indre's `group` for the traffic limits.

**Doesn't**

- know an app, or what its names and messages mean. That a page is a screen or a controller is that page's own word, as is everything it says of itself. Who may use a name, who sent a message, the numbers and the order are decided here.
- deliver later. A page that isn't connected doesn't get it.
- put anybody out. A page that no longer gives an invitation lets in nobody new, and who is in stays.
- hide a name. The client seals the messages and what a page says of itself on names that are a page's own, bound to the name, the page and the flags, with a key that only the link has. This package can't read those or change them. A page doesn't notice one that is left out or comes twice.

**Proved by** `names_test.go` (who may use which name, how long an invitation and a place last, who comes first, limits, what each close says, order, an app that goes), `queue_test.go` (readers that fall behind or stop, one that comes back, a missed change), `seal_test.go` (a sealed socket, also with the page's client in Node, `sealed.test.mjs`), `stream_test.go` (a stream stays with the app and page that opened it), `../shell/names_test.go` (which pages are the app's own, here, on a device and at a public address), and the client's side in `ui/tests/names.mjs` and `ui/tests/app.mjs`. A message of 5 MiB is tried over a socket, and none above 200 KB over a stream.
