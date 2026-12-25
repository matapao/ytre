# channel

Carries one request and one streamed reply between a page and the shell, encrypted past everything in between. The gateway sees the page's origin, sizes and times, and the hub sizes and times.

The exchange has two POSTs. In the first, the page sends a fresh P-256 key, and the shell answers with its own and an ML-KEM-768 key, signed. The signature covers the protocol, the endpoint, the page's exact origin and the shell's pinned key. In the second, the page sends what it made for the ML-KEM key, and its device key, a proof that it holds it and the request, sealed with keys from both secrets. The reply comes back as sealed records, and the last one is empty. [channel.go](channel.go) has the format to the byte. [client.js](client.js) is the page's side, which the [page host](../pagehost/README.md) puts in its worker. `mlkem.js` is compiled from [mlkem.ts](../../ui/mlkem.ts), for the browsers that have no ML-KEM of their own.

This is version 2. Version 1 has P-256 alone, and is answered for the workers of devices paired before version 2, until they are upgraded.

**Promises**

- Keys are new for each exchange, so a key taken later opens nothing recorded earlier.
- Who recorded an exchange has to break both P-256 and ML-KEM-768 to read it. The current worker speaks version 2 alone, so nothing on the way can turn it back. A device that has it therefore doesn't reach a shell from before version 2. The signatures of the shell and the device are P-256's alone: one who could break P-256 at the time could pose as either.
- A challenge is used once. A request of at most 64 KiB is refused when it comes 10 seconds or more after its challenge, and a larger one after 45, also when the computer slept or its clock was set in between. So what was held back on the way isn't done at a later moment.
- A reply that is cut short is noticed: without its empty record it is an error, never a shorter answer.
- 512 challenges can wait, 128 exchanges run and 128 MiB be read at once. A request is at most 64 MiB and 32 KiB. A reply is at most 1 GiB, in at most 1,048,576 records. What doesn't fit is refused.

**Relies on** the caller for the signing key, the allowed origins and the endpoint, and on the gateway to end a connection whose other end is gone, as after the shell was killed. The page sends each POST once, and waits for its answer as long as the browser does. A verified device key proves possession alone: the caller still checks what the device may do, each time.

**Doesn't** know a device, an app or a person, or log anything. The labels in the format are published and never change. A new format gets a new version.

**Proved by** `channel_test.go`, which runs the page's side of both versions against this one in Node (`client.test.mjs`), lets challenges expire, refuses altered envelopes and goes to each bound of number, size and time.
