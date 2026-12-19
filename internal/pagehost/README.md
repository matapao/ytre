# pagehost

The two fixed files a device's browser gets before it can reach the shell: a page, and the worker that encrypts everything after it. The [page host](../../cmd/pagehost/README.md) serves them, and each shell is built with the same two.

The worker's address is the SHA-256 of its content. The pairing link carries that digest, and the page registers the worker under it, so the shell says which code the device is to run. Workers of earlier releases are kept as files named by their digest, so a page host can be newer than the shells that use it.

**Promises.** Only these two files and archived workers whose digest is right are served, at exact paths. The worker never imports or evaluates code that comes through the gateway. The page's policy allows its own script alone. Nothing about a device is stored or logged here.

**Relies on** the device trusting the page host for the first page: whoever serves that page could serve another. The pages and the gateway need two separate domains, so neither can act for the other.

**Doesn't** reach the shell, or know which shell a name belongs to.

The page carries the distribution's name, and the digest covers the page. A page host and its shells are therefore built with one [identity](../identity/README.md).

**Proved by** `host_test.go` (paths, headers, archived workers) and `upgrade_test.go` with `upgrade.test.mjs` (a device on an earlier worker).
