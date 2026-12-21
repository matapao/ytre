# installers

Builds what people download: a disk image for macOS, a setup program for Windows, a script for Linux and a memory card for a Raspberry Pi. With `APP`, macOS gets a package instead of the disk image. `installers/build.sh` says what each target needs.

A build takes its names and icons from a [distribution](../distributions/webapps.sh/README.md), through [identity.py](identity.py), and has ytre's own without one. With `APP`, the installer also brings that app.

| | |
|---|---|
| [build.sh](build.sh) | all targets, and `program` for a server |
| [launcher](launcher/README.md) | the program a person opens, which starts the program that serves and opens its window |
| [macos](macos), [windows](windows), [linux](linux), [icon](icon) | what each system's installer is made of |
| [msix](msix) | the Windows package for the Microsoft Store, made by [pack.py](msix/pack.py) on any system, and its test, where a [model](msix/model/README.md) and a [probe](msix/probe/README.md) stand in for what a driver uses and for a driver |
| [device](device/README.md) | a device without a person: the service manager's files for its browser, and the runtime check |
| [raspberrypi](raspberrypi) | the card, as layers for Raspberry Pi's own image tool, run in a container by [make.sh](raspberrypi/make.sh) |
| [smoke.sh](smoke.sh), [smoke.py](smoke.py) | checks the program installed on this system, on its own address with a profile of its own, and installs an app with it |
| [stage.py](stage.py) | one clean copy of an app for every target |
| [notices.py](notices.py) | the licenses of the parts made by others |
| [enroll.go](enroll.go) | puts public enrollment settings in a build, after checking them |

**Promises**

- An update finds the copy that is there, and keeps its data, name, files and links.
- A running shell is left alone until it is next opened.
- Only public enrollment settings can go into an installer.
- No terminal shows, on Windows either.
- Two distributions install side by side.

**The Windows package** keeps its data in a folder in the home folder, outside AppData, and takes over the installer's folder once. It ends when unused, as Windows updates no package that runs. Its name and publisher are the ones the Store gave, and are in the distribution's identity.

**The Raspberry Pi card** has Raspberry Pi OS Lite's packages, a browser for a connected screen and the program. One card starts the 64-bit models with Wi-Fi: 3, 4, 400, 5 and 500.

- The system is one compressed file system that is only read. The rest of `/etc` and `/var`, the logs, the browser's cache and swap are in memory.
- What changes is on a data partition: the home folder, the saved networks and what systemd keeps. It takes the rest of the card at the first start, but for a sixteenth that is left to the card's controller.
- Changes are written together, at most ten seconds later. A power cut loses those, and the file system is put right at the next start.
- No browser runs until a screen is connected.
- The program runs as an account of its own, and may change the network, the clock and the radio's country. No one signs in to the system, and it has no SSH.
- There is room for a second system beside the first. No update is fetched: a new card replaces the old.

**Doesn't** sign by itself. The Mac download is signed and notarized with the owner's identity (`MAC_SIGN`, `MAC_NOTARY`, and `MAC_INSTALLER_SIGN` for a package), and the Store signs its package. The Linux and Windows downloads aren't signed.

**Proved by** [tests.py](tests.py), `smoke.sh` on each system, and the workflows for the installers, which install, update and remove one, and for the Windows package. The card has no test here. `make.sh` checks that the system is on it.
