# rooms

Live messages between an app's pages: a game on two phones, a quiz on a screen, a page that steers another. A room has numbered members in roles the app names, and one of them leads.

A page talks over a WebSocket with the subprotocol `webapps.rooms.v1`, or over a [stream](../stream/README.md) where a worker has to encrypt the traffic. Both run the same code. Every message is a CloudEvent in JSON, and bytes travel as binary messages with a channel and an address. [event.go](event.go) lists the types, which are published. [rooms.ts](../../ui/rooms.ts) is the client an app loads from `/.webapps/rooms.js`.

A page joins by invite, ticket, code or link, or with the secret the room's opener got. A room opened as `open` also takes any page of the app that names it, with none of these: on this computer, on a device or at the app's public name. With a sealed room, the link carries a key the shell never sees, and the members' messages and states are encrypted before they get here.

**Promises**

- The room stamps who sent a message. A page can't speak as another member.
- A message is read strictly, and the app's data passes on as the same JSON value. Its text may be written another way, without spaces and with `<`, `>` and `&` escaped. An address that is null, empty or not what it says is refused, and never becomes everyone.
- Joining or resuming gives the whole room: its members, their states and who leads. A change in membership is sent as the whole list, so a page that missed one is right again after the next.
- A reader that is 32 messages behind misses droppable ones. One that is 512 behind, or takes nothing for 10 seconds, is closed, and can resume within its grace.
- A limit that passes closes a page's connection with 1013, and the client connects again and takes the page's place back. It doesn't after 4001 (the same member connected elsewhere), 4002 (the room ended) or 1008 (a message that breaks the protocol).
- A link joins one page, once, within 5 minutes, or up to 24 hours if the page that makes it asks.
- A member who is away keeps the place for the room's grace: 90 seconds, or up to 24 hours if the page that opens the room asks. A leader who is away for 2.5 seconds hands the lead on.
- Rooms, members and sockets have limits for each app and for all apps together, tickets for each room, and wrong codes for each socket and each app. A message is at most 128 KiB, a state 8 KiB, a room's meta 4 KiB and a frame of bytes 5 MiB, and traffic has limits too ([rooms.go](rooms.go)).
- A request over a limit is answered with the code `limit`, or `full` when the room has no place left. After too many wrong codes the answer is `rate`, and the page's connection is closed with 1013. Nothing answers a message or a state that is taken, so the client tells the page of one that isn't with the event `refused`, and doesn't send what is too large.
- A room ends when nobody has been connected to it for 20 minutes, or for 2 minutes once it has no members, as when nobody joined it. It ends too when its opener closes it and when its app is removed or replaced, and its members hear why. Nothing ends a room for its age.
- Nothing is written to disk, and nothing is kept past the room.

**Relies on** the shell for which app and installation a socket belongs to, checked again as it connects, on indre's `event` to read and write CloudEvents, and on its `group` for recipients, the sender's identity and the traffic limits.

**Doesn't** know an app, what its roles and messages mean, or what is in a sealed message. It doesn't deliver later: who isn't there doesn't get it.

**Proved by** `rooms_test.go` (joining, leading, how long a link, a place and the lead last, limits and what each close says, order, addresses read without loss, rooms that end), `queue_test.go` (readers that fall behind or stop, and one that comes back), `stream_test.go` (a stream stays with the app and page that opened it), `../shell/rooms_test.go` (who gets into an open room), and the page's side in `ui/tests/browser.mjs` and `ui/tests/sealed.mjs`. No test sends more than 5 MiB in one frame.
