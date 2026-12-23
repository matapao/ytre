# pagehost

The two fixed files a device's browser gets before it can reach the shell: a page, and the worker that encrypts everything after it. The [page host](../../cmd/pagehost/README.md) serves them, and each shell is built with the same two.

A page's name is a letter for its role, `h` for a device's home and `a` for an app, then a random 130-bit identifier. The worker's address is the SHA-256 of its content. The pairing link carries that digest, and the page registers the worker under it, so the shell says which code the device is to run. Workers of earlier releases are kept as files named by their digest, so a page host can be newer than the shells that use it. A new device is asked for a name only when the shell needs one, which it doesn't for a code the person approved as they made it. A device that opens the link it paired with again goes on to its home. A paired device whose computer doesn't answer says so and doesn't ask for a new link. The page's words are in Bokmål when the browser's language is Norwegian, and otherwise in English.

**Promises.** Only these two files and archived workers whose digest is right are served, at exact paths, under a name of that form. Anything else is answered 404, and a method other than GET and HEAD at one of those paths 405. The worker never imports or evaluates code that comes through the gateway. The page's policy allows its own script alone. No page frames a home page, and only pages under the same domain frame an app's. What a page asks its own address for goes through the worker to the shell, not to the page host. A page in a sandbox of its own is out of the worker's reach, so the shell has one in an app's `sandboxed` folder ask for nothing. The page host stores and logs nothing about a device. On the device, the home page's worker keeps what it paired with in the browser's own storage.

**Relies on** the device trusting the page host for the first page: whoever serves that page could serve another. The pages and the gateway need two separate domains, so neither can act for the other.

**Doesn't** reach the shell, or know which shell a name belongs to.

The page carries the distribution's name, and the digest covers the page. A page host and its shells are therefore built with one [identity](../identity/README.md).

**Proved by** `host_test.go` (paths, headers, archived workers) and `upgrade_test.go`, which runs `upgrade.test.mjs` (the page, in a browser as old as those the interface is for: a new device, one on an earlier worker, and one whose computer doesn't answer) and `worker.test.mjs` (the worker: what a page sends arrives whole, also where a browser gives a request's body as no stream, and a link that was used).
