# network

Joins a computer to a Wi-Fi network, or makes a hotspot of its own, through NetworkManager. The shell uses it on a computer that runs nothing else, such as a Raspberry Pi started from its card.

**Promises**

- Joining another network changes nothing that is saved until the new one works.
- The hotspot is never saved. It is made again each time it is needed, always with the address `10.42.0.1`.
- A password is never an argument of a program. Of a WPA2 network, only the key made from its name and password is saved. A WPA3 network's password has to be saved as it is typed.
- A network that takes both WPA2 and WPA3 is joined with WPA2.
- The hotspot for setting up is behind a firewall before it opens and until it has closed: those on it reach the setup page, and nothing else on the computer or beyond it. Any other has a password, and shares the network of a cable.
- Networks that need more than a password, and WEP, are left out of the list. So is an open one with the name of one that has a password.

**Relies on** NetworkManager's `nmcli`, on the system's firewall unit `ytre-fence.service`, and on the system letting the shell's account use both.

**Doesn't** choose when to join or to make a hotspot: the [shell](../shell/README.md) does.

**Proved by** `network_test.go`, with a fake for the programs it starts.
