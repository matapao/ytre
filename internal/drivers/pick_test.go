package drivers

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// gen goes to the first driver in the person's order that can run, or to the
// one that issued the session it goes on in. A driver runs from the path the
// person gave, and from nowhere else: no PATH, no other place.
func TestPickInThePersonsOrder(t *testing.T) {
	dir := t.TempDir()
	program := filepath.Join(dir, "program")
	if err := os.WriteFile(program, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	missing := filepath.Join(dir, "missing")
	claude, codex := Driver{Kind: "claude-code", Program: program}, Driver{Kind: "codex", Program: program}
	for _, tc := range []struct {
		name   string
		order  []Driver
		issuer string
		want   Driver
		err    error
	}{
		{"first", []Driver{codex, claude}, "", codex, nil},
		{"other first", []Driver{claude, codex}, "", claude, nil},
		{"no program", []Driver{{Kind: "codex", Program: missing}, claude}, "", claude, nil},
		{"a folder", []Driver{{Kind: "codex", Program: dir}, claude}, "", claude, nil},
		{"not a full path", []Driver{{Kind: "codex", Program: "program"}, claude}, "", claude, nil},
		{"no path", []Driver{{Kind: "codex"}, claude}, "", claude, nil},
		{"unknown kind", []Driver{{Kind: "other", Program: program}, codex}, "", codex, nil},
		{"none", nil, "", Driver{}, ErrNoDriver},
		{"none usable", []Driver{{Kind: "codex", Program: missing}}, "", Driver{}, ErrNoDriver},
		{"its issuer", []Driver{codex, claude}, "claude-code", claude, nil},
		{"issuer off", []Driver{codex}, "claude-code", Driver{}, ErrThread},
		{"issuer without its program", []Driver{codex, {Kind: "claude-code", Program: missing}}, "claude-code", Driver{}, ErrThread},
	} {
		got, err := Pick(tc.order, tc.issuer)
		if got != tc.want || !errors.Is(err, tc.err) {
			t.Errorf("%s: %+v, %v", tc.name, got, err)
		}
	}
}
