package drivers

// Claude Code can't open a new conversation in its maker's cloud without a
// person at its window. It can run a task the person saved there, which opens
// one, and send messages into one that is open. So a turn runs the saved task
// when it begins a conversation, sends its message, and gets the answer by the
// person's AI chat (Headless.Answers), as the program brings none back. The
// program asks before it runs the task, whatever its settings allow, and the
// person answers through the shell (Headless.StartToken).

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	savedTask  = regexp.MustCompile(`^(?:https://claude\.ai/code/routines/)?(trig_[A-Za-z0-9]{8,64})/?$`)
	cloudBegun = regexp.MustCompile(`"session_id":"(cse_[A-Za-z0-9]{8,64})"`)
)

// Saved says whether a driver of kind begins a conversation by a task the
// person saved in its maker's cloud.
func Saved(kind string) bool { return runtimeOf(kind).Saved }

// TaskOf is the saved task of a link to it, or of its ID, or "".
func TaskOf(link string) string {
	if m := savedTask.FindStringSubmatch(strings.TrimSpace(link)); m != nil {
		return m[1]
	}
	return ""
}

// Ready says why the driver can't run now, or nil.
func (d Driver) Ready() error {
	if err := Usable(d.Program); err != nil {
		return err
	}
	if Saved(d.Kind) && TaskOf(d.Task) == "" {
		return errors.New("no saved task is set for it in Settings")
	}
	return nil
}

// Begins says whether what the program asks to do, as a permission tool gets
// it, is to run the driver's saved task and nothing else.
func (d Driver) Begins(question map[string]any) bool {
	input, _ := question["input"].(map[string]any)
	return Saved(d.Kind) && TaskOf(d.Task) != "" && str(question, "tool_name") == "RemoteTrigger" &&
		len(input) == 2 && str(input, "action") == "run" && str(input, "trigger_id") == TaskOf(d.Task)
}

func (h Headless) runSaved(ctx context.Context, files string) Result {
	if h.Answers == nil {
		return Result{Err: "The driver has no way to answer"}
	}
	var shown *reporter
	if h.OnProgress != nil {
		shown = &reporter{emit: h.OnProgress, runtime: Name(h.Driver.Kind), tools: make(map[string]string)}
		shown.read(h.Driver.Kind, map[string]any{"type": "system", "subtype": "init"})
	}
	session := h.Session
	if session == "" {
		var failure Result
		if session, failure = h.begin(ctx, files); session == "" {
			return failure
		}
	}
	if h.OnSession != nil {
		h.OnSession(session)
	}
	out, said, err := h.program(ctx, files, h.input(), "-p", "--cloud", session, "--output-format", "json")
	var sent struct {
		OK bool `json:"ok"`
	}
	if err != nil || json.Unmarshal(out, &sent) != nil || !sent.OK {
		return failed(ctx, "The message couldn't be sent to the cloud", said)
	}
	select {
	case answer := <-h.Answers:
		if shown != nil {
			shown.read(h.Driver.Kind, map[string]any{"type": "assistant", "message": map[string]any{"content": []any{map[string]any{"type": "text", "text": answer}}}})
			shown.read(h.Driver.Kind, map[string]any{"type": "result", "subtype": "success"})
		}
		return Result{OK: true, Text: answer}
	case <-ctx.Done():
		return failed(ctx, "", nil)
	}
}

// failed is a run that was stopped, or whose program did otherwise than asked,
// having said that of itself. Why tells where the driver works.
func failed(ctx context.Context, why string, said *lastBytes) Result {
	if ctx.Err() != nil {
		return Result{Err: cutOff(ctx)}
	}
	return Result{Err: why, Private: true}.after(said)
}

// cutOff says how a run whose ctx has ended did.
func cutOff(ctx context.Context) string {
	if ctx.Err() == context.Canceled {
		return "Stopped"
	}
	return "The driver didn't end in time"
}

// begin runs the saved task, once the person says yes, and gives the session
// it opened, or why there is none.
func (h Headless) begin(ctx context.Context, files string) (session string, failure Result) {
	mcpFile := filepath.Join(files, "mcp.json")
	if err := os.WriteFile(mcpFile, h.mcpConfig(h.StartToken), 0o600); err != nil {
		return "", Result{Err: "Could not prepare the driver's settings"}
	}
	ask := `Call RemoteTrigger once, with {"action":"run","trigger_id":"` + TaskOf(h.Driver.Task) + `"} and nothing more, and stop.`
	out, said, _ := h.program(ctx, files, ask, "-p", "--output-format", "stream-json", "--verbose", "--no-session-persistence", "--model", "haiku",
		"--strict-mcp-config", "--mcp-config", mcpFile, "--tools", "RemoteTrigger", "--permission-prompt-tool", h.PermissionTool)
	for line := range bytes.Lines(out) {
		var ev struct {
			Type    string `json:"type"`
			Message struct {
				Content []struct {
					Type    string `json:"type"`
					Content any    `json:"content"`
					IsError bool   `json:"is_error"`
				} `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(line, &ev) != nil || ev.Type != "user" {
			continue
		}
		for _, c := range ev.Message.Content {
			// Only what the tool itself answered: the model's words name no session.
			if text, ok := c.Content.(string); ok && c.Type == "tool_result" && !c.IsError {
				if m := cloudBegun.FindStringSubmatch(text); m != nil {
					return m[1], Result{}
				}
			}
		}
	}
	return "", failed(ctx, "The conversation wasn't started in the cloud", said)
}

// program runs the driver's program with input, in the run's own folder, and
// gives what it writes, and the last it says of itself.
func (h Headless) program(ctx context.Context, files, input string, args ...string) (out []byte, said *lastBytes, err error) {
	said = &lastBytes{}
	cmd, err := Command(ctx, files, h.Driver.Program, args...)
	if err != nil {
		return nil, said, err
	}
	var written bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(input), &written, said
	cmd.Env = withEnv(cmd.Env, TokenVariable, "")
	err = Run(cmd)
	return written.Bytes(), said, err
}
