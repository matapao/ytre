package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// build.sh makes the page host of what its list names, and of nothing else.
func TestBuildListsWhatItIsMadeOf(t *testing.T) {
	script, err := os.ReadFile("../../deploy/pages/build.sh")
	if err != nil {
		t.Fatal(err)
	}
	made, err := exec.CommandContext(t.Context(), "go", "list", "-deps",
		"-f", `{{if not .Standard}}{{.ImportPath}}:{{join .EmbedFiles " "}}{{end}}`, ".").Output()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(script), "'"+strings.TrimSpace(string(made))+"'") {
		t.Errorf("build.sh doesn't list what the page host is made of:\n%s", made)
	}
}
