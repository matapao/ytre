package shell

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A project with no app.json, given as a file, is offered as an app, from
// where its page is, and installs and opens as one.
func TestPlainProject(t *testing.T) {
	page := func(title, body string) string {
		return "<!doctype html><title>" + title + "</title>" + body
	}
	for _, c := range []struct {
		what, given string
		files       map[string]string
		id, name    string
		needs       []string
		at          string // a file the app has
		not         string // one it doesn't
	}{
		{"one page", "sim", map[string]string{"flight sim.html": page("Plane &amp; helicopter\n", "")}, "plane-helicopter", "Plane & helicopter", nil, "index.html", "flight sim.html"},
		{"no title", "My game", map[string]string{"index.html": "<p>x", "a.js": ""}, "my-game", "My game", nil, "a.js", ""},
		{"a folder in the ZIP", "x", map[string]string{"game/index.html": page("Game", `<script src="./a.js">`), "game/other.html": "", "game/a.js": "", "__MACOSX/game/._a.js": ""}, "game", "Game", nil, "a.js", "game"},
		{"a built project", "x", map[string]string{"p/package.json": "{}", "p/index.html": page("Source", `<script src="/src/main.tsx">`), "p/dist/index.html": page("Built", `<script type=module src="/assets/a.js">`), "p/dist/assets/a.js": ""}, "built", "Built", []string{"root"}, "assets/a.js", "package.json"},
		{"a project to build", "x", map[string]string{"package.json": "{}", "index.html": page("Source", `<script type="module" src="/src/main.tsx">`), "src/main.tsx": ""}, "source", "Source", []string{"build"}, "src/main.tsx", ""},
		{"files elsewhere", "x", map[string]string{"index.html": page("Far", `<link rel="icon" href="https://a.example/i.png"><link rel="stylesheet" href="//a.example/s.css"><script>import * as T from "https://a.example/t.js"</script><script src="/x.js"></script>`)}, "far", "Far", []string{"outside", "root"}, "index.html", ""},
		{"a library elsewhere", "x", map[string]string{"index.html": page("Map", `<script type="importmap">{"imports": {"three": "https://a.example/three.js", "own": "./own.js"}}</script><script type="module">import * as T from "three"</script>`), "own.js": ""}, "map", "Map", []string{"outside"}, "own.js", ""},
		{"a library beside it", "x", map[string]string{"index.html": page("Near", `<a href="https://a.example/">about</a><script type="importmap">{"imports": {"three": "./three.js"}}</script><script type="module">import * as T from "three"</script>`), "three.js": ""}, "near", "Near", nil, "three.js", ""},
	} {
		t.Run(c.what, func(t *testing.T) {
			e := newShell(t)
			post := func(name string) (int, offerReply) {
				res, b := e.do("POST", "/shell/offers"+name, string(zipOf(t, c.files)), nil)
				var got offerReply
				_ = json.Unmarshal([]byte(b), &got)
				return res.StatusCode, got
			}
			if st, got := post(""); st != 400 || got.Offer != nil {
				t.Fatalf("without a name, as from another program: %d %+v", st, got)
			}
			st, got := post("?name=" + url.QueryEscape(c.given))
			if st != 200 || got.Offer == nil || got.Offer.App.ID != c.id || got.Offer.App.Name != c.name || !slices.Equal(got.Offer.Needs, c.needs) || got.Offer.Site != "" {
				t.Fatalf("the offer: %d %s %+v", st, got.Error, got.Offer)
			}
			if res, b := e.do("POST", "/shell/offers/"+got.Offer.ID, `{"keep":false}`, asJSON); res.StatusCode != 200 {
				t.Fatalf("install: %d %s", res.StatusCode, b)
			}
			dir := filepath.Join(e.data, "apps", c.id)
			if err := entryPage(dir); err != nil {
				t.Error(err)
			}
			if !exists(filepath.Join(dir, c.at)) || c.not != "" && exists(filepath.Join(dir, c.not)) {
				all, _ := os.ReadDir(dir)
				t.Errorf("its files: %v", all)
			}
		})
	}
}

// What holds no page, or more than one and no index.html, is refused so that
// the page can tell why, and leaves nothing behind.
func TestPlainRefused(t *testing.T) {
	e := newShell(t)
	for _, files := range []map[string]string{{"a.txt": ""}, {"a.html": "", "b.html": ""}, {"x/a.html": "", "y/b.html": ""}} {
		res, b := e.do("POST", "/shell/offers?name=x", string(zipOf(t, files)), nil)
		if res.StatusCode != 422 {
			t.Errorf("%v: %d %s", files, res.StatusCode, b)
		}
	}
	if res, _ := e.do("POST", "/shell/offers?name=x", string(zipOf(t, map[string]string{"index.html": "", "../out.js": ""})), nil); res.StatusCode != 400 {
		t.Errorf("outside its folder: %d", res.StatusCode)
	}
	if left, _ := os.ReadDir(filepath.Join(e.data, "offers")); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
	if n := plainName(strings.Repeat("å", 80) + "\x00"); len([]rune(n)) != 60 {
		t.Errorf("a long name: %q", n)
	}
}

// The page makes the ZIP of a folder itself (ui/pack.ts). This is the one ui/tests/pack.mjs has it make.
func TestPlainFromThePage(t *testing.T) {
	zip, err := base64.StdEncoding.DecodeString("UEsDBBQAAAgAAAAAISjx9bmzEwAAABMAAAAPAAAAYsOldC9pbmRleC5odG1sPHRpdGxlPkLDpXQ8L3RpdGxlPlBLAwQUAAAIAAAAACEot+/cgwEAAAABAAAACQAAAGLDpXQvYS5qczFQSwECFAAUAAAIAAAAACEo8fW5sxMAAAATAAAADwAAAAAAAAAAAAAAAAAAAAAAYsOldC9pbmRleC5odG1sUEsBAhQAFAAACAAAAAAhKLfv3IMBAAAAAQAAAAkAAAAAAAAAAAAAAAAAQAAAAGLDpXQvYS5qc1BLBQYAAAAAAgACAHQAAABoAAAAAAA=")
	if err != nil {
		t.Fatal(err)
	}
	e := newShell(t)
	res, b := e.do("POST", "/shell/offers?name=x", string(zip), nil)
	var got offerReply
	_ = json.Unmarshal([]byte(b), &got)
	if res.StatusCode != 200 || got.Offer == nil || got.Offer.App.Name != "Båt" {
		t.Fatalf("%d %s", res.StatusCode, b)
	}
}
