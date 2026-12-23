# launcher

The program a person opens: from the Start menu, the Dock, the applications menu, a `.webapp` file or a link of the distribution's scheme. A build names it after the distribution's `window` (internal/identity), beside the program that serves.

It proves to the shell at the profile's address that it holds the profile's token, and starts the program beside it with `serve` when nothing answers. It then opens the profile's open page, `open.html` in the data folder, in an app window of the first installed Chrome, Edge, Chromium, Brave or Vivaldi, Edge first on Windows, with a profile of the window's own in the data folder. With none of those, with `-browser`, or on Linux with no display, the system's own opener gives the page to the default browser. A browser from the snap store uses nothing in the hidden folders of the home folder, where the data folder is. It isn't used for the window, and as the default browser it gets a copy of the page in the home folder itself, which goes once the page was used, or two minutes after it was asked to open it ([snap.go](snap.go)). On a Mac that window belongs to the browser and has its icon. The page offers to be installed in the browser, at the person's click ([install.ts](../../ui/install.ts)); the launcher then opens the installed app, with its own name and icon, by the id Chromium gives it, while its pairing with the shell holds: 90 days at most, and until the app starts pairing anew. With something to open, or without that pairing, it opens the open page, which pairs again. Opened by its own icon, the installed app goes to the address without the launcher's proof: while the program isn't running, another account on the computer that answers there could take that pairing. A file or a link opens on what it offers, to install at the person's word.

The shell decides what to start and open ([shell.Open](../../internal/shell/serve.go)), and this program starts it ([programs.go](programs.go)).

**Promises**

- A browser comes only from its system installation path, never from PATH or a registry command.
- No secret is on a command line: the window and the opener get the open page's address alone.
- A window or opener gets the desktop's settings, and none of the shell's, connectors' or agent runtimes' credentials.
- The shell it starts outlives it. On Windows it opens no terminal.
- Why it didn't open is shown, also without a terminal: by the droplet on a Mac, in a message on Windows, and on a Linux desktop with the first of zenity, kdialog and notify-send that is there.
- An update of the Mac app lies beside the one the person named, by the distribution's own name. Opened there, it takes that one's place and name, and the shell that runs steps down unless it has work to finish ([name.go](../../internal/shell/name.go)). Nothing but that app goes. One that only an administrator can remove stays as a folder, `<name> (replaced <time>)`, which opens nothing.
- It opens the same with `open` first in its arguments, as the installers write it in every icon, file type and link.

**Relies on** the shell for the token check, the handover to a newer program and the open page, and on the system's opener for the default browser.

**Doesn't** start a shell for an address other than loopback, or keep a window's profile outside the data folder.

**Proved by** `launcher_test.go` (the browsers, the window's command, no window without a display, the opener, the arguments, and with stand-ins the browsers from the snap store and the message on Linux), [window_test.go](../../internal/shell/window_test.go) in the shell (what opens, and starting the shell), [name_test.go](../../internal/shell/name_test.go) there (an update in the named app's place), and [open.ps1](../windows/open.ps1) on Windows.
