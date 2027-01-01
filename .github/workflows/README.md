# workflows

What GitHub runs on this repository. [AGENTS.md](../../AGENTS.md) has the checks to run on a computer, and the rules for a workflow.

| Workflow | When | What |
|---|---|---|
| [checks.yml](checks.yml) | `main` and each pull request | formatting, vet and lint; the page's compiled files and its tests; the Go tests on Linux and Windows, x64 and arm64; the [runtime check](../../installers/device/README.md) in Debian's browser; the [hub's](../../deploy/README.md) settings in Debian's HAProxy |
| [security.yml](security.yml) | `main`, each pull request and daily | secrets in any commit, and the workflows. The daily run, and one started by hand, also look for known vulnerabilities and by Semgrep's rules |
| [dependency-review.yml](dependency-review.yml) | each pull request | the dependencies it changes, against GitHub's advisories |
| [installers.yml](installers.yml) | `main`, each pull request and a version's tag | the [installers](../../installers/README.md) for Windows and Linux: builds, installs, runs, updates and removes them. A tag also makes a draft release of them. They have no hub to join, and [making a release](../../guides/making-a-release/README.md) says what completes the draft |
| [msix.yml](msix.yml) | a pull request that touches its files, or the parts of the program it relies on | the [Windows package](../../installers/msix/README.md) |
| [scorecard.yml](scorecard.yml) | `main` and weekly | how the repository guards what it is built from, as code scanning results |

All but dependency-review can also be started by hand.

**Promises**

- No download is published. What a run builds can be fetched from it for 7 days by anyone signed in to GitHub, and a release is a draft until the owner publishes it.
- No job has a secret but the token GitHub makes for its run, with only the permissions it needs.
- Each action is named by its full commit, and each job has a time limit.
- Nothing is built for macOS. That download is made and signed on a Mac.

**Proved by** zizmor, which `security.yml` runs on every workflow, for the permissions and the actions. The rest is reviewed by people.
