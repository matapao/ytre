package drivers

// A binary driver's turn: ytre starts the program the person gave in
// Settings, headless, with the context on stdin and its events as JSON lines
// on stdout. ytre sets what the turn needs and nothing more: its MCP server on
// loopback, with the turn's token in a header Claude Code reads from the run's
// MCP config file, or in an environment variable Codex is told the name of, so
// the token never appears on the command line; ytre's tools allowed without
// asking, and waited for as long as the turn may last; its permission tool,
// instructions, model and session. Everything else comes from the person's own
// config for the driver, and none of it from the folder the turn works in,
// which an app or an earlier turn may have written. The run's files are in
// ytre's data folder (Files), and go with the run.

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/matapao/ytre/internal/identity"
	"github.com/matapao/ytre/internal/textutil"
)

// TurnLife is the longest a turn runs, and so the longest a driver waits for
// one of ytre's tools: ytre itself says when nobody answers.
const TurnLife = 3 * time.Hour

// TokenVariable is the environment variable Codex finds the turn's token in.
const TokenVariable = "YTRE_TURN_TOKEN" //nolint:gosec // G101: the name of the variable, not a credential

// hosted is Claude Code's own ways to publish a page on its maker's site: a turn's
// work stays on this computer.
const hosted = "Artifact,mcp__claude-artifacts"

// Headless is one headless run of a runtime, for a turn or an ask of one.
type Headless struct {
	Driver       Driver // the one Pick chose
	Dir          string // the folder it works in
	Edits        bool   // it may write files in Dir without asking
	Files        string // a folder in ytre's data for the run's own files
	Prompt       string
	Instructions []string
	Session      string // the session it goes on in, or ""
	Model        string
	MCPURL       string        // ytre's MCP server on loopback: http://127.0.0.1:<port>/mcp
	Token        string        // the turn's token there; for a cloud run, the turn as the person's AI chat names it, or "" with no tools
	StartToken   string        // for a driver that begins by a saved task: the token for the PermissionTool alone
	Answers      <-chan string // and where its answer comes, as the person's AI chat gives it
	// PermissionTool: the MCP tool that answers Claude Code's permission questions, or "".
	PermissionTool string
	OnSession      func(id string)      // told its session, as it starts
	OnActivity     func(text string)    // told what it does, a line at a time
	OnProgress     func(map[string]any) // records made for display, in place of OnActivity
}

// Result is how a headless run ended.
type Result struct {
	OK        bool
	Text, Err string
	Private   bool // Err, why the driver can't start, tells which one it is: for the person, no app
	// Said is the last the program said of itself, where it ended without
	// saying how the turn did. It names the driver and may hold private
	// details: it is for the person, in a turn of their own.
	Said string

	lost  bool // the program ended so, for a reason that may pass
	began bool // the turn had begun by then
}

// tooOld is what a program says of an option it is too old to know.
var tooOld = regexp.MustCompile(`(?m)^error: (?:unknown option|unexpected argument) '-`)

// after is res with the last its program said of itself, and what that tells
// everyone: that the program is too old.
func (res Result) after(said *lastBytes) Result {
	res.Said = strings.TrimSpace(strings.ToValidUTF8(string(said.b), ""))
	if tooOld.MatchString(res.Said) {
		res.Err, res.Private, res.lost = "The driver's program is too old for this. Update it.", false, false
	}
	return res
}

// lastBytes keeps the last of what is written to it.
type lastBytes struct{ b []byte }

func (l *lastBytes) Write(p []byte) (int, error) {
	l.b = append(l.b, p...)
	if over := len(l.b) - 4096; over > 0 {
		l.b = append([]byte(nil), l.b[over:]...)
	}
	return len(p), nil
}

// args is how ytre starts each runtime headless for a turn: its program's
// arguments, the context on stdin, its events as JSON lines. files is the
// run's folder for what the runtime reads from a file. What has quotes or
// many lines goes in a file, so the arguments pass any launcher unchanged,
// npm's .cmd ones on Windows too.
func (h Headless) args(files string) ([]string, error) {
	for _, v := range []string{h.Model, h.Session} {
		if v != "" && !plainID.MatchString(v) {
			return nil, errors.New("invalid model or session")
		}
	}
	switch h.Driver.Kind {
	case "codex-cloud":
		args := []string{"exec", "--cloud", "--json", "--skip-git-repo-check"}
		if h.Model != "" {
			args = append(args, "-m", h.Model)
		}
		if h.Session != "" {
			args = append(args, "resume", h.Session)
		}
		return append(args, "-"), nil
	case "codex":
		// A value -c can't read as TOML is a string: the address and the names, unquoted.
		args := []string{"exec", "--json", "--skip-git-repo-check",
			"-c", "mcp_servers.webapps.url=" + h.MCPURL,
			"-c", "mcp_servers.webapps.bearer_token_env_var=" + TokenVariable,
			"-c", "mcp_servers.webapps.default_tools_approval_mode=approve",
			"-c", "mcp_servers.webapps.tool_timeout_sec=" + strconv.Itoa(int(TurnLife.Seconds())),
			"-c", "project_doc_max_bytes=0"} // no AGENTS.md of the folder's
		if runtime.GOOS != "windows" {
			// Its own sandbox confines what it writes to the folder and the temporary ones, or to nothing. On Windows
			// that sandbox runs no command until the person has chosen its kind, so there their own config decides.
			sandbox := "read-only"
			if h.Edits {
				sandbox = "workspace-write"
			}
			args = append(args, "-s", sandbox)
		}
		if h.Model != "" {
			args = append(args, "-m", h.Model)
		}
		if h.Session != "" {
			args = append(args, "resume", h.Session)
		}
		return append(args, "-"), nil
	default:
		mcpFile := filepath.Join(files, "mcp.json")
		if err := os.WriteFile(mcpFile, h.mcpConfig(h.Token), 0o600); err != nil {
			return nil, err
		}
		// The person's own settings: no CLAUDE.md, .claude or .mcp.json of the folder's.
		args := []string{"-p", "--output-format", "stream-json", "--verbose", "--setting-sources", "user", "--mcp-config", mcpFile, "--allowedTools", "mcp__webapps"}
		if h.Edits {
			args = append(args, "Edit(./**)") // every tool of its own that writes files, in the folder it works in
		}
		args = append(args, "--disallowedTools", hosted)
		if h.PermissionTool != "" {
			args = append(args, "--permission-prompt-tool", h.PermissionTool)
		}
		if h.OnProgress != nil {
			// A tool's input can take minutes to write: the person sees it start.
			args = append(args, "--include-partial-messages")
		}
		if len(h.Instructions) > 0 {
			instructions := filepath.Join(files, "instructions.md")
			if err := os.WriteFile(instructions, []byte(strings.Join(h.Instructions, "\n\n")), 0o600); err != nil {
				return nil, err
			}
			args = append(args, "--append-system-prompt-file", instructions)
		}
		if h.Model != "" {
			args = append(args, "--model", h.Model)
		}
		if h.Session != "" {
			args = append(args, "--resume", h.Session)
		}
		return args, nil
	}
}

// mcpConfig is Claude Code's MCP config with ytre's server, for token.
func (h Headless) mcpConfig(token string) []byte {
	server := map[string]any{"type": "http", "url": h.MCPURL, "headers": map[string]string{"Authorization": "Bearer " + token},
		"timeout": TurnLife.Milliseconds()}
	cfg, _ := json.Marshal(map[string]any{"mcpServers": map[string]any{"webapps": server}})
	return cfg
}

// Run runs the runtime to its end, telling what it does as it goes.
func (h Headless) Run(ctx context.Context) Result {
	return h.run(ctx, 64<<20)
}

func (h Headless) input() string {
	// Codex has no file for instructions: they go before the prompt, each run, as Claude Code reads its file each run.
	var before []string
	if ProgramOf(h.Driver.Kind) == "codex" || Cloud(h.Driver.Kind) {
		before = h.Instructions
	}
	if Cloud(h.Driver.Kind) && h.Token != "" {
		// No MCP server can be named for a cloud run: it has those of the
		// person's account there, and is told which turn it is in.
		answer := ""
		if Saved(h.Driver.Kind) {
			answer = " Give your answer with turn_answer: nothing else said here is read."
		}
		before = append([]string{identity.Say("This message comes from {product}. Its tools for this message are behind the connected {product} app: "+
			"turn_tools lists them and says which of turn_read, turn_call and turn_change calls each, all with turn ") + h.Token + "." + answer}, before...)
	}
	return strings.Join(append(slices.Clone(before), h.Prompt), "\n\n")
}

func (h Headless) run(ctx context.Context, maxEvent int) Result {
	if !known(h.Driver.Kind) {
		return Result{Err: "Unknown driver"}
	}
	if err := h.Driver.Ready(); err != nil {
		return Result{Err: "The driver can't start: " + err.Error(), Private: true}
	}
	files, err := os.MkdirTemp(h.Files, "run-")
	if err != nil {
		return Result{Err: "Could not create the driver's folder"}
	}
	defer func() { _ = os.RemoveAll(files) }()
	if Saved(h.Driver.Kind) {
		if h.Session != "" && !plainID.MatchString(h.Session) {
			return Result{Err: "Could not prepare the driver's settings"}
		}
		return h.runSaved(ctx, files)
	}
	if Cloud(h.Driver.Kind) {
		return h.runCloud(ctx, func(h Headless) Result { return h.once(ctx, files, maxEvent) })
	}
	return h.once(ctx, files, maxEvent)
}

// once is one run of the program.
func (h Headless) once(ctx context.Context, files string, maxEvent int) Result {
	argv, err := h.args(files)
	if err != nil {
		return Result{Err: "Could not prepare the driver's settings"}
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	dir := h.Dir
	if Cloud(h.Driver.Kind) {
		dir = files // nothing of this computer goes along
	}
	cmd, err := Command(runCtx, dir, h.Driver.Program, argv...)
	if err != nil {
		return Result{Err: "The driver can't start: " + err.Error()}
	}
	cmd.Stdin = strings.NewReader(h.input())
	token := "" // in every command the program runs: only for the one that reads it there
	if h.Driver.Kind == "codex" {
		token = h.Token
	}
	cmd.Env = withEnv(cmd.Env, TokenVariable, token)
	said := &lastBytes{}
	cmd.Stderr = said
	res := h.events(ctx, cmd, maxEvent, cancel)
	if res.lost {
		return res.after(said)
	}
	return res
}

// withEnv is env with key set to value, in place of any it had in any case,
// as Windows reads a name.
func withEnv(env []string, key, value string) []string {
	out := make([]string, 0, len(env)+1)
	for _, line := range env {
		if k, _, _ := strings.Cut(line, "="); !strings.EqualFold(k, key) {
			out = append(out, line)
		}
	}
	return append(out, key+"="+value)
}

func (h Headless) events(ctx context.Context, cmd *exec.Cmd, maxEvent int, cancel context.CancelFunc) Result {
	// Give os/exec a writer so Wait can observe process exit immediately
	// and apply WaitDelay if a process it started inherited stdout. A StdoutPipe would
	// have to reach EOF before we could safely call Wait.
	out, writer := io.Pipe()
	cmd.Stdout = writer
	if err := Start(cmd); err != nil {
		return Result{Err: "Could not start the driver"}
	}
	wait := make(chan error, 1)
	go func() {
		err := cmd.Wait()
		_ = writer.Close()
		wait <- err
	}()
	var end Result
	var last string
	var progress *reporter
	if h.OnProgress != nil {
		progress = &reporter{emit: h.OnProgress, runtime: Name(h.Driver.Kind), tools: make(map[string]string), endpoint: h.MCPURL, token: h.Token}
		h.OnActivity = nil
	}
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, min(1<<20, maxEvent)), maxEvent)
	var malformed, began bool
	for sc.Scan() {
		var ev map[string]any
		if json.Unmarshal(sc.Bytes(), &ev) != nil {
			if strings.HasPrefix(strings.TrimSpace(sc.Text()), "{") {
				malformed = true
			}
			continue
		}
		if progress != nil {
			progress.read(ProgramOf(h.Driver.Kind), ev)
		}
		began = began || str(ev, "type") == "turn.started"
		h.readEvent(ev, &end, &last)
	}
	scanErr := sc.Err()
	if scanErr != nil {
		cancel()
		_ = out.Close()
	}
	werr := Ended(cmd, <-wait)
	switch {
	case ctx.Err() == context.Canceled:
		return Result{Text: last, Err: "Stopped"}
	case ctx.Err() != nil:
		return Result{Text: last, Err: "The driver didn't end in time"}
	case scanErr != nil:
		return Result{Text: last, Err: "The driver's output was incomplete"}
	case malformed:
		return Result{Text: last, Err: "The driver's output had an invalid event"}
	case end.Err != "" || end.OK && werr == nil:
		if end.Err != "" {
			end.OK = false
		}
		if end.Text == "" {
			end.Text = last
		}
		return end
	case werr != nil:
		return Result{Text: last, Err: fmt.Sprintf("The driver ended with exit status %d", cmd.ProcessState.ExitCode()), lost: true, began: began}
	}
	return Result{Err: "The driver ended without completing the turn", Text: last, lost: true, began: began}
}

// directive is a line Codex writes for its own window to act on, such as
// ::browser-complete{title="Checked"}: nothing it says to the person. Only that
// name is taken out, as an answer may hold other lines of the same form.
var directive = regexp.MustCompile(`(?m)^::browser-complete\{.*\}[ \t]*$\n?`)

func withoutDirectives(said string) string {
	return strings.TrimSpace(directive.ReplaceAllString(said, ""))
}

// usingTool is what an app hears of a tool its turn uses: one of ytre's by its
// name, which is the turn's own, and any other alike from every driver, as its
// name would say which one answers, or what the person connected there.
func usingTool(name string) string {
	if tool, ok := strings.CutPrefix(name, "mcp__webapps__"); ok {
		return "Using " + tool
	}
	if name == "Bash" {
		return "Running a command"
	}
	return "Using a tool"
}

// readEvent reads one line of a runtime's JSON events.
func (h Headless) readEvent(ev map[string]any, end *Result, last *string) {
	say := func(s string) {
		if s = strings.TrimSpace(s); s != "" && h.OnActivity != nil {
			h.OnActivity(textutil.Clip(textutil.FirstLine(s), 200))
		}
	}
	if ProgramOf(h.Driver.Kind) == "codex" {
		item, _ := ev["item"].(map[string]any)
		switch str(ev, "type") {
		case "thread.started":
			if id := str(ev, "thread_id"); id != "" && h.OnSession != nil {
				h.OnSession(id)
			}
		case "item.started":
			switch str(item, "type") {
			case "command_execution":
				say(usingTool("Bash"))
			case "mcp_tool_call":
				say(usingTool("mcp__" + str(item, "server") + "__" + str(item, "tool")))
			}
		case "item.completed":
			if str(item, "type") == "agent_message" {
				if said := withoutDirectives(str(item, "text")); said != "" {
					*last = said
					say(said)
				}
			}
		case "turn.completed":
			end.OK, end.Text = true, *last
		case "turn.failed", "error":
			// Codex can reconnect and complete the same turn after this
			// informational event. A real failure still wins over completion.
			if ev["type"] == "error" && reconnect.MatchString(str(ev, "message")) {
				return
			}
			end.Err = "The turn failed"
		}
		return
	}
	switch str(ev, "type") {
	case "system":
		if str(ev, "subtype") != "init" {
			break
		}
		if id := str(ev, "session_id"); id != "" && h.OnSession != nil {
			h.OnSession(id)
		}
	case "assistant":
		if ev["error"] != nil {
			end.Err = "The turn failed"
			return
		}
		msg, _ := ev["message"].(map[string]any)
		parts, _ := msg["content"].([]any)
		for _, p := range parts {
			c, _ := p.(map[string]any)
			switch str(c, "type") {
			case "text":
				*last = str(c, "text")
				say(*last)
			case "tool_use":
				say(usingTool(str(c, "name")))
			}
		}
	case "result":
		text := str(ev, "result")
		if ev["is_error"] == true || (str(ev, "subtype") != "success" && str(ev, "subtype") != "") {
			end.Err = "The turn failed"
			return
		}
		end.OK, end.Text = true, text
	}
}
