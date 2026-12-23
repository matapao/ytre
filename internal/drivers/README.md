# drivers

Starts the drivers ytre coordinates for gen and reports what they do. A driver is an agent runtime on the computer, Claude Code or Codex, run from the program at its path in Settings. The person gives the path, or turns the driver on without one: ytre then looks in the folders that installers and package managers use and on PATH, starts nothing, and writes the path it found in Settings ([look.go](look.go)). It looks at no other time, but as it starts with a profile from before that choice, until it has found one. Codex Cloud is Codex working in its maker's cloud: the same program starts the turn there, signed in as the person, and brings back what it says. Claude Code works in its maker's cloud too, by a task the person saved there ([savedtask.go](savedtask.go)).

Each turn goes to the driver the person chose for it, or to the first, in the person's order, whose program is at its path; a session goes on with the driver that started it ([runtimes.go](runtimes.go)). An app names gen and is never told which driver answered: what it calls a session is ytre's own name for it ([session.go](../shell/session.go)), as the driver's ID would tell. The person sees the driver in their own turns.

It also says which MCP servers a driver the person turned on reaches, from the driver's own config: Claude Code's settings file, or what `codex mcp list --json` prints when run from the path in Settings ([servers.go](servers.go)). It starts nothing else to find out, and the shell copies the keys without showing them. It names the files and folders a driver takes settings from in the folder it works in: the shell starts no app's turn where one is, and sets those in its own folders aside. No package outside this one names a driver.

It starts the program headless. The prompt goes in on its input, and its events come out as lines of JSON. ytre sets what the turn needs and nothing more:

| | Claude Code | Codex |
|---|---|---|
| **ytre's MCP server** | in an MCP config file in the run's folder, with the turn's token as a bearer token | by `-c` settings, with the token in an environment variable they name |
| **ytre's tools** | allowed, each call with as long as a turn may last | approved, each call with as long |
| **Instructions and settings in the turn's folder** | left out: only the person's own are read | its `AGENTS.md` files are left out |
| **Files in the turn's folder** | written without asking, by a rule for that folder | written without asking, in its own sandbox: that folder and the temporary ones. On Windows, as the person's config for it says |
| **In a turn that writes no files** | no such rule | its sandbox lets it only read. On Windows, as the person's config for it says |
| **Publishing on its maker's site** | its tools for it are withheld | it has none here |
| **Instructions** | in a file | before the prompt |
| **Model and session** | as asked | as asked |
| **Partial messages** | in the person's own turns, to show a tool as it starts | none |

A turn in the cloud is given no address and no token of this computer. When it has tools, its message names the turn, and the driver reaches them through the AI chat the person connected in the same account ([cloudturns.go](../shell/cloudturns.go)). It starts in an empty folder, with the model and session as asked.

Claude Code can't open a conversation there by itself, but runs the person's saved task, which opens one. It asks before it does, whatever its settings allow. ytre passes the question to the person in Activity, for each new conversation, and says no to anything else it asks. What the person always allows there is for that app and this driver alone. The message then goes with `--cloud`, and so does each later one, with nothing asked. The program brings no answer back: the driver gives it with `turn_answer`, through the AI chat. The model is the saved task's.

Everything else comes from the person's own config for the driver: its permission mode, its other tools and MCP servers. In the shell's own turns, the chat and Creator, Claude Code's permission questions go to the person through the shell. In an app's turn nobody answers them, so Claude Code refuses what would need an answer. The arguments are in `args` in [headless.go](headless.go).

**Promises**

- A turn starts only a program at the absolute path in Settings, of a file that is there. It runs with that program's folder first on its PATH, so a driver npm installed finds the node beside it, however ytre was opened. On Windows, a program it names is never taken from the turn's folder.
- A Codex Cloud turn whose program loses its connection stays open: ytre waits while the conversation still works there, then resumes it and asks for the rest ([cloudrun.go](cloudrun.go)). A message sent to one that still works waits the same way. A program that fails in another way, as with no network, is tried again for about five minutes, and then the turn ends as failed.
- The turn's token is never on the command line, and is in the environment only of the driver that reads it there. The run's files are in ytre's data folder, and go with the run.
- What a turn's program started in its process group ends with it, also after a turn that ended well: a command left in the background goes on no longer than the turn. Stopping a turn asks the group to end, and ends what is left of it once the program itself has ended, five seconds later at most. Commands the program put in groups of their own are for the program to end, which it can when it is asked. A turn ends up to five seconds after its program while something else keeps the program's output open. On Windows, everything it started is in one Job Object, which ends at once.
- No window opens on Windows.
- What starts a turn in the cloud works in an empty folder, with no token in its environment, and sends the message alone. The program that begins a saved task also gets a token for one tool, which asks the person.
- A model or session is a plain ID, never a flag. On Windows, arguments `cmd.exe` would interpret are refused.
- An error says what failed, never which driver, and that the program is too old where it didn't know an option ytre gave it. Why a driver can't start may tell which one it is, and is marked as for the person: they read it in their own turn, or in Activity, where an app's turn sends them. The last a program said of itself as it failed comes beside the error, for the person's own turns alone.
- What an app sees of a turn is one line at a time: what the driver says, which of the turn's own tools it uses, or that it runs a command or uses another tool, in the same words from every driver. The person sees records made for display, the first naming the driver, without reasoning, and commands that seem to have credentials are hidden.

**Relies on** the shell for the turn's token, the folder it works in and the person's order, and on the gates for every call the turn makes on ytre's MCP server.

**Doesn't**

- install a driver, or read or keep its sign-in;
- promise a sandbox: a driver's built-in tools run as the person's account on the computer, under the limits the driver itself and the person's config for it set;
- check how a driver started;
- keep a call going that the program gives up: some earlier versions end one that has been silent for five minutes, however long they are told to wait;
- promise that a turn stopped here stops in the cloud at once: its tools do;
- notice when a conversation begun by a saved task ends without its answer: the turn waits until it is stopped or its time is up;
- make, change or delete the saved task.

**Proved by** `headless_test.go` (arguments, token, input, files), `cloudrun_test.go` (a connection lost in the middle of a turn in the cloud), `savedtask_test.go` (the saved task: its start, message and answer), `look_test.go` (where a program is found), `pick_test.go` (the order), `servers_test.go` (what a driver reaches), [kinds_test.go](../../kinds_test.go) at the root (no driver named outside this package), `stream_test.go` (completion, errors), `progress_test.go`, `subagents_test.go`, `command_test.go` (the program's folder on PATH, what ends with it), `command_privacy_test.go`, `command_windows_test.go` (no window, nothing run from the turn's folder) and `../shell/cloudturns_test.go` (what goes along to the cloud, and what an app hears of why its turn couldn't start). A fake plays the driver. Signed-in drivers are tried by hand.
