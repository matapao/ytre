# pairpage

The page a device opens first from a pairing code, before it trusts the shell the code came from. A gateway serves it under a name its own certificate covers.

The shell's root and the pairing link travel in the address's fragment, which a browser never sends. The page shows the root's fingerprint for the person to compare with the one the shell shows, offers the root for installation, and goes on to the pairing link.

**Promises**

- It offers only a root that can vouch for the link's own shell and nothing else. A critical name constraint must permit that host's names alone and exclude every IP address. Any other root would be trusted for every site.
- A link that is malformed, or leads anywhere but a shell's own pairing address, gets neither a certificate nor a way on.
- The page runs its one script and loads nothing else. It is never stored and sends no referrer.
- Its words are in Bokmål when the browser's first language is Norwegian, and otherwise in English, with the build's product name.
- The identifiers inside the Apple profile are `sh.webapps.root.` and `sh.webapps.profile.`, each followed by the start of the root's fingerprint, in every distribution. They never change, because a device finds an installed profile by them. Each profile made gets new UUIDs.

**Relies on** the person comparing the whole fingerprint. The gateway serves the page, so a hostile one could show another root with its own fingerprint, and only the comparison on the device reveals it.

**Doesn't** know which shell a device is pairing with, or that it paired.

**Proved by** `page_test.go` (headers, languages, what is served) and `pair.test.mjs`, which it runs (which roots and links are accepted, and the profile).
