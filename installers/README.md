# installers

Builds what people download: a disk image for macOS, a setup program for Windows, a script for Linux and a memory card for a Raspberry Pi. With `APP`, macOS gets a package instead of the disk image. `installers/build.sh` says what each target needs.

A build takes its names and icons from a [distribution](../distributions/webapps.sh/README.md), through [identity.py](identity.py), and has ytre's own without one. With `APP`, the installer also brings that app.

| | |
|---|---|
| [build.sh](build.sh) | all targets, and `program` for a server |
| [launcher](launcher/README.md) | the program a person opens, which starts the program that serves and opens its window |
| [macos](macos), [windows](windows), [linux](linux), [icon](icon) | what each system's installer is made of |
| [msix](msix/README.md) | the Windows package for the Microsoft Store, and its test |
| [device](device/README.md) | a device without a person: the service manager's files for its browser, and the runtime check |
| [raspberrypi](raspberrypi/README.md) | the memory card, with the whole system of a Raspberry Pi that runs nothing else |
| [smoke.sh](smoke.sh), [smoke.py](smoke.py) | checks the program installed on this system, on its own address with a profile of its own, and installs an app with it |
| [stage.py](stage.py) | one clean copy of an app for every target |
| [notices.py](notices.py) | the licenses of the parts made by others. No build has an old list of them |
| [identity.go](identity.go) | stops the build of a distribution whose names the program would refuse |
| [enroll.go](enroll.go) | puts public enrollment settings in a build, after checking them |

**Promises**

- An update finds the copy that is there, and keeps its data, name, files and links. On a Mac the person drags it to the folder of the one that is there, and opens it. The package with an app always goes to Applications, never to where another copy is found.
- The setup for Windows asks for no folder, and installs in one that no other account may change.
- A running shell is left alone until it is next opened.
- Only public enrollment settings can go into an installer.
- No terminal shows, on Windows either.
- Two distributions install side by side.

**Doesn't** sign by itself. The Mac download is signed and notarized with the owner's identity (`MAC_SIGN`, `MAC_NOTARY`, and `MAC_INSTALLER_SIGN` for a package), and the Store signs its package. The Linux and Windows downloads aren't signed.

**Proved by** [tests.py](tests.py), `smoke.sh` on each system, and the [workflow](../.github/workflows/README.md) that installs, updates and removes each on Windows and Linux.
