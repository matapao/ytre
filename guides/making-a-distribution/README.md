# Making a distribution

A distribution is a folder with data, and never changes ytre’s code.

| In the folder | What it is |
| --- | --- |
| `identity.json` | every name a copy is installed and found by: the app, the program, the bundle and installer IDs, the folders, the link scheme, the local address, the domains and where its privacy policy and terms are. [internal/identity](../../internal/identity/identity.go) says what each one is |
| `icon` | the installers’ icons: `icon.svg`, and those a Mac makes from it |
| `page` | the icons of the interface, by the file names in [internal/shell/page](../../internal/shell/page) |
| `fly.toml` | where the page host runs, for a distribution with a domain for people’s pages |
| `README.md` | what the distribution is |

The domains, the privacy policy and the terms can be empty. `package`, `publisher` and `publisherName` are for the
Microsoft Store’s package alone, as the Store gives them.

```sh
DISTRIBUTION=distributions/webapps.sh installers/build.sh icons
DISTRIBUTION=distributions/webapps.sh installers/build.sh
```

The first makes `icon.ico` and the PNG icons after a change of `icon.svg`, and the second the installers for macOS,
Windows and Linux. The build compiles the names and icons into the program, which never reads them from the network or a
folder, and stops at a name the program would refuse.
Without `DISTRIBUTION`, the names are ytre’s own and nothing that needs a domain is on. Two distributions
install side by side. Once people have installed one, keep its names: an update finds a copy by them.

Without a [hub](../running-a-hub/README.md), a computer takes devices on its own network alone, and no AI chats. A distribution
with one gives the hub’s settings to each build. [Making a release](../making-a-release/README.md) says how.
