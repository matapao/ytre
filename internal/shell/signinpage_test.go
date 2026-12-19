package shell

import (
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// The page names the places in Settings as the interface does, in each
// language, and every language has every text.
func TestSignInPageWords(t *testing.T) {
	b, err := os.ReadFile("../../ui/words.ts")
	if err != nil {
		t.Fatal(err)
	}
	named := func(key string) []string { // in the order of words.ts: English, Bokmål, Nynorsk
		var out []string
		for _, m := range regexp.MustCompile(`(?m)^  `+key+`: "([^"]+)",$`).FindAllStringSubmatch(string(b), -1) {
			out = append(out, m[1])
		}
		if len(out) != 3 {
			t.Fatalf("%s is in ui/words.ts %d times", key, len(out))
		}
		return out
	}
	settings, devices, chats, connect := named("settings"), named("remoteTitle"), named("aiTitle"), named("aiConnect")
	for i, lang := range []string{"en", "nb", "nn"} {
		words := signInTexts[lang]
		path := strings.Join([]string{settings[i], devices[i], chats[i], connect[i]}, " → ")
		if !strings.HasSuffix(words.Code, path) || !strings.Contains(words.Closed, path) {
			t.Errorf("%s: the page doesn't say %q", lang, path)
		}
		for v, i := reflect.ValueOf(words), 0; i < v.NumField(); i++ {
			if v.Field(i).String() == "" {
				t.Errorf("%s has no %s", lang, v.Type().Field(i).Name)
			}
		}
	}
	for header, want := range map[string]string{"": "en", "en-GB,nb;q=0.8": "en", "de": "en", "nb-NO,nb;q=0.9": "nb", "no": "nb", "nn-NO, nb": "nn"} {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		r.Header.Set("Accept-Language", header)
		w := httptest.NewRecorder()
		showSignIn(w, r, 200, "", signInFor("r1", clientMeta{name: "<b>Chat</b>"}, "https://chat.example.test/back", ""))
		page := w.Body.String()
		if !strings.Contains(page, `<html lang="`+want+`">`) || !strings.Contains(page, signInTexts[want].Code) ||
			!strings.Contains(page, "&lt;b&gt;Chat&lt;/b&gt;") || !strings.Contains(page, "<strong>chat.example.test</strong>") {
			t.Errorf("%q: %s", header, page)
		}
	}
}
