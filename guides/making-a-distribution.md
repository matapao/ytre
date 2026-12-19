# Making a distribution

A distribution is a folder with data, and never changes ytre’s code. Its `identity.json` has every name a copy is
installed and found by: the app, the program, the bundle and installer IDs, the folders, the link scheme, the local
address, the domains and where its privacy policy and terms are. [internal/identity](../internal/identity/identity.go) says what each one is. Its `icon`
folder has the installers’ icons, `page` those of the interface, and its `README.md` says what it is.

```sh
DISTRIBUTION=distributions/webapps.sh installers/build.sh
```

The build compiles the names and icons into the program, which never reads them from the network or a folder.
Without `DISTRIBUTION`, the names are ytre’s own and nothing that needs a domain is on. Two distributions
install side by side. Once people have installed one, keep its names: an update finds a copy by them.
