# cmd/pagehost

The program behind a distribution's domain for people's pages. It serves the [fixed page and workers](../../internal/pagehost/README.md) over HTTP behind a proxy that ends TLS, and has no state, no logs and no way to the shells.

`-export-worker` checks the archive of earlier workers and writes the current one for the next build. [build.sh](../../deploy/pages/build.sh) builds it from the reviewed sources alone, without network access, and stops if what is embedded or imported has changed.
