# cmd/pagehost

The program behind a distribution's domain for people's pages. It serves the [fixed page and workers](../../internal/pagehost/README.md) over HTTP behind a proxy that ends TLS, and has no state, no logs and no way to the shells.

`-export-worker` checks the archive of earlier workers and writes the current one for the next build. [build.sh](../../deploy/pages/build.sh) builds it from the reviewed sources alone, fetching no module, for the distribution's domain for pages and the hub's connector zone given as `GATEWAY`. It stops if what is embedded or imported has changed.

**Proved by** build.sh, whose list of what it imports has nothing that reaches a shell, and the page host's [host_test.go](../../internal/pagehost/host_test.go) for what it serves. That it keeps no log is read in [main.go](main.go), which discards its server's errors, and is not tested.
