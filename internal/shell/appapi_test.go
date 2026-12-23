package shell

import (
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// Both kinds of caller get the same app_api. The room calls and events it
// names are those of the client an app loads, and it has every code and option
// of a call to an operation.
func TestAppAPI(t *testing.T) {
	s := &shell{}
	own, chat := s.appTools(nil)[0].tool, s.assistantTools("a")[0].tool
	if own.Name != "app_api" || !reflect.DeepEqual(own, chat) {
		t.Fatalf("two descriptions of app_api: %+v and %+v", own, chat)
	}
	b, err := os.ReadFile("../../ui/rooms.ts")
	if err != nil {
		t.Fatal(err)
	}
	client := string(b)
	_, section, ok := strings.Cut(appAPI, "\nLive between its pages")
	section, _, end := strings.Cut(section, "\n\n")
	if !ok || !end {
		t.Fatal("app_api doesn't describe rooms")
	}
	calls := regexp.MustCompile(`\brooms\.([a-zA-Z]+)\b(?:\(|\b)`).FindAllStringSubmatch(strings.ReplaceAll(section, "/rooms.js", ""), -1)
	if len(calls) < 8 {
		t.Fatalf("room calls: %v", calls)
	}
	for _, c := range calls {
		if !regexp.MustCompile(`(?m)^  (async |get )?` + c[1] + `(<|\(|: )`).MatchString(client) {
			t.Errorf("app_api names rooms.%s, which ui/rooms.ts doesn't have", c[1])
		}
	}
	for _, event := range []string{"message", "bytes", "members", "leader", "state", "closed", "refused", "connection"} {
		if !strings.Contains(section, `"`+event+`"`) || !regexp.MustCompile(`(?m)^  `+event+`: `).MatchString(client) {
			t.Errorf("the event %q isn't in both", event)
		}
	}
	for _, name := range []string{"connect", "joinFromLocation", "canSeal", "pageLink"} {
		if !strings.Contains(section, name) || !regexp.MustCompile(`export (async )?function `+name+`\(`).MatchString(client) {
			t.Errorf("%s isn't in both", name)
		}
	}

	if b, err = os.ReadFile("../../ui/operations.ts"); err != nil {
		t.Fatal(err)
	}
	_, section, ok = strings.Cut(appAPI, "\nIts operations, between its pages")
	section, _, end = strings.Cut(section, "\n\n")
	_, codes, has := strings.Cut(string(b), " Codes: ")
	codes, _, whole := strings.Cut(codes, ". */")
	if !ok || !end || !has || !whole {
		t.Fatal("app_api or ui/operations.ts doesn't describe the operations' codes")
	}
	words := regexp.MustCompile(`[a-z]+`).FindAllString(codes, -1)
	for _, word := range append(words, "timeout", "signal", "input", "output", "write") {
		if !regexp.MustCompile(`\b` + word + `\b`).MatchString(section) {
			t.Errorf("app_api doesn't say what %q is in a call", word)
		}
	}
}
