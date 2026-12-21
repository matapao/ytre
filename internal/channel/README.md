# channel

Carries one request and one streamed reply between a page and the shell, encrypted past everything in between. The gateway and the hub see sizes and times.

The exchange has two POSTs. In the first, the page sends a fresh key, and the shell answers with its own, signed. The signature covers the protocol, the endpoint, the page's exact origin and the shell's pinned key. In the second, the page sends its device key, a proof that it holds it and the request, sealed. The reply comes back as sealed records, and the last one is empty. [channel.go](channel.go) has the format to the byte. [client.js](client.js) is the page's side, which the [page host](../pagehost/README.md) puts in its worker.

**Promises**

- Keys are new for each exchange, so a key taken later opens nothing recorded earlier.
- A challenge is used once and lasts 45 seconds.
- A reply that is cut short is noticed: without its empty record it is an error, never a shorter answer.
- 512 challenges can wait, 128 exchanges run and 128 MiB be read at once. A request is at most 64 MiB and 32 KiB, and has 45 seconds to arrive. A reply is at most 1 GiB, in at most 1,048,576 records. What doesn't fit is refused.

**Relies on** the caller for the signing key, the allowed origins and the endpoint. A verified device key proves possession alone: the caller still checks what the device may do, each time.

**Doesn't** know a device, an app or a person, or log anything. The labels in the format are published and never change. A new format gets a new version.

**Proved by** `channel_test.go`, which runs the page's side against this one in Node, lets challenges expire, refuses altered envelopes and goes to each bound of number and size.
