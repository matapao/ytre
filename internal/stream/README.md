# stream

Carries a page's messages as one streamed response and ordered POSTs, for a page whose worker encrypts its fetches and so can't open a WebSocket. A `Conn` reads and writes as a WebSocket does, so what serves pages, such as rooms, has one code path for both. The page's side is in [rooms.ts](../../ui/rooms.ts), which the clients of operations and wires import it from, so `/.webapps/rooms.js` loads alone.

The response starts with a random capability. Every POST carries it and the next batch number, then up to 128 frames. A frame is a kind byte, a big-endian size and that many bytes, in both directions.

**Promises**

- A stream is used only under the binding it was opened with: the device, the app and the page the server checked. A POST with another binding, or for a stream that is no longer current, is answered not found, and one out of order is refused.
- Neither the capability nor anything else that admits a stream goes in a URL.
- A page that reads nothing for 10 seconds, or answers none of two pings, is gone.
- A batch is at most 8 MiB, and a frame at most what its server sets.

**Doesn't** know what the messages mean, or who may open a stream: its caller checks that first.

**Proved by** `stream_test.go`, with a fuzz test of its batches, and the page's side in `ui/tests/room-stream.mjs`. No test sends a batch over 8 MiB.
