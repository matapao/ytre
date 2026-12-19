# installers

Builds what people download: a disk image for macOS, a setup program for Windows and a script for Linux. `installers/build.sh` says what each target needs.

A build takes its names and icons from a [distribution](../distributions/webapps.sh/README.md), through [identity.py](identity.py), and has ytre's own without one. With `APP`, the installer also brings that app.

| | |
|---|---|
| [build.sh](build.sh) | all targets, and `program` for a server |
| [macos](macos), [windows](windows), [linux](linux), [icon](icon) | what each system's installer is made of |
| [msix](msix) | the Windows package for the Microsoft Store, made by [pack.py](msix/pack.py) on any system, and its test |
| [smoke.sh](smoke.sh) | installs, updates and removes one on this system |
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

**Doesn't** sign by itself. The Mac download is signed and notarized with the owner's identity (`MAC_SIGN`, `MAC_NOTARY`), and the Store signs its package. The Linux and Windows downloads aren't signed.

**Proved by** [tests.py](tests.py), `smoke.sh` on each system, and the workflows for the installers and the Windows package.
