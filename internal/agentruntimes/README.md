# agentruntimes

Coordinates the agent runtimes on the computer, Claude Code and Codex: finds them, asks whether they are signed in, starts one for a turn and reports what it does.

It starts each vendor's own program, installed and signed in by the person. The prompt goes in on its input, and its events come out as lines of JSON.

## What each turn asks for

| | Claude Code | Codex |
|---|---|---|
| **The owner's chat** | the person's own setup, with the shell's MCP server added | the person's own setup, with the shell's MCP server added and ChatGPT's Pages and Sites off |
| **The maker of an app** | as the chat, without settings from the app's folder | as the chat |
| **An app's turn** | the user's settings, the `default` permission mode, only the shell's MCP server, its tools allowed | no user configuration, a read-only sandbox, no approval questions, web search from its cache, ChatGPT's apps off, the shell's tools approved |
| **A choice or an action** | as an app's turn, without built-in tools, slash commands or a saved session | as an app's turn, without the shell, browser, web search and other built-in tools, and without a saved session |

In the first two, Claude Code's permission questions go to the person through the shell. It isn't asked about showing a View or reading the person's sources, which the shell checks itself, or about the folder where a long answer from a source is kept for the turn. In an app's turn nobody answers them, so Claude Code refuses what would need an answer. What the user's own rules for Claude Code allow is still allowed. The arguments are in `args` in [headless.go](headless.go).

**Promises**

- An app's turn goes on only if Claude Code reports that it started as asked: the permission mode, no MCP server but the shell's, and, where built-in tools are left out, none of them. Otherwise it is stopped before the model's first answer ([started.go](started.go)).
- An app's turn gets a short list of environment variables and the sign-in of its own runtime.
- Git, when a runtime asks it what changed, ignores a repository made of the app's own files.
- Stopping a turn ends everything it started.
- No window opens on Windows.
- A model or session is a plain ID, never a flag. On Windows, arguments `cmd.exe` would interpret are refused.
- What an app sees of a turn is one line at a time. The owner sees records made for display, without reasoning, and commands that seem to have credentials are hidden.

**Relies on** the shell for the MCP server each turn gets and for the folder it works in, and on the gates for every call the turn makes there.

**Doesn't**

- install a runtime, or read or keep its sign-in;
- promise a sandbox: a runtime's built-in tools run as the person's account on the computer, under the limits the runtime itself sets;
- ask for a sandbox or a permission mode in the owner's chat and the maker of an app, where they are the person's settings;
- check how Codex started: it reports only its session.

**Proved by** `headless_test.go` (arguments, input, environment, completion), `started_test.go` (the report), `stream_test.go`, `progress_test.go`, `command_privacy_test.go`, `command_windows_test.go` and `children_test.go`. A stand-in plays the runtime. Signed-in runtimes are tried by hand.
