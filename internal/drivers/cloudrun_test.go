package drivers

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A cloud turn the program loses goes on: it waits while the conversation
// works, then asks it for the rest. Another failure ends it after a few tries.
func TestCloudGoesOn(t *testing.T) {
	was := cloudPause
	cloudPause = time.Millisecond
	t.Cleanup(func() { cloudPause = was })
	log := filepath.Join(t.TempDir(), "log")
	session := ""
	started := `echo '{"type":"thread.started","thread_id":"s-1"}'; echo '{"type":"turn.started"}'`
	run := func(t *testing.T, script string) (Result, string) {
		t.Helper()
		_ = os.Remove(log)
		h := Headless{Driver: fakeDriver(t, "codex-cloud", `n=$(grep -c '^run' `+log+` 2>/dev/null); echo "run $*" >> `+log+`; cat >> `+log+`; echo >> `+log+"\n"+script),
			Files: t.TempDir(), Prompt: "Make it", Token: "key-1", Session: session}
		res := h.Run(t.Context())
		b, _ := os.ReadFile(log) //nolint:gosec // the test's own file
		return res, string(b)
	}
	res, said := run(t, `case "${n:-0}" in
0) `+started+`; echo lost >&2; exit 1;;
1|2) echo "Error: remote thread already has an active turn" >&2; exit 1;;
*) `+started+`; echo '{"type":"item.completed","item":{"type":"agent_message","text":"made"}}'; echo '{"type":"turn.completed"}';;
esac`)
	if !res.OK || res.Text != "made" || strings.Count(said, "\nrun")+1 != 4 || strings.Count(said, "Make it") != 1 ||
		strings.Count(said, goOn) != 3 || strings.Count(said, "resume s-1") != 3 || strings.Count(said, "key-1") != 4 {
		t.Fatalf("%+v\n%s", res, said)
	}
	if res, said = run(t, started+`; echo no >&2; exit 1`); res.OK || !strings.Contains(res.Err, "exit status 1") || strings.Count(said, "resume")+1 != cloudTries {
		t.Fatalf("a run that never works: %+v\n%s", res, said)
	}
	if res, said = run(t, `echo no >&2; exit 1`); res.OK || strings.Contains(said, "resume") {
		t.Fatalf("a conversation that never began: %+v\n%s", res, said)
	}
	if res, said = run(t, `if [ -z "$n" ] || [ "$n" = 0 ]; then echo '{"type":"thread.started","thread_id":"s-1"}'; exit 1; fi
`+started+`; echo '{"type":"turn.completed"}'`); !res.OK || strings.Count(said, "Make it") != 2 || strings.Count(said, goOn) != 1 {
		t.Fatalf("lost before the turn began: %+v\n%s", res, said)
	}
	session = "s-1"
	if res, said = run(t, `if [ "${n:-0}" -lt 2 ]; then echo lost >&2; exit 1; fi
`+started+`; echo '{"type":"turn.completed"}'`); !res.OK || strings.Count(said, "Make it") != 3 || strings.Count(said, goOn) != 2 || strings.Count(said, "What was asked") != 2 {
		t.Fatalf("a later message lost before its turn began, twice: %+v\n%s", res, said)
	}
	session = ""
	if res, said = run(t, `echo "error: unexpected argument '--cloud' found" >&2; exit 2`); !strings.Contains(res.Err, "too old") || strings.Contains(said, "resume") {
		t.Fatalf("a program too old for it: %+v\n%s", res, said)
	}
	if res, said = run(t, started+`; echo '{"type":"turn.failed"}'; exit 1`); res.Err != "The turn failed" || strings.Contains(said, "resume") {
		t.Fatalf("a turn that failed there: %+v\n%s", res, said)
	}
}

// A message to a conversation that still works waits, and is given as it is.
func TestCloudWaits(t *testing.T) {
	was := cloudPause
	cloudPause = time.Millisecond
	t.Cleanup(func() { cloudPause = was })
	seen := filepath.Join(t.TempDir(), "seen")
	h := Headless{Driver: fakeDriver(t, "codex-cloud", `if [ ! -e `+seen+` ]; then : > `+seen+`; echo "Error: remote thread already has an active turn" >&2; exit 1; fi
grep -q "And a map" && echo '{"type":"item.completed","item":{"type":"agent_message","text":"added"}}'; echo '{"type":"turn.completed"}'`),
		Files: t.TempDir(), Prompt: "And a map", Session: "s-1"}
	if res := h.Run(t.Context()); !res.OK || res.Text != "added" {
		t.Fatalf("%+v", res)
	}
}
