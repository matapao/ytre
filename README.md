# ytre

Run web apps on your computer, open them together and share selected apps with a phone or tablet.
ytre keeps each app’s files, data and history on the computer. Integrating AI is optional.

ytre is the outer layer: the interface, and the rules for what an app may do. The inner one, indre, carries the
connections. A distribution is ytre with a name, look and addresses of its own. The first is
[webapps.sh](distributions/webapps.sh/README.md), which people download as WebApps.

## Read from here down

The [principles](principles/README.md) explain the idea, then give the rules. Each folder describes its own part, so
read only as far as you need.

| Part | What it does |
| --- | --- |
| [cmd/ytre](cmd/ytre/README.md) | The program: its commands, and the settings of each |
| [ui](ui/README.md) | The interface in the browser, and what an app’s page may load from it |
| [internal/shell](internal/shell/README.md) | Serves the apps, keeps what each was granted, and shows what waits for the person |
| [internal/web](internal/web/README.md) | What the shell tells a browser, and checks of what a browser sends |
| [internal/gates](internal/gates/README.md) | Holds every call that leaves the computer until it is decided |
| [internal/graph](internal/graph/README.md) | The names that can be called, and the services behind them |
| [internal/resources](internal/resources/README.md) | The instances an app has asked for, such as a session of its own at a connector |
| [internal/names](internal/names/README.md), [internal/stream](internal/stream/README.md) | Live messages between an app’s pages, and a page’s connection where its fetches are encrypted |
| [internal/operations](internal/operations/README.md) | What an app’s pages serve and call, as MCP tools, and the changes they follow |
| [internal/drivers](internal/drivers/README.md) | Starts an agent runtime for a turn and reports what it does |
| [internal/channel](internal/channel/README.md) | Encrypts what passes between a device’s browser and the computer |
| [internal/pagehost](internal/pagehost/README.md), [cmd/pagehost](cmd/pagehost/README.md), [internal/pairpage](internal/pairpage/README.md) | The page a device starts from, the program that serves it, and the page that pairs a device |
| [internal/network](internal/network/README.md) | The Wi-Fi and the hotspot of a computer that runs nothing else |
| [internal/identity](internal/identity/README.md), [distributions](distributions/webapps.sh/README.md) | What a build is called, and where it is found |
| [internal/hubconfig](internal/hubconfig/README.md), [deploy](deploy/README.md) | What each service may say on a hub, and how to set one up |
| [internal/jsonutil](internal/jsonutil/README.md), [internal/textutil](internal/textutil/README.md) | Strict JSON, and short text for display |
| [installers](installers/README.md), [installers/launcher](installers/launcher/README.md), [installers/device](installers/device/README.md) | What people download, the program they open it with, and the browser of a device without a person |
| [.github/workflows](.github/workflows/README.md) | What GitHub checks and builds with each change |

Three tests beside the principles hold for all of it. [principles_test.go](principles/principles_test.go) finds a folder
nobody describes, a link out of the repository and a connection opened past indre's guards.
[kinds_test.go](principles/kinds_test.go) finds a driver named outside `internal/drivers`, and a user agent that is read.
[programs_test.go](principles/programs_test.go) lists the few places where a program is started.

## Guides

- [Using ytre](guides/using/README.md): install it, decide what an app may reach, connect a phone, integrate AI
- [Building an app](guides/building-an-app/README.md)
- [Making a distribution](guides/making-a-distribution/README.md)
- [Making a release](guides/making-a-release/README.md)
- [Running a hub](guides/running-a-hub/README.md)

## Run from source

Use the Go version in [go.mod](go.mod), Node.js 26 or later and pnpm 12. Build the page first so Go embeds it.
Create a `counter` folder with an `index.html` and this `app.json`, and run it with a temporary profile.

```json
{"id":"counter","name":"Counter","version":"1.0.0"}
```

```sh
pnpm install --frozen-lockfile --ignore-scripts && pnpm run build
work=$(mktemp -d)
go build -o "$work/ytre" ./cmd/ytre
"$work/ytre" install -data "$work/data" ./counter
"$work/ytre" serve -data "$work/data" -addr 127.0.0.1:4721
```

Stop with Ctrl+C. The install command trusts its input and needs a stopped profile.
[AGENTS.md](AGENTS.md) has the checks, and the rules for changing anything here.

Report a vulnerability privately under **Security** in this repository on GitHub. [MIT license](LICENSE)
