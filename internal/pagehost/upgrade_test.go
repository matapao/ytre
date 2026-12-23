package pagehost

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// node runs a test of what a device's browser gets, with it on its input.
func node(t *testing.T, test, source string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", test) //nolint:gosec // G204: a file of this folder's
	cmd.Stdin = strings.NewReader(source)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", test, err, output)
	}
}

func TestWorkerUpgrade(t *testing.T) { node(t, "upgrade.test.mjs", index) }

func TestWorker(t *testing.T) { node(t, "worker.test.mjs", worker) }
