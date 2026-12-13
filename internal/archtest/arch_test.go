// Package archtest checks the domain structure rules that lint can't express (ADR-0003).
// depguard covers the import rules; this covers file layout, struct tags and cross-domain wiring.
package archtest

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// notYetLayered lists domains that don't follow ADR-0003 yet, each with the ticket that moves it.
// The test fails if an exempt domain already passes, so a stale entry can't linger.
var notYetLayered = map[string]string{}

func TestDomainLayers(t *testing.T) {
	// go test runs in the package's folder, so internal/ is the parent.
	internal := ".."
	domains := findDomains(t, internal)
	if len(domains) == 0 {
		t.Fatal("found no domains: a domain is a folder under internal/ with an exported Register function or a <name>db package")
	}
	for _, d := range domains {
		problems := checkDomain(filepath.Join(internal, d))
		ticket, exempt := notYetLayered[d]
		switch {
		case exempt && len(problems) == 0:
			t.Errorf("%s now follows ADR-0003: remove its notYetLayered entry (%s)", d, ticket)
		case exempt:
			t.Logf("%s: %d problems, exempt until %s", d, len(problems), ticket)
		default:
			for _, p := range problems {
				t.Errorf("%s: %s", d, p)
			}
		}
	}
}

// internalPath is the import path prefix of this module's internal packages.
const internalPath = "github.com/Jpendy/brigade/internal/"

// TestNoCrossDomainConstruction checks that a domain receives other domains' services instead of
// building them (ADR-0003 §5). main and tests may call any domain's New; a domain's own code may not.
func TestNoCrossDomainConstruction(t *testing.T) {
	internal := ".."
	domains := findDomains(t, internal)
	isDomain := make(map[string]bool, len(domains))
	for _, d := range domains {
		isDomain[d] = true
	}
	for _, d := range domains {
		calls, err := crossDomainNews(filepath.Join(internal, d), d, isDomain)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range calls {
			t.Errorf("%s: %s; take the service as a parameter and let main build it (ADR-0003 §5)", d, c)
		}
	}
}

// crossDomainNews returns each place a non-test file in dir refers to New from another domain's package.
func crossDomainNews(dir, self string, isDomain map[string]bool) ([]string, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return nil, err
	}
	var found []string
	fset := token.NewFileSet()
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, file, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		// The local names this file uses for other domains' packages: the alias, or the last path element.
		others := map[string]bool{}
		for _, imp := range f.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			d, ok := strings.CutPrefix(p, internalPath)
			if !ok || d == self || !isDomain[d] {
				continue
			}
			name := path.Base(d)
			if imp.Name != nil {
				name = imp.Name.Name
			}
			others[name] = true
		}
		ast.Inspect(f, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "New" {
				return true
			}
			if x, ok := sel.X.(*ast.Ident); ok && others[x.Name] {
				found = append(found, fmt.Sprintf("%s calls %s.New", fset.Position(sel.Pos()), x.Name))
			}
			return true
		})
	}
	return found, nil
}

// findDomains returns the folders under internal/ that are domains: they expose an exported
// Register function (ADR-0003 §5), or own a generated db package (ADR-0002). Either is enough,
// so a domain without a database is still checked.
func findDomains(t *testing.T, internal string) []string {
	t.Helper()
	entries, err := os.ReadDir(internal)
	if err != nil {
		t.Fatal(err)
	}
	var domains []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(internal, e.Name())
		_, err := os.Stat(filepath.Join(dir, e.Name()+"db"))
		hasDB := err == nil
		hasRegister, err := declaresRegister(dir)
		if err != nil {
			t.Fatal(err)
		}
		if hasDB || hasRegister {
			domains = append(domains, e.Name())
		}
	}
	return domains
}

// declaresRegister reports whether a non-test Go file in dir declares a top-level func Register.
func declaresRegister(dir string) (bool, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return false, err
	}
	fset := token.NewFileSet()
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return false, err
		}
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == "Register" {
				return true, nil
			}
		}
	}
	return false, nil
}

// checkDomain returns every way the domain breaks ADR-0003's layout and type rules.
func checkDomain(dir string) []string {
	var problems []string
	for _, f := range []string{"handler.go", "service.go"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			problems = append(problems, "missing "+f)
		}
	}
	service := filepath.Join(dir, "service.go")
	if _, err := os.Stat(service); err != nil {
		return problems
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, service, nil, 0)
	if err != nil {
		return append(problems, "parse service.go: "+err.Error())
	}
	// Service types are plain Go: tags (json, db, ...) belong on the transport's types in handler.go.
	ast.Inspect(file, func(n ast.Node) bool {
		if f, ok := n.(*ast.Field); ok && f.Tag != nil {
			problems = append(problems, fmt.Sprintf("service.go:%d has a struct tag %s; tags belong on handler.go's types", fset.Position(f.Pos()).Line, f.Tag.Value))
		}
		return true
	})
	return problems
}
