// Package drivers starts and follows the generative drivers ytre
// coordinates, and serves the generation name gen with them: each call goes
// to the first driver, in the order the person gave in Settings, that can run
// now. Callers name gen and never learn which driver answered. Its first kind
// is a binary: Claude Code and Codex, each run from the program the person
// gave in Settings.
package drivers

// A runtime is also one more client kind of the graph: behind a node it is
// handed the input as a prompt and its final answer comes back, like any
// other client. What a runtime does while it works (its own tools, its own
// model provider) is governed by the runtime's own settings; the shell
// governs what goes in (the outbox) and what comes out (the inbox). A runtime
// can also use the graph itself, as an MCP client: then each of its calls is
// gated too.

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/matapao/ytre/internal/identity"
)

// Runtime is one agent runtime: what it is called and how it runs headless.
// Its program is the path the person gives in Settings: ytre looks for none.
type Runtime struct {
	Name   string
	AddMCP string // how to connect it to the shell as an MCP client (%s = MCP URL)
	// Headless runs one prompt (read from stdin) and prints the final answer.
	Headless []string
}

var runtimes = map[string]Runtime{
	"claude": {Name: "Claude Code",
		AddMCP:   "claude mcp add --transport http webapps %s",
		Headless: []string{"-p", "--output-format", "text"}},
	"codex": {Name: "Codex",
		AddMCP:   "codex mcp add webapps --url %s",
		Headless: []string{"exec", "--skip-git-repo-check", "-"}},
}

// Kinds are the drivers ytre knows, by the names Settings keeps.
func Kinds() []string { return []string{"claude-code", "codex"} }

// kinds is the runtime of each kind.
var kinds = map[string]string{"claude-code": "claude", "codex": "codex"}

// Name is what the person's Settings call the driver of a kind, or "".
func Name(kind string) string { return runtimes[kinds[kind]].Name }

// Driver is one driver as the person set it up in Settings: its kind, and
// the path of its program.
type Driver struct {
	Kind    string
	Program string
}

// Prompts says whether the driver asks a permission tool (Headless) before
// it uses one of its own tools.
func (d Driver) Prompts() bool { return d.Kind == "claude-code" }

// ErrNoDriver is a gen call no driver can serve now.
var ErrNoDriver = errors.New("no driver in Settings is on with a program at its path")

// ErrThread is a session whose driver can't go on with it now.
var ErrThread = errors.New("the driver of this thread is off or has no program at its path in Settings")

// Pick is the driver of order that serves a gen call: the first that can run
// now, or, to go on in a session, the one of the kind that issued it.
func Pick(order []Driver, issuer string) (Driver, error) {
	for _, d := range order {
		if _, ok := kinds[d.Kind]; !ok || issuer != "" && d.Kind != issuer || Usable(d.Program) != nil {
			continue
		}
		return d, nil
	}
	if issuer != "" {
		return Driver{}, ErrThread
	}
	return Driver{}, ErrNoDriver
}

// Lookup is the runtime of a key: claude or codex.
func Lookup(key string) (Runtime, bool) {
	r, ok := runtimes[key]
	return r, ok
}

// Usable says why the program at p can't be run, or nil: a path the person
// gave, absolute, of a file that is there. Nothing more is checked.
func Usable(p string) error {
	if p == "" {
		return errors.New("no program is set for it in Settings")
	}
	if !filepath.IsAbs(p) {
		return errors.New("its program's path in Settings isn't a full path")
	}
	if fi, err := os.Stat(p); err != nil || fi.IsDir() {
		return errors.New("there's no program at its path in Settings")
	}
	return nil
}

// Output is what the runtime's program at p writes when run with args: its
// own command, a short while at most.
func (r Runtime) Output(ctx context.Context, p string, args ...string) (string, error) {
	return runQuiet(ctx, p, args...)
}

// ------------------------------------------------------------ report ---

// Report is the program's `runtimes` command: how to use the shell's MCP
// server from each runtime.
func Report(mcpURL string) {
	for _, key := range []string{"claude", "codex"} {
		r := runtimes[key]
		fmt.Printf("%s\n%s\n", r.Name, r.mcpSetup(mcpURL))
	}
}

func (r Runtime) mcpSetup(address string) string {
	u, err := url.Parse(address)
	if err != nil || u.Hostname() == "" || u.Path != "/mcp" || (u.Scheme != "http" && u.Scheme != "https") {
		return identity.Say("  Supply the local {product} /mcp address to see the setup command.")
	}
	return fmt.Sprintf("  use the graph from it:  "+r.AddMCP+"\n", u.Scheme+"://"+u.Host+"/mcp") +
		identity.Say("  Bearer authentication is required. In this client's secret settings, use a separate line from mcp-tokens in the {product} data folder. Keep the token private.")
}

func runQuiet(ctx context.Context, p string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd, err := Command(ctx, "", p, args...)
	if err != nil {
		return "", err
	}
	// Diagnostics from a failed probe are private, even if the command
	// printed them to stdout. Do not retain stderr on an ExitError either.
	var out strings.Builder
	cmd.Stdout = &out
	if err := Run(cmd); err != nil {
		return "", fmt.Errorf("runtime command failed")
	}
	return out.String(), nil
}
