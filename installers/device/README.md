# device

A device without a person: a browser with no screen, which keeps open the page of each app the device may serve. No
installer has these files: whoever sets one up takes them from here, as [the guide](../../guides/using/README.md) says. ytre
never starts or watches the browser.

| | |
|---|---|
| [linux/ytre-device.service](linux/ytre-device.service) | the systemd unit |
| [linux/ytre-device.conf](linux/ytre-device.conf) | its user, for systemd-sysusers |
| [linux/ytre-device-open](linux/ytre-device-open) | writes the page the browser opens, before each start |
| [device_test.go](device_test.go) | the unit, and the page it opens |
| [runtime_test.go](runtime_test.go), [end_unix_test.go](end_unix_test.go), [end_other_test.go](end_other_test.go), [testdata](testdata) | the runtime check, which ends the browser as systemd ends the unit |

**Promises**

- It is a device like any other. It pairs with a link the person approves as they make it, under the name they give
  it then, and its grant says which apps it keeps open.
- The browser is `/usr/bin/chromium-headless-shell`, from Debian's package. It runs as the user `ytre-device`, never
  as root, with its sandbox on, and keeps its profile, the device key with it, in `/var/lib/ytre-device`, which only
  that user reads.
- No pairing link is on a command line. While the file `ticket` is there, each start opens a page only that user reads,
  which forwards to the link in it, so a start that failed is tried again, and the computer sends a device that paired
  already on to its home. Once the ticket is removed, each start opens the device's home.
- systemd starts it again when it ends, a day after it started, and when it takes more than 1 GB.
- A browser qualifies by passing the runtime check on each system a distribution ships it for: Debian 13's
  `chromium-headless-shell` on amd64 and arm64.

**Doesn't**

- have files for macOS or Windows.
- add the computer's own root, which a direct link needs, and one through a hub without `-wrap`. A link through a hub with it needs
  none.
- outlast other devices. It ends 30 days after it paired, and pairs again with a new link.

**Proved by** `device_test.go`, which reads the unit and runs `ytre-device-open` in a temporary folder,
[holding_test.go](../../internal/shell/holding_test.go) (a paired device sent home from its link), and
`runtime_test.go`, the runtime check. That runs where `YTRE_RUNTIME_BROWSER` names a browser by its absolute path, as
the Checks workflow does with Debian 13's `chromium-headless-shell` on amd64 and arm64.
