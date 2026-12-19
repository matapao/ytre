package main

// What holds for the whole repository. Each check names its principle, in
// principles/README.md here and in indre.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"regexp"
	"strings"
	"testing"
)

// eachFile calls do with every file that is ytre's own.
func eachFile(t *testing.T, do func(repo fs.FS, file string)) {
	t.Helper()
	repo := os.DirFS(".")
	err := fs.WalkDir(repo, ".", func(file string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && file != "." && (strings.HasPrefix(d.Name(), ".") && d.Name() != ".github" || d.Name() == "node_modules" || d.Name() == "dist"):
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
	eachFile(t, func(repo fs.FS, file string) {
		// The tools that test the Windows package are never installed.
		if !strings.HasSuffix(file, ".go") || strings.HasSuffix(file, "_test.go") || strings.HasPrefix(file, "installers/msix/") {
			return
		}
		src, err := fs.ReadFile(repo, file)
		if err != nil {
			t.Fatal(err)
		}
		set := token.NewFileSet()
		tree, err := parser.ParseFile(set, file, src, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		from := map[string]string{} // a package's name in this file -> its path
		for _, i := range tree.Imports {
			p := strings.Trim(i.Path.Value, `"`)
			name := strings.TrimSuffix(path.Base(p), ".go")
			if i.Name != nil {
				name = i.Name.Name
			}
			from[name] = p
		}
		check := func(e ast.Expr, names map[string][]string) {
			sel, ok := e.(*ast.SelectorExpr)
			if !ok {
				return
			}
			pkg, ok := sel.X.(*ast.Ident)
			if !ok {
				return
			}
			for _, name := range names[from[pkg.Name]] {
				if sel.Sel.Name == name {
					t.Errorf("%s: %s.%s opens a connection past indre's guards", set.Position(sel.Pos()), pkg.Name, name)
				}
			}
		}
		ast.Inspect(tree, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.SelectorExpr:
				check(n, opens)
			case *ast.CompositeLit:
				check(n.Type, made)
			}
			return true
		})
	})
}
