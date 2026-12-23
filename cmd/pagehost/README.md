# cmd/pagehost

The program behind a distribution's domain for people's pages. It serves the [fixed page and workers](../../internal/pagehost/README.md) over HTTP behind a proxy that ends TLS, and has no state, no logs and no way to the shells.

`-export-worker` checks the archive of earlier workers and writes the current one for the next build. [build.sh](../../deploy/pages/build.sh) builds it from the reviewed sources alone, fetching no module, for the distribution's domain for pages and the hub's connector zone given as `GATEWAY`. It stops if what is embedded or imported has changed.

**Proved by** `main_test.go`, which holds the list in build.sh to what the program is made of, and the page host's [host_test.go](../../internal/pagehost/host_test.go) for what it serves. Nothing in the list reaches a shell, which is for a reviewer to see. That it keeps no log is read in [main.go](main.go), which discards its server's errors, and is not tested.
