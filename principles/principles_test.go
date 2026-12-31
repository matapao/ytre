// Package principles_test checks what holds for the whole repository. Each check
// names its principle, in README.md here or in indre.
package principles_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"net/url"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const root = ".." // the repository, from here

// eachFile calls do with every file that is ytre's own.
func eachFile(t *testing.T, do func(repo fs.FS, file string)) {
	t.Helper()
	repo := os.DirFS(root)
	err := fs.WalkDir(repo, ".", func(file string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && file != "." && (strings.HasPrefix(d.Name(), ".") && d.Name() != ".github" ||
			slices.Contains([]string{"node_modules", "dist", "__pycache__"}, d.Name())): // what .gitignore has
			return fs.SkipDir
		case !d.IsDir():
			do(repo, file)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// source is a Go file of ytre's own that isn't a test.
type source struct {
	file string
	set  *token.FileSet
	tree *ast.File
	from map[string]string // a package's name in the file -> its path
}

var sources []source // what eachSource has read, for every check

// eachSource calls do with every source, each read once.
func eachSource(t *testing.T, do func(s source)) {
	t.Helper()
	if sources == nil {
		var all []source
		eachFile(t, func(repo fs.FS, file string) {
			if path.Ext(file) != ".go" || strings.HasSuffix(file, "_test.go") {
				return
			}
			src, err := fs.ReadFile(repo, file)
			if err != nil {
				t.Fatal(err)
			}
			s := source{file: file, set: token.NewFileSet(), from: map[string]string{}}
			if s.tree, err = parser.ParseFile(s.set, file, src, parser.SkipObjectResolution); err != nil {
				t.Fatal(err)
			}
			for _, i := range s.tree.Imports {
				p := strings.Trim(i.Path.Value, `"`)
				name := strings.TrimSuffix(path.Base(p), ".go")
				if i.Name != nil {
					name = i.Name.Name
				}
				s.from[name] = p
			}
			all = append(all, s)
		})
		sources = all
	}
	for _, s := range sources {
		do(s)
	}
}

func (s source) at(n ast.Node) token.Position { return s.set.Position(n.Pos()) }

// of takes pkg.Name apart: the path of the package, and the name.
func (s source) of(n ast.Node) (pkg, name string) {
	if sel, ok := n.(*ast.SelectorExpr); ok {
		if x, ok := sel.X.(*ast.Ident); ok {
			return s.from[x.Name], sel.Sel.Name
		}
	}
	return "", ""
}

// Documentation links only to what is in the repository (D13).
func TestNothingLinksOutside(t *testing.T) {
	outside := regexp.MustCompile(`(?i)\b[a-z][a-z0-9+.-]*://[^\s)]*|\]\(//|\bwww\.|\bmailto:`)
	eachFile(t, func(repo fs.FS, file string) {
		if path.Ext(file) != ".md" {
			return
		}
		b, err := fs.ReadFile(repo, file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range outside.FindAllString(string(b), -1) {
			if !strings.HasPrefix(m, "http://127.0.0.1") && !strings.HasPrefix(m, "http://localhost") {
				t.Errorf("%s links outside the repository: %s", file, m)
			}
		}
	})
}

// ytre opens no connection of its own (L9): the guards on where one may go,
// its TLS, deadlines and bounds are indre's, and the same for each.
func TestConnectionsHaveGuards(t *testing.T) {
	opens := map[string][]string{
		"net":                               {"Dial", "DialTimeout", "DialTCP", "DialUDP", "DialIP", "DialUnix", "Dialer", "Listen", "ListenTCP", "ListenUDP", "ListenPacket", "ListenConfig", "ListenUnix"},
		"crypto/tls":                        {"Dial", "DialWithDialer", "Dialer", "Listen"},
		"net/http":                          {"DefaultClient", "DefaultTransport", "Get", "Head", "Post", "PostForm", "ListenAndServe", "ListenAndServeTLS", "Serve", "ServeTLS"},
		"github.com/nats-io/nats.go":        {"Connect"},
		"github.com/coder/websocket":        {"Dial"},
		"golang.org/x/crypto/acme/autocert": {"NewListener"},
	}
	made := map[string][]string{"net/http": {"Client", "Server", "Transport"}} // by a literal, not named as a type
	eachSource(t, func(s source) {
		if strings.HasPrefix(s.file, "installers/msix/") { // tools that test the Windows package, never installed
			return
		}
		check := func(n ast.Node, names map[string][]string) {
			if pkg, name := s.of(n); slices.Contains(names[pkg], name) {
				t.Errorf("%s: %s.%s opens a connection past indre's guards", s.at(n), pkg, name)
			}
		}
		ast.Inspect(s.tree, func(n ast.Node) bool {
			check(n, opens)
			if lit, ok := n.(*ast.CompositeLit); ok {
				check(lit.Type, made)
			}
			return true
		})
	})
}

var (
	link  = regexp.MustCompile(`\]\(([^)\s]+)\)`)
	named = regexp.MustCompile("`([A-Za-z0-9_./-]+(?:_test\\.go|\\.test\\.mjs|-test\\.mjs))`")
)

// Each part has one description (D3, S7), whose links lead somewhere and
// whose proofs exist (D6). A folder without one is named by the description
// above it. Only the root has working rules, and its README.md is a short map.
func TestDescriptions(t *testing.T) {
	there := func(file string) bool {
		_, err := fs.Stat(os.DirFS(root), file)
		return err == nil
	}
	code := map[string]bool{} // a folder -> whether it has Go code
	says := map[string]string{}
	eachFile(t, func(repo fs.FS, file string) {
		dir, name := path.Dir(file), path.Base(file)
		code[dir] = code[dir] || path.Ext(name) == ".go"
		switch {
		case name == "CLAUDE.md", name == "AGENTS.md" && dir != ".":
			t.Errorf("%s: a folder has one description, its README.md", file)
		case path.Ext(name) == ".md":
			b, err := fs.ReadFile(repo, file)
			if err != nil {
				t.Fatal(err)
			}
			if name == "README.md" {
				says[dir] = string(b)
			}
			if n := strings.Count(string(b), "\n"); dir == "." && n > 100 {
				t.Errorf("%s has %d lines, and 100 is the most", file, n)
			}
			var to []string
			for _, m := range link.FindAllStringSubmatch(string(b), -1) {
				if u, err := url.Parse(m[1]); err == nil && !u.IsAbs() && u.Path != "" {
					to = append(to, u.Path)
				}
			}
			for _, m := range named.FindAllStringSubmatch(string(b), -1) {
				if p := m[1]; !strings.Contains(p, "/") || !there(p) { // one with a folder may begin at the root
					to = append(to, p)
				}
			}
			for _, p := range to {
				if !there(path.Join(dir, p)) {
					t.Errorf("%s names %s, which isn't there", file, p)
				}
			}
		}
	})
	for dir, has := range code {
		if says[dir] != "" || path.Base(dir) == "testdata" {
			continue
		}
		above, folder := path.Split(dir) // the nearest folder with a description, and the one in it that leads here
		for above = path.Clean(above); says[above] == "" && above != "."; above = path.Dir(above) {
			folder = path.Base(above)
		}
		if has {
			t.Errorf("%s has code and no description", dir)
		} else if !regexp.MustCompile("[(`]" + regexp.QuoteMeta(folder) + "[)/`]").MatchString(says[above]) {
			t.Errorf("%s has no description, and the one of %s doesn't name it", dir, above)
		}
	}
}
