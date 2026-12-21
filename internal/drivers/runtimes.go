// Package drivers starts and follows the generative drivers ytre
// coordinates, and serves the generation name gen with them: each call goes
// to the first driver, in the order the person gave in Settings, that can run
// now. Callers name gen and never learn which driver answered. Its first kind
// is a binary: Claude Code and Codex, each run from the program the person
// gave in Settings.
package drivers

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/matapao/ytre/internal/identity"
)

// Runtime is one agent runtime, by the kind Settings keeps: what it is called
// and how it is connected to the shell. Its program is the path the person
// gives in Settings: ytre looks for none.
type Runtime struct {
	Kind   string
	Name   string
	AddMCP string // how to connect it to the shell as an MCP client (%s = MCP URL)
}

// runtimes are the drivers ytre knows, in the order Settings lists them.
var runtimes = []Runtime{
	{Kind: "claude-code", Name: "Claude Code", AddMCP: "claude mcp add --transport http webapps %s"},
	{Kind: "codex", Name: "Codex", AddMCP: "codex mcp add webapps --url %s"},
}

// Kinds are the drivers ytre knows, by the names Settings keeps.
func Kinds() []string {
	kinds := make([]string, len(runtimes))
	for i, r := range runtimes {
		kinds[i] = r.Kind
	}
	return kinds
}

// known says whether ytre knows a driver of kind.
func known(kind string) bool {
	return slices.ContainsFunc(runtimes, func(r Runtime) bool { return r.Kind == kind })
}

// Name is what the person's Settings call the driver of a kind, or "".
func Name(kind string) string {
	if i := slices.IndexFunc(runtimes, func(r Runtime) bool { return r.Kind == kind }); i >= 0 {
		return runtimes[i].Name
	}
	return ""
}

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
		if !known(d.Kind) || issuer != "" && d.Kind != issuer || Usable(d.Program) != nil {
			continue
		}
		return d, nil
	}
	if issuer != "" {
		return Driver{}, ErrThread
	}
	return Driver{}, ErrNoDriver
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

// ------------------------------------------------------------ report ---

// Report is the program's `runtimes` command: how to use the shell's MCP
// server from each runtime.
func Report(mcpURL string) {
	for _, r := range runtimes {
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

// runQuiet is what the program at p writes when run with args: its own
// command, a short while at most.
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
