# cmd/ytre

The program. [main.go](main.go) reads a command and its settings, and hands over to the part that does it.

| Command | What it does |
| --- | --- |
| `serve`, also with no command | Serves the apps on this computer ([internal/shell](../../internal/shell/README.md)) |
| `install` | Installs an app from a folder, a package or an address |
| `runtimes` | Says how each agent runtime uses the MCP server ([internal/drivers](../../internal/drivers/README.md)) |
| `remote join` | Keeps a hub and this computer's credentials for it |
| `gateway`, `enroll-service` | Two of a hub's services ([running a hub](../../guides/running-a-hub/README.md)) |

Each says its settings with `-h`. With `-stdio`, `serve` also answers MCP on its input and output, for a client that starts the program itself.

`open` is there for links from versions before the [launcher](../../installers/launcher/README.md), and only says so.

**Doesn't** start a window, a browser or a copy of itself. A distribution gives the program its own name ([internal/identity](../../internal/identity/README.md)).

**Proved by** `main_test.go`: settings before and after an argument, a gateway with incomplete settings, and that a service ends when the hub has closed its connection for good.
