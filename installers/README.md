# installers

Builds what people download: a disk image for macOS, a setup program for Windows, a script for Linux and a memory card for a Raspberry Pi. `installers/build.sh` says what each target needs, and [making a release](../guides/making-a-release/README.md) in which order it is done.

A build takes its names and icons from a [distribution](../distributions/webapps.sh/README.md), through [identity.py](identity.py), and has ytre's own without one. With `ENROLL_FILE`, what it installs can join a [hub](../guides/running-a-hub/README.md). With `APP`, the installer also brings that app, and macOS gets a package in place of the disk image.

| | |
|---|---|
| [build.sh](build.sh) | all targets, and `program` for a server |
| [launcher](launcher/README.md) | the program a person opens, which starts the program that serves and opens its window |
| [macos](macos) | the app around the launcher, which takes `.webapp` files and links, and the pages of the package |
| [windows](windows) | the setup, for Inno Setup. `silent.ps1`, `setup.ps1`, `open.ps1` and `terminals.ps1` are for its tests |
| [linux](linux) | the script, which has the program after it and also uninstalls |
| [icon](icon) | ytre's own icons |
| [msix](msix/README.md) | the Windows package for the Microsoft Store, and its test |
| [device](device/README.md) | a device without a person: the service manager's files for its browser, and the runtime check |
| [raspberrypi](raspberrypi/README.md) | the memory card, with the whole system of a Raspberry Pi that runs nothing else |
| [smoke.sh](smoke.sh), [smoke.py](smoke.py) | checks the installed program it is given, on its own address with a profile of its own, and installs an app with it |
| [stage.py](stage.py) | one clean copy of an app for every target |
| [notices.py](notices.py) | the licenses of the parts made by others. No build has an old list of them |
| [identity.go](identity.go) | stops the build of a distribution whose names the program would refuse |
| [enroll.go](enroll.go) | puts public enrollment settings in a build, after checking them |

**Promises**

- An update finds the copy that is there, and keeps its data, name, files and links. On a Mac the person drags it to the folder of the one that is there, and opens it. The package with an app always goes to Applications, never to where another copy is found.
- The setup for Windows asks for no folder. A new installation goes in one that no other account may change, and an update where the earlier version is. On Linux, `--dir` names another folder, and the next update finds it.
- On a Mac and Linux, a running shell is left alone until the program is next opened. The setup for Windows changes nothing while one runs, and asks the person to close it or restart Windows.
- An update on Windows or Linux that was cut off is put right when the installer runs again.
- Uninstalling leaves the data folder.
- Only public enrollment settings can go into an installer.
- No terminal shows, on Windows either.
- Two distributions install side by side.

**Doesn't**

- sign the Linux and Windows downloads. The Mac download is signed and notarized with the owner's identity (`MAC_SIGN`, `MAC_NOTARY`, and `MAC_INSTALLER_SIGN` for a package), and the Store signs its package.
- look for a new version, or check where an update comes from (Y14). The Store updates its package. Only the workflow's draft release has build provenance.
- have words in Bokmål (Y15). The setup, the script, the pages of the package and the launcher's messages are in English. One message is also in Bokmål, for a person whose Windows is in Norwegian: the Store's version asks them to close the one from the setup, whose apps and data it takes over.

**Proved by** [tests.py](tests.py), with stand-ins for Apple's tools, and the [workflow](../.github/workflows/README.md) that installs, runs, updates and removes each on Windows and Linux, and opens it on Windows as a person does. No test opens the Mac download: a person tries it before a release.
