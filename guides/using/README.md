# Using ytre

## Install and open

Install a distribution, such as [WebApps from webapps.sh](../../distributions/webapps.sh/README.md), or
[run ytre from source](../../README.md#run-from-source). An installed one opens in its own window when possible.
Otherwise, it opens in your default browser. The first time, it asks what you
want to call it, and its icon on the computer takes that name. You can change it in **Settings**.

The window uses a separate profile in an installed Chrome, Edge, Chromium, Brave or Vivaldi.
On a Mac, choose **Install** in it to give it its own icon in the Dock; it opens that way from then on.
To open a regular tab, run its launcher with `-browser`. Closing the window leaves the service running.

The program signs its window in through a page in the data folder that only your computer account can read.
Use separate accounts on a shared computer. Any other browser shows a code: open **Settings → Other devices →
Pair a browser** in an existing window and enter the code within five minutes. Only enter a code from your own
browser.

To update, finish active tasks and run the new installer. On a Mac, drag the new app to Applications and open it there:
if you named the one you have, the new one takes its place and name. The setup for Windows stops if ytre still runs, also
without a window: restart Windows, and run it before you open ytre. The Microsoft Store updates what it installed. Keep
the data folder. Browser storage stays with the profile that created it.

To remove ytre, drag it to the Trash on a Mac, uninstall it in the settings of Windows, or run its Linux installer with
`--uninstall`. The data folder stays, with your web apps in it, until you delete it.

## The home screen

- **Add a web app** lists the apps the distribution offers. You can also paste an install link, or choose or drop a
  `.webapp` file, a ZIP, a folder or an HTML page. One that was no web app is named after its page, and what may stop it
  from working is shown before you add it. Check the source and network access before installing. Choose **Keep both** to
  preserve an existing app when the new one comes from another source. Replacing it clears its data, history and grants.
- **Side by side** opens two to four apps, the same one more than once too. Choose them, and drag them in the picture
  to where each goes. **Save together** keeps the layout as one tile. While they are open, drag the lines between them,
  or press the round handle to move an app, turn it, close it, add another or lay them out otherwise.
  **Back** follows the current history. **All web apps** returns home. In an installed window on a small screen, and
  in a tab in full screen, both are behind the handle at the left edge.
- **Creator** edits HTML, CSS and JavaScript. Save to preview and restore earlier versions in **History**.
  **Back to the list** leads to the other apps in Creator, and the cross closes it. **More** has the lock, a copy,
  approvals, storage and sharing. While an app is locked, Creator says so and has **Unlock**. Its files can’t be opened there until then.
  Use **Edit** on the home to open an app in Creator. **Delete web app** permanently removes its data and history.
- **Storage**, under **More** in Creator, also keeps a web app and what you saved in it in a folder you choose, such as on a disk or in
  your cloud, after each change. The newest 100 from each computer stay. Bring one back from there; one from another
  computer, or from before the web app was deleted or replaced, comes back as a copy. They are not encrypted. If one
  can’t be made, **Activity** says why, and ytre tries again every ten minutes.
- **Assistant** can arrange the screen. In a split, choose one pane to use that app’s registered
  actions. Review each action before it runs. Creator has a separate conversation for editing files.
- When an open app’s code changes, it loads again by itself. If you have used it since it loaded, choose
  **Show the new version** when it suits you. **Live preview** loads every change at once.
- **New** makes one of two kinds. A **Web app** has its own code and can save data. A **View** is a light page
  with text, figures, tables and charts. It has no code and no network access.
- For a **View**, say what it should show and pick the sources to use. **Assistant** gets the content and lists its
  sources in the View. You can also write one yourself, with text alone. Check the numbers against the sources
  before you rely on them.
- A **source** is an open web address with data, without a key or sign-in. Add one under **New** or
  **Settings → Connectors**, where you can also rename it, turn it off or remove it. [What it may do](#decide-what-an-app-may-reach)
  is below. For a **Web app**, the sources you pick go into your first message to Creator.
- A View lasts until the tab closes or reloads. **Save View** keeps it on this computer, as a picture under **Views**.
  Open it alone or side by side with apps. A layout with a View can’t be saved. **Convert to web app** makes an app
  with the content in `view.json` and the code that draws it.
- **Activity** shows work in progress, questions and requests for approval.
- Closing the window does not stop work in Creator. Open the web app in Creator again to see its last conversation, for
  as long as ytre keeps running and has room for it.

A new profile starts with your apps and **Add a web app** only. Turn on Creator under **Settings → Creator and AI**.
**New** comes with Creator or an agent runtime. Requests that wait for approval always show.

## Integrate AI

Apps work without AI, and a new profile has none. To use it, turn on an agent runtime under
**Settings → Creator and AI**. ytre finds its program in the usual places and shows the path, which you can change. If
it is somewhere else, give the full path. ytre coordinates agent runtimes that are installed and signed in on the
computer, and installs none. It supports two, Claude Code and Codex. With both
on, you choose who answers a new conversation, above its text field, and the conversation goes on with that one. A task
an app starts goes to the first one that is on and has its program, in the order shown; **Use first** moves one to the top. With one on, **Assistant** works, **Conversation**
in Creator can edit files, and an app can delegate a task.

Codex can also work in its maker's cloud, on the account Codex is signed in to. Turn on **Codex Cloud**; the Codex
program on the computer starts it, and you are told if it is too old. To use your apps and files it needs an AI chat from the same account, connected under
**Other devices** with **Take part in ytre's tasks** on. The computer has to be on, as the conversation, the apps and
their data stay there. What a task is given is read in that cloud.

Claude Code can do the same. At claude.ai/code/routines, save a task with ytre's connector and no other, with a text such
as: "ytre starts this task for a conversation. The messages come next. Until the first one, answer only: ready." Turn its
schedule off. Then give the link to it under **Claude Code in the cloud** and turn that on. ytre asks you, in
**Activity**, before each new conversation there, and waits nearly five minutes for your answer. **Always allow…**
holds for the app that asked, and no other.

In ChatGPT, the app's **Permissions** decide what Codex may use in the cloud, where nobody is there to approve. It
refuses what it would ask about.

An agent runtime keeps the permissions your user has on the computer. ytre provides no OS sandbox.
It reads, edits and writes files in the folder a task works in without asking. Codex on Windows does so
only if its own settings allow it. In your own conversations Claude Code asks you
before what needs approval elsewhere. Codex asks nothing, and does what its own sandbox allows.
An AI chat in a browser can be connected under **Other devices**, to make and change the apps you choose. Each change
it asks for waits in **Activity** for up to an hour, with what it does to the files, and is made once you approve it.
**Always allow…** holds for that chat, that app and that kind of change.
[drivers](../../internal/drivers/README.md) says what ytre asks of each runtime.

An agent runtime you start yourself can use ytre’s tools as well. On the command line, `ytre runtimes` prints the command
that adds them to each one, and says where its key is.

## Use a Raspberry Pi

The card is for a Raspberry Pi 3, 4, 400, 5 or 500, which then runs ytre and nothing else. Use a memory card of 8 GB or more.
Everything on it is replaced. A newer version comes the same way, without the web apps and data of the old card.

1. In Raspberry Pi Imager, choose the model, then **Use custom** and the downloaded `.img.xz` file, then the card. Its
   other settings have no effect.
2. Put the card in the Raspberry Pi and turn it on, with no earlier card connected: either could start. With a screen,
   scan the code it shows, or fill in the form there. Without one, join the open hotspot that has the program's name.
   The setup page opens, or you open `10.42.0.1`.
3. Choose your Wi-Fi network, the network cable or **Only its own hotspot**. Write down the computer's password. It is
   for managing the computer and for its hotspot. Choose whether online AI chats may reach it, and choose **Next**.
4. Do what the page says next. The address it gives asks for the computer's password, and makes the device that has
   it the one that manages the computer. On your own network, the device installs the computer's certificate first.

That device adds web apps, answers requests, pairs other devices and has the settings. Creator, Assistant and connectors
are on the Raspberry Pi's own screen alone. The device manages the computer until it is forgotten or hasn't been used
for 30 days. When no device manages it, the next one that gives the password does. Everyone who joins the hotspot has
that password. The screen asks for none: anyone who is at it can do all this.

**Settings → Network** changes the network and the password. If the network is gone for a minute, the hotspot opens with the
computer's password, and the same page takes another network. The old one is tried again every five minutes while no
one uses the page. With **Only its own hotspot**, a cable connected to the Raspberry Pi gives its devices internet. The
device that sets it up gives it the time.

To start over, put an empty file named `start-over` on the card from another computer. The network, the password, every
device and every AI chat are forgotten, and your apps are kept. What was saved in the last ten seconds is lost if the
power is cut. If the data on the card can't be read, the Raspberry Pi restarts again and again. Starting over then
removes your apps too.

## Decide what an app may reach

Each installation has its own browser origin and token. A graph describes the tools an app can use and the
services behind them. **Settings → Connectors** has the services an app may use in a task it gives Claude Code
or Codex: those you add, and those an app brings. Add one by the address of its MCP server, and choose the apps
that may use it. For a service with another kind of API, describe it to **Assistant**, which adds it for you to
turn on.

| Path | What to review |
| --- | --- |
| Source you added | Assistant and Creator read the address and those under it without asking, as many times as they need. Each read is logged. A question sent to it waits for approval, which you can give for good. |
| Any other address, for Assistant and Creator | Your agent runtime’s own web access and permissions apply. |
| Connector you share with an app | The outbox holds each request for approval, and the inbox each reply. |
| Connector of the app’s own | The outbox and the inbox hold these the same way. The app can suggest what needs no approval, but you decide. |
| Page network access | Review the method and host before saving or installing. Calls to an approved URL bypass the outbox. |
| External chat over MCP | Choose which apps the chat can edit. Permission to create apps is separate. The editing tools expose code and history. The inbox holds each change for approval. Changed code runs with the app’s existing access. |

An app’s rules apply only to its own tools. The owner controls access to shared connectors.
**Always allow** keeps your answer as a rule, in `rules.json` in the data folder. **Settings → Approvals** lists the
rules, and takes one back. An app's own rules go when you delete the app.
A call on a shared connector waits under **Waiting for you** on the computer. The app’s page can stop it, never approve it.
Stopping a task cancels its waiting calls. `log.jsonl` in the data folder says who asked, for what, what was decided
and how the call ended. It leaves out what a call carried.
Sharing a connector separates requests and approvals by installation. The service still sees the
same account. Use separate accounts to keep records apart at that service.
Enter keys in **Settings**. Sign in to a service on the computer ytre runs on, not on a paired device: the service
sends you back to that computer.
Keep the local data folder and backups private. They contain credentials.
Only install code you trust. Browser restrictions leave some ways to send data, including navigation
and WebRTC. Once you have clicked in an app, most browsers also let its page fill the screen, open windows, or
replace the whole window with a page that looks like ytre. Such a page has none of your access and can approve
nothing, but it gets what you type in it.

## Connect another device

In **Settings → Other devices**, choose a connection. Both start off. **Details**, under them, has
what each means for the connection.

- **Direct** uses Wi-Fi, a hotspot or a private VPN. Choose **Download certificate** on the computer, send the file to
  the device, for example with AirDrop, and install it there. Compare the full SHA-256 fingerprint on both screens
  first. On iPhone and iPad, also turn it on under **Settings → General → About → Certificate Trust Settings**. Never
  bypass a certificate warning: web apps don't open that way, so the device can't pair until it trusts the certificate.
- **Hub** works away from home. On a hub with `-wrap`, the device's browser encrypts what it sends for your computer,
  and the gateway and the hub can't read it. On one without, the connection's TLS ends on your computer.

For standard AI chat connections, the gateway decrypts the stream in memory and encrypts it again
before forwarding it through the hub. It does not parse the messages. The chat provider’s retention
policy applies.

Choose **Add device**, select the apps and scan the QR code. The same window then asks for the number
the device shows. Change its access or choose **Forget** there at any time.

On a phone, add the page to the home screen from the browser's menu once your apps show, and it opens as an app with
the same access. If it says that the device isn't connected, choose **Add device** on the computer and
**Scan the QR code** in the app. With **Direct**, type the letters under the QR code instead.

Some apps show a code of their own, for phones that join or steer them. The first time, ytre asks whether phones may
join that app. After **Let them join**, a device that scans the code opens the app at once, with no name, approval or
certificate: that app only, for a day. Anyone who sees the code within about ten minutes can do so. It can't run the
app’s tasks with AI or answer what waits for you. **Let devices in when they scan**, under **Other devices**, has the
apps you said yes to, and turns each on and off. The devices are listed under **Devices**, where **Forget** removes one.

- On the same Wi-Fi, network or VPN as the computer, the device needs neither **Direct**, **Hub** nor the internet. It gets
  the app's pages over HTTP, so its browser may say that the page isn't secure. What the pages send each other is encrypted,
  with a key that is in the code. Someone who can change the traffic on the network could change the page as it loads. The
  device can't read what the app has saved, and steering by tilting it doesn't work.
- With **Hub** on, on a hub with `-wrap`, the sheet has another code, for a device anywhere. The device needs nothing
  installed, and encrypts what it sends as a paired one does. Both need the internet.

**Works offline** stores an app's files on the device, so it opens while your computer is off or out of reach. It is
off until you choose an app, suits apps that don't need the computer, and works with **Direct** and **Hub**. Once a mark shows on the app's icon, its files
are there. An app of more than 100 MB or 2,000 files can't be kept, and one that grows past that no longer is.
**Forget** removes them when the device next reaches your computer, and can't remove them from one that is
offline. The device's browser may remove them itself, and a private window keeps none.

**Share read-only** gives a guest one saved View. Each device keeps its own layouts.
Saving a layout grants no app access.

On a public display, scan the steering QR and compare the six digits before choosing **Allow**.
The phone controls the display. **Disconnect phones** ends steering.

## Run a device without a person

A computer with no screen can keep web apps open, to answer requests to them while no one is there. On Debian 13,
install `chromium-headless-shell`, and the files in [installers/device](../../installers/device/README.md):
`ytre-device.service` in `/etc/systemd/system`, `ytre-device-open` in `/usr/libexec`, and `ytre-device.conf` in
`/usr/lib/sysusers.d`. Then:

1. Run `sudo systemd-sysusers` and `sudo install -d -o ytre-device -g ytre-device -m 0700 /var/lib/ytre-device`.
2. In **Settings → Other devices**, choose **Add device**, its web apps, those to keep open, and **No one will be at
   it**, with its name.
3. Run `sudo -u ytre-device sh -c 'umask 077; cat >/var/lib/ytre-device/ticket'`, paste the two lines the window
   shows, and press Ctrl-D. The link works once, until the time the window gives.
4. Run `sudo systemctl enable --now ytre-device`.
