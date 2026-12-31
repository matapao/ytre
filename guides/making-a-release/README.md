# Making a release

A release gives people a new version of a [distribution](../making-a-distribution/README.md). [build.sh](../../installers/build.sh)
makes its downloads and says what each target needs. An installed copy is updated by the names in the distribution’s
`identity.json`, so none of them changes.

## Choose a version and tag it

The version has three numbers, such as `1.2.0`, and is higher than every earlier one. The Microsoft Store takes none that
starts with 0. Commit everything, run the checks in [AGENTS.md](../../AGENTS.md), tag the commit `v1.2.0` and push the tag.

The [Installers workflow](../../.github/workflows/README.md) then builds the installers for Windows and Linux at that
version, tries them on each system, and leaves them in a draft release with their build provenance. The draft lacks:

- the hub. No workflow has a hub’s settings, so **Hub** can’t be turned on in what these installers install.
- the downloads for macOS, the Raspberry Pi and the Microsoft Store.

## Build the downloads

Build on your own computer, from the tagged commit:

```sh
export DISTRIBUTION=distributions/webapps.sh VERSION=1.2.0 ENROLL_FILE=/absolute/path/enroll.json
installers/build.sh macos windows linux raspberrypi msix
```

- `ENROLL_FILE` is `installer/enroll.json` from the distribution’s [hub](../running-a-hub/README.md). It lets what is installed
  ask the hub for a name and a certificate, and nothing else: the build refuses a file with more in it. Leave it out for
  a distribution without a hub. Keep the file outside the repository, where the build refuses it, and out of the
  workflows.
- `macos` needs a Mac. `MAC_SIGN` names the identity that signs the download, and `MAC_NOTARY` the profile that sends it
  to Apple. The build checks both first, and gives the download once Apple has accepted it. Without them, the download is
  for the Mac that built it.
- `windows` and `raspberrypi` need Docker, and `raspberrypi` a computer with an arm64 processor.

Then try each one on a computer it is for. Install it over the version people have, look for the web apps and their data,
and turn on **Hub**. `installers/smoke.sh` checks the installed program it is given. The
[workflow for the Windows package](../../.github/workflows/msix.yml) tries that one, and can be started by hand.

## Give them to people

1. With a hub made with `-wrap`, start the [page host](../running-a-hub/README.md#start) built from the same commit first. Devices
   that pair with the new version need it.
2. Send the two `.msix` packages to the Microsoft Store, which signs them.
3. Copy the others to `remote/downloads` in the data folder of the distribution’s
   [public home](../running-a-hub/README.md#serve-a-public-home), by the names below. Copy each under another name, compare its
   SHA-256 with yours and rename it, so that nobody gets a part of one.
4. Change `remote/installers.json` last. The home offers a file only while the list has it.

| Built as | At the home | `system`, `arch` |
| --- | --- | --- |
| `<name>.dmg` | `<name>.dmg` | `macos`, `universal` |
| `<stem>-<version>-windows-x64-setup.exe` | `<name>-windows-x64-setup.exe` | `windows`, `x64` |
| `<stem>-<version>-windows-arm64-setup.exe` | `<name>-windows-arm64-setup.exe` | `windows`, `arm64` |
| `<stem>-<version>-linux-amd64.run` | `<name>-linux-amd64.run` | `linux`, `amd64` |
| `<stem>-<version>-linux-arm64.run` | `<name>-linux-arm64.run` | `linux`, `arm64` |
| `<stem>-<version>-raspberrypi.img.xz` | `<name>-raspberrypi.img.xz` | `raspberrypi`, `arm64` |

`<name>` and `<stem>` are those of `identity.json`. `installers.json` is a list of at most 16 downloads, each with these
fields. If one of them is wrong, the home offers none.

| Field | |
| --- | --- |
| `system`, `arch` | as in the table above. A link to a store has no `arch`, and is shown first in its system’s menu, as recommended |
| `url` | an HTTPS address: the home’s with the file’s name, or one elsewhere, such as a store’s. Without it, the system is shown as coming soon |
| `version` | the version people see |
| `signing` | `notarized` for a Mac download that Apple has accepted, `unsigned`, or nothing |

Before you publish the draft release, put what you built in it, or people get installers without the hub. The provenance
covers the workflow’s own files alone.
