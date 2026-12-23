package identity

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// webapps is what webapps.sh's copies are installed by. An update finds a copy
// by these, so they stay as they are.
var webapps = Identity{
	Name:        "WebApps",
	Program:     "webapps-shell",
	Window:      "WebApps",
	Stem:        "webapps-shell",
	Bundle:      "sh.webapps.shell",
	Setup:       "webapps-shell",
	Folder:      "WebApps",
	Data:        "webapps-shell",
	Scheme:      "webapps",
	Files:       "WebApps.App",
	Rank:        "Owner",
	Certificate: "webapps shell",
	Address:     "127.0.0.1:8099",
	Direct:      "47100",
	Cookie:      "webapps-device",
	Site:        "webapps.sh",
	Pages:       "p.webapps.sh",
	Privacy:     "webapps.sh/privacy",
	Terms:       "webapps.sh/terms",

	Package:       "Matapao.WebApps",
	Publisher:     "CN=1A11FE94-B072-4751-8A48-802CFD3217BC",
	PublisherName: "Matapao",
}

func TestWebAppsIsAsItWasInstalled(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "distributions", "webapps.sh", "identity.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := Parse(b); err != nil || got != webapps {
		t.Fatalf("webapps.sh's identity: %+v %v", got, err)
	}
}

// Plain ytre takes none of webapps.sh's names, also where capital letters
// make no difference, and has no domain: what needs one is off.
func TestPlainSharesNothingWithWebApps(t *testing.T) {
	b, err := os.ReadFile("ytre.json")
	if err != nil {
		t.Fatal(err)
	}
	id, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	ours, theirs := reflect.ValueOf(id), reflect.ValueOf(webapps)
	for i := range ours.NumField() {
		field := ours.Type().Field(i).Name
		if strings.EqualFold(ours.Field(i).String(), theirs.Field(i).String()) {
			t.Errorf("%s is %q in both", field, ours.Field(i))
		}
	}
	if id.Name != "ytre" || !strings.HasPrefix(id.Bundle, "dev.ytre.") || id.Site != "" || id.Pages != "" || id.Privacy != "" || id.Terms != "" {
		t.Errorf("plain: %+v", id)
	}
}

func TestParseRefuses(t *testing.T) {
	if fields := reflect.TypeFor[Identity]().NumField(); len(may) != fields {
		t.Errorf("%d fields, and %d with what they can be", fields, len(may))
	}
	plain, err := os.ReadFile("ytre.json")
	if err != nil {
		t.Fatal(err)
	}
	for what, change := range map[string][2]string{
		"a field missing":     {`"name": "ytre",`, ``},
		"a field unknown":     {`"name": "ytre",`, `"name": "ytre", "domain": "ytre.dev",`},
		"a field twice":       {`"name": "ytre",`, `"name": "ytre", "name": "ytre",`},
		"no word on the site": {`"site": "",`, ``},
		"text after it": {`"publisherName": "ytre"
}`, `"publisherName": "ytre"
} {}`},
		"a path as a folder":    {`"folder": "ytre"`, `"folder": "../ytre"`},
		"a quote in the name":   {`"name": "ytre"`, `"name": "y'tre"`},
		"capitals in a scheme":  {`"scheme": "ytre"`, `"scheme": "Ytre"`},
		"an address for others": {`"address": "127.0.0.1:`, `"address": "0.0.0.0:`},
		"a site with a path":    {`"site": ""`, `"site": "example.com/apps"`},
		"a policy's scheme":     {`"privacy": ""`, `"privacy": "http:example.com/privacy"`},
	} {
		text := strings.Replace(string(plain), change[0], change[1], 1)
		if text == string(plain) {
			t.Fatalf("%s: nothing changed", what)
		}
		if id, err := Parse([]byte(text)); err == nil {
			t.Errorf("%s: %+v", what, id)
		}
	}
}
