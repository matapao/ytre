# rooms

Live messages between an app's pages: a game on two phones, a quiz on a screen, a page that steers another. A room has numbered members in roles the app names, and one of them leads.

A page talks over a WebSocket with the subprotocol `webapps.rooms.v1`, or over a [stream](../stream/README.md) where a worker has to encrypt the traffic. Both run the same code. Every message is a CloudEvent in JSON, and bytes travel as binary messages with a channel and an address. [event.go](event.go) lists the types, which are published. [rooms.ts](../../ui/rooms.ts) is the client an app loads from `/.webapps/rooms.js`.

A page joins by invite, ticket, code or link. With a sealed room, the link carries a key the shell never sees, and the members' messages and states are encrypted before they get here.

**Promises**

- The room stamps who sent a message. A page can't speak as another member.
- A message is read strictly, and the app's data passes on unchanged. An address that is null, empty or not what it says is refused, and never becomes everyone.
- Joining or resuming gives the whole room: its members, their states and who leads. A change in membership is sent as the whole list, so a page that missed one is right again after the next.
- A reader that is 32 messages behind misses droppable ones. One that is 512 behind, or takes nothing for 10 seconds, is closed, and can resume within its grace.
- A member who is away keeps the place for 90 seconds. A leader who is away for 2.5 hands the lead on.
- Rooms, members, sockets, tickets, message sizes, traffic and wrong codes all have limits ([rooms.go](rooms.go)), for each app and for all of them together. A room ends after 24 hours, or 20 minutes with nobody in it.
- Nothing is written to disk, and nothing is kept past the room.

**Relies on** the shell for which app and installation a socket belongs to, checked again as it connects, on indre's `event` to read and write CloudEvents, and on its `group` for recipients, the sender's identity and the traffic limits.

**Doesn't** know an app, what its roles and messages mean, or what is in a sealed message. It doesn't deliver later: who isn't there doesn't get it.

**Proved by** `rooms_test.go` (joining, leading, limits, slow readers, order, addresses read without loss), `queue_test.go`, `stream_test.go` (a stream stays with the app and page that opened it), and the page's side in `ui/tests/browser.mjs` and `ui/tests/sealed.mjs`.
