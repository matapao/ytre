# raspberrypi

A memory card that makes a Raspberry Pi a computer that runs the shell and nothing else. It has Raspberry Pi OS Lite's packages, a browser for a connected screen and the program. One card starts a Raspberry Pi 3, 4, 400, 5 or 500.

[build.sh](../build.sh) fills in the distribution's names and adds the program. In a container, [make.sh](make.sh) then runs Raspberry Pi's own image tool, at the commit the [Dockerfile](Dockerfile) names, with [config.yaml](config.yaml) and two layers:

| Layer | |
|---|---|
| [ytre-card](layer/ytre-card.yaml) | the card: its partitions, and what is laid over the system before it starts |
| [ytre-host](layer/ytre-host.yaml) | the system: its packages and units, the network, the radio, and the browser on the screen |

**Promises**

- The system is one compressed file system that is only read. The rest of `/etc` and `/var`, the logs, the browser's cache and swap are in memory.
- What changes is on a data partition: the home folder, the saved networks and what systemd keeps. It takes the rest of the card at the first start, but for a sixteenth that is left to the card's controller.
- A start changes only the card its system runs from. Every card has the same signature, so with two of them connected, the system of either may start.
- A new data partition is a new computer: it has a name of its own on the network, such as `webapps-1a2b.local`, and keeps it.
- Changes are written together, at most ten seconds later. A power cut loses those, and the file system is put right at the next start.
- A file named `start-over` among the start files sets the computer up again. A data partition that can't be read is made anew only then, and until then the computer restarts again and again.
- No browser runs until a screen is connected.
- The program runs as an account of its own, and may change the network, the clock and the radio's country. No one signs in to the system, and it has no SSH.
- While the setup hotspot is open, those on it reach the setup page, addresses and names, and nothing else.

**Relies on** the [shell](../../internal/shell/README.md) for the setup page and for who manages the computer, and on [network](../../internal/network/README.md) for the Wi-Fi and the hotspot.

**Doesn't**

- fetch an update. A new card replaces the old one, and has none of its web apps or data. There is room for a second system beside the first.
- ask who is at the connected screen. It shows the interface as the person at the computer has it, without a password.

**Proved by** `make.sh`, which checks that the system is on the card, and [tests.py](../tests.py), which runs the start's own script with stand-ins for two cards. Nothing here starts a card: the rest is reviewed by people.
