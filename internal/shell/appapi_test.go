package shell

import (
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// Both kinds of caller get the same app_api, and the room calls and events it
// names are those of the client an app loads.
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
	calls := regexp.MustCompile(`\brooms\.([a-z]+)\b(?:\(|\b)`).FindAllStringSubmatch(strings.ReplaceAll(section, "/rooms.js", ""), -1)
	if len(calls) < 8 {
		t.Fatalf("room calls: %v", calls)
	}
	for _, c := range calls {
		if !regexp.MustCompile(`(?m)^  (async |get )?` + c[1] + `(<|\(|: )`).MatchString(client) {
			t.Errorf("app_api names rooms.%s, which ui/rooms.ts doesn't have", c[1])
		}
	}
	for _, event := range []string{"message", "members", "leader", "state", "closed", "refused", "connection"} {
		if !strings.Contains(section, `"`+event+`"`) || !regexp.MustCompile(`(?m)^  `+event+`: `).MatchString(client) {
			t.Errorf("the event %q isn't in both", event)
		}
	}
	for _, name := range []string{"connect", "joinFromLocation"} {
		if !regexp.MustCompile(`export (async )?function ` + name + `\(`).MatchString(client) {
			t.Errorf("rooms.js has no %s", name)
		}
	}
}
