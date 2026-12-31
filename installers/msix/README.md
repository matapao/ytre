# msix

A distribution as a Windows app package, which the Microsoft Store distributes: one for x64 and one for arm64, each with the program, the launcher and the icons.

| File | |
|---|---|
| [AppxManifest.xml](AppxManifest.xml) | what Windows is told: the Start menu entry, the distribution's links and `.webapp` files open the launcher, and the program has its name on the command line |
| [pack.py](pack.py) | makes the package, on any system with Python |
| [test.ps1](test.ps1) | installs, opens, uses, updates and removes it as a person does, on a Windows computer made for the test |
| [sign.ps1](sign.ps1) | signs a test's package with a certificate that computer alone trusts |
| [model](model/README.md), [probe](probe/README.md) | stand in for the services an agent runtime thinks with, and for an agent runtime |

**Promises**

- The same files give the same package.
- Its data is in a folder in the home folder, outside AppData, where Windows would keep it from the browser and the agent runtimes. What the installer's copy kept moves there at the first opening, whole or not at all, and never while its window is open.
- It ends once nobody uses it, as Windows updates no package that runs. An update that came meanwhile is there at the next opening.
- Removing it leaves the data.
- No terminal shows, and no window but its own, not while an agent runtime works either.

**Relies on** the [shell](../../internal/shell/README.md), which moves the data and ends itself when it runs from a package, and on the distribution's [identity](../../internal/identity/README.md) for the package's name and publisher, the ones the Store gave.

**Doesn't** sign a package or send it to the Store. The Store signs what it distributes, and takes a version of three parts, the first not 0.

**Proved by** [tests.py](../tests.py) for the file itself and the versions, and by the [Windows package workflow](../../.github/workflows/README.md) for the rest, with `test.ps1` on x64 and arm64 and Windows' own certification kit on x64.
