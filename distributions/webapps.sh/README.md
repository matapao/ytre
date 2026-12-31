# webapps.sh

webapps.sh is ytre’s first distribution. People visit webapps.sh, download WebApps there and see
that name on their computer. It is ytre as it is, with the names, icons and domains in this folder.

## Install WebApps

| System | Installation |
| --- | --- |
| macOS | Download `WebApps.dmg` from webapps.sh, open it, drag WebApps into Applications and eject the disk image. One download covers Apple silicon and Intel. |
| Linux | Choose your processor and run `sh WebApps-linux-amd64.run` or `sh WebApps-linux-arm64.run`. |
| Windows | Install WebApps from the Microsoft Store, where webapps.sh leads. |

The Mac app is signed and notarized, and the Store signs the Windows package. The Linux installers, and the setup programs for Windows that a private invitation offers, are unsigned.
[Using ytre](../../guides/using/README.md) says how to use it. On the command line the program is `webapps-shell`.

## The names it sets

[identity.json](identity.json) has them all. Every copy people have was installed by these names, and an update finds it
by them, so they never change. [identity_test.go](../../internal/identity/identity_test.go) holds each of them, and
[tests.py](../../installers/tests.py) where the installers put them.

| What | Name |
| --- | --- |
| The app, its window, the disk image and the menu entry | `WebApps` |
| The program, and how the installers’ file names start | `webapps-shell` |
| The launcher the menu entry, links and files open, beside the program | `WebApps`, and `WebApps.exe` on Windows |
| macOS bundle | `sh.webapps.shell`, and `sh.webapps.shell.dmg` for the disk image |
| Windows installer | AppId `webapps-shell`, in `{autopf}\WebApps`, with `WebApps.App` for `.webapp` files |
| Windows package | `Matapao.WebApps`, for the Microsoft Store |
| Linux | `~/.local/opt/webapps-shell`, the command `~/.local/bin/webapps-shell`, the menu entry `~/.local/share/applications/webapps-shell.desktop` and the file type `~/.local/share/mime/packages/webapps-shell.xml` |
| Data folder | `webapps-shell`, where each system keeps an app’s data. The Windows package’s is `.webapps-shell` in the home folder |
| Links that open it | `webapps:` |
| Address on the computer | `127.0.0.1:8099`, and ports from `47100` for devices on the same network |
| Cookie that signs a device in | `webapps-device` |
| Certificate for direct access | `webapps shell` and the computer’s address |
| Domains | `webapps.sh` for downloads and apps to add, `p.webapps.sh` for people’s pages through the hub |
| Privacy policy | `webapps.sh/privacy`, which is [privacy.html](privacy.html) |
| Terms of its services | `webapps.sh/terms`, which is [terms.html](terms.html) |

[icon](icon) has the installers’ icons, [page](page) those of the interface, and [fly.toml](fly.toml) runs the page host for `p.webapps.sh`.
The `.webapp` format, the paths under `/.webapps/` and the names apps and other systems use belong to ytre, whichever the distribution.

## Build it

From the repository root:

```sh
DISTRIBUTION=distributions/webapps.sh installers/build.sh windows linux
DISTRIBUTION=distributions/webapps.sh GOOS=linux GOARCH=amd64 installers/build.sh program
```

The first makes the installers and the second a server’s program. Installers built this way have no hub to join.
[Making a release](../../guides/making-a-release/README.md) says how they get one, and what the other downloads need.

## Where it runs

The page host and the relay are in the EU, and [fly.toml](fly.toml) says where the page host runs. The page host serves
the connection page and its browser software. The relay is the hub's gateways from [deploy](../../deploy/README.md): it
routes by destination hostname, and stores nothing of what passes, as indre's transport promises.
