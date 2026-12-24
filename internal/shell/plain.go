package shell

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"html"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// A project the person gives from this computer that was never made an app: a
// page, or a folder or ZIP of one, with no app.json. It gets one, and what its
// page asks for that an app can't have is told beside the offer. A package
// from an address always brings its own app.json.

var (
	errNoManifest = errors.New("a package has its app.json at its root")
	errNoPage     = errors.New("there is no index.html, or only one other page, at its root")
)

// plainPage is where such a project's page is: index.html, or the only page
// there is, at the root or in the one folder at it. A project with its source
// keeps what a browser runs in dist or build.
func plainPage(zr *zip.Reader) (prefix, page string, err error) {
	pages := map[string][]string{} // by folder
	project := map[string]bool{}
	top, one := "", true
	for _, f := range zr.File {
		first, _, nested := strings.Cut(f.Name, "/")
		if first == "__MACOSX" || dotted(f.Name) {
			continue
		}
		if !nested || top != "" && first != top {
			one = false
		}
		top = first
		dir, name := path.Split(f.Name)
		switch ext := strings.ToLower(path.Ext(name)); {
		case name == "package.json":
			project[dir] = true
		case ext == ".html" || ext == ".htm":
			pages[dir] = append(pages[dir], name)
		}
	}
	root := ""
	if one && top != "" {
		root = top + "/"
	}
	folders := []string{root}
	if project[root] {
		folders = []string{root + "dist/", root + "build/", root}
	}
	for _, dir := range folders {
		if slices.Contains(pages[dir], "index.html") {
			return dir, "index.html", nil
		}
		if len(pages[dir]) == 1 {
			return dir, pages[dir][0], nil
		}
	}
	return "", "", errNoPage
}

var (
	pageTitle = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	// What a page loads: a script's address, a stylesheet's, and a module's in the page itself.
	pageLoads = regexp.MustCompile(`(?is)<script\b[^>]*?\ssrc\s*=\s*["']?([^"'\s>]+)|<link\b[^>]*?\shref\s*=\s*["']?([^"'\s>]+)|\b(?:from|import)\s*\(?\s*["'](https?://[^"']+)["']`)
	pageLinks = regexp.MustCompile(`(?is)<link\b[^>]*>`)
	loaded    = regexp.MustCompile(`(?i)\srel\s*=\s*["']?(?:stylesheet|modulepreload)`)
	// Where its import map has its modules.
	importMap = regexp.MustCompile(`(?is)<script\b[^>]*?\stype\s*=\s*["']?importmap[^>]*>(.*?)</script>`)
	mapped    = regexp.MustCompile(`:\s*"([^"]+)"`)
)

// plainNeeds are what must change before the page works as an app: "outside", it loads from other addresses, which an
// app's page may not; "root", it has addresses from the site's root, which isn't the app's; "build", its source isn't built.
func plainNeeds(page string) []string {
	// A link that is no stylesheet, such as an icon or a canonical address, stops nothing.
	page = pageLinks.ReplaceAllStringFunc(page, func(tag string) string {
		if loaded.MatchString(tag) {
			return tag
		}
		return ""
	})
	var loads, out []string
	for _, m := range pageLoads.FindAllStringSubmatch(page, -1) {
		loads = append(loads, m[1]+m[2]+m[3])
	}
	for _, m := range importMap.FindAllStringSubmatch(page, -1) {
		for _, to := range mapped.FindAllStringSubmatch(m[1], -1) {
			loads = append(loads, to[1])
		}
	}
	add := func(what string) {
		if !slices.Contains(out, what) {
			out = append(out, what)
		}
	}
	for _, at := range loads {
		at = strings.ToLower(at)
		file, _, _ := strings.Cut(at, "?")
		switch {
		case slices.Contains([]string{".ts", ".tsx", ".jsx", ".vue", ".svelte"}, path.Ext(file)):
			add("build")
		case strings.HasPrefix(at, "//"), strings.HasPrefix(at, "http:"), strings.HasPrefix(at, "https:"):
			add("outside")
		case strings.HasPrefix(at, "/") && !strings.HasPrefix(at, "/.webapps/"):
			add("root")
		}
	}
	slices.Sort(out)
	return out
}

// makePlain makes the unpacked project in root an app: its page is index.html,
// and its app.json has the page's title for a name, or the one given.
func makePlain(root *os.Root, page, given string) ([]string, error) {
	if page != "index.html" {
		if err := root.Rename(page, "index.html"); err != nil {
			return nil, err
		}
	}
	b, err := root.ReadFile("index.html")
	if err != nil {
		return nil, err
	}
	name := given
	if m := pageTitle.FindSubmatch(b); m != nil {
		if title := plainName(html.UnescapeString(string(m[1]))); title != "" {
			name = title
		}
	}
	if name = plainName(name); name == "" {
		name = "App"
	}
	manifest, err := json.Marshal(map[string]string{"id": slug(name), "name": name, "version": "1.0.0"})
	if err != nil {
		return nil, err
	}
	return plainNeeds(string(b)), root.WriteFile("app.json", manifest, 0o644)
}

// plainName is a name on one line, of at most 60 characters.
func plainName(s string) string {
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || !unicode.IsPrint(r) }), " ")
	if r := []rune(s); len(r) > 60 {
		s = strings.TrimSpace(string(r[:60]))
	}
	return s
}
