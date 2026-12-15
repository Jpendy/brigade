// Package archtest checks the domain structure (ADR-0003), data access (ADR-0002) and test (ADR-0001) rules that lint
// can't express. depguard and forbidigo cover the import and call rules; each Test function's comment names the rule
// it checks.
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

func TestDomainLayers(t *testing.T) {
	// go test runs in the package's folder, so internal/ is the parent.
	internal := ".."
	domains := findDomains(t, internal)
	if len(domains) == 0 {
		t.Fatal("found no domains: a domain is a folder under internal/ with a handler.go, a service.go, an exported Register function or a <name>db package")
	}
	for _, d := range domains {
		for _, p := range checkDomain(filepath.Join(internal, d)) {
			t.Errorf("%s: %s", d, p)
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
	fset, files, err := parseNonTest(dir)
	if err != nil {
		return nil, err
	}
	var found []string
	for _, f := range files {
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

// parseNonTest parses the non-test Go files directly in dir.
func parseNonTest(dir string) (*token.FileSet, []*ast.File, error) {
	names, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return nil, nil, err
	}
	fset := token.NewFileSet()
	var files []*ast.File
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, nil, err
		}
		files = append(files, f)
	}
	return fset, files, nil
}

// findDomains returns the folders under internal/ that are domains: they have a handler.go or a
// service.go (ADR-0003 §1), expose an exported Register function (§5), or own a generated db
// package (ADR-0002). Any one is enough, so a domain missing the others is still checked.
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
		hasLayer := false
		for _, name := range []string{"handler.go", "service.go", e.Name() + "db"} {
			if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
				hasLayer = true
			}
		}
		hasRegister, err := declaresRegister(dir)
		if err != nil {
			t.Fatal(err)
		}
		if hasLayer || hasRegister {
			domains = append(domains, e.Name())
		}
	}
	return domains
}

// declaresRegister reports whether a non-test Go file in dir declares a top-level func Register.
func declaresRegister(dir string) (bool, error) {
	_, files, err := parseNonTest(dir)
	if err != nil {
		return false, err
	}
	for _, f := range files {
		if declaresFunc(f, "Register") {
			return true, nil
		}
	}
	return false, nil
}

// declaresFunc reports whether f declares a top-level function (not a method) with the given name.
func declaresFunc(f *ast.File, name string) bool {
	for _, decl := range f.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == name {
			return true
		}
	}
	return false
}

// checkDomain returns every way the domain breaks ADR-0003's layout and type rules.
func checkDomain(dir string) []string {
	fset, files, err := parseNonTest(dir)
	if err != nil {
		return []string{err.Error()}
	}
	byName := make(map[string]*ast.File, len(files))
	for _, f := range files {
		byName[filepath.Base(fset.Position(f.Package).Filename)] = f
	}
	var problems []string
	// §1: the depguard globs and these checks match the layers by file name, so there are exactly two.
	for name := range byName {
		if name != "handler.go" && name != "service.go" {
			problems = append(problems, "has "+name+"; a domain's non-test Go code is only handler.go and service.go (ADR-0003 §1)")
		}
	}
	handler, service := byName["handler.go"], byName["service.go"]
	if handler == nil {
		problems = append(problems, "missing handler.go")
	} else if !declaresFunc(handler, "Register") {
		problems = append(problems, "handler.go doesn't declare Register; the transport wires itself (ADR-0003 §5)")
	}
	if service == nil {
		return append(problems, "missing service.go")
	}
	// §2: service types are plain Go: tags (json, db, ...) belong on the transport's types in handler.go.
	ast.Inspect(service, func(n ast.Node) bool {
		if f, ok := n.(*ast.Field); ok && f.Tag != nil {
			problems = append(problems, fmt.Sprintf("service.go:%d has a struct tag %s; tags belong on handler.go's types", fset.Position(f.Pos()).Line, f.Tag.Value))
		}
		return true
	})
	db := dbName(service, filepath.Base(dir))
	if db == "" {
		return problems
	}
	problems = append(problems, leakedRows(fset, service, db)...)
	if handler != nil {
		problems = append(problems, handlerReachesDB(fset, handler, service, db)...)
	}
	return problems
}

// dbName returns the name f uses for the domain's <d>db package: its alias, or <d>db. It is "" if f doesn't import it.
func dbName(f *ast.File, domain string) string {
	for _, imp := range f.Imports {
		p, _ := strconv.Unquote(imp.Path.Value)
		if p == internalPath+domain+"/"+domain+"db" {
			if imp.Name != nil {
				return imp.Name.Name
			}
			return domain + "db"
		}
	}
	return ""
}

// usesPkg reports whether n refers to anything in the package imported under the name pkg.
func usesPkg(n ast.Node, pkg string) bool {
	found := false
	ast.Inspect(n, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if x, ok := sel.X.(*ast.Ident); ok && x.Name == pkg {
				found = true
			}
		}
		return !found
	})
	return found
}

// handlerReachesDB returns each place handler.go uses a service.go struct field whose type is from the db package.
// handler.go shares the service's package, so it could call s.q.GetOrder without importing <d>db, where depguard
// can't see it (ADR-0003 §1: only the service uses the repository). Fields are matched by name.
func handlerReachesDB(fset *token.FileSet, handler, service *ast.File, db string) []string {
	fields := map[string]bool{}
	ast.Inspect(service, func(n ast.Node) bool {
		if st, ok := n.(*ast.StructType); ok {
			for _, f := range st.Fields.List {
				if usesPkg(f.Type, db) {
					for _, name := range f.Names {
						fields[name.Name] = true
					}
				}
			}
		}
		return true
	})
	var found []string
	ast.Inspect(handler, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && fields[sel.Sel.Name] {
			found = append(found, fmt.Sprintf("handler.go:%d uses the service's %s field, which holds the db package; call a service method (ADR-0003 §1)", fset.Position(sel.Pos()).Line, sel.Sel.Name))
		}
		return true
	})
	return found
}

// leakedRows returns each place service.go lets the domain's db rows out (ADR-0003 §2): any use of
// the db package (imported as db) outside a function body, apart from a named struct field of type
// <d>db.Queries or *<d>db.Queries. That covers signatures, a row wrapped in a struct, and an alias. An
// embedded or aliased Queries is flagged too: either would hand the repository's methods to handler.go.
func leakedRows(fset *token.FileSet, f *ast.File, db string) []string {
	var found []string
	var flag func(n ast.Node)
	flag = func(n ast.Node) {
		ast.Inspect(n, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.StructType:
				for _, field := range n.Fields.List {
					if len(field.Names) == 0 || !isQueries(field.Type, db) {
						flag(field)
					}
				}
				return false
			case *ast.SelectorExpr:
				if x, ok := n.X.(*ast.Ident); ok && x.Name == db {
					found = append(found, fmt.Sprintf("service.go:%d uses %s.%s outside a function body; db rows never leave the service (ADR-0003 §2)", fset.Position(n.Pos()).Line, db, n.Sel.Name))
				}
			}
			return true
		})
	}
	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			// The body may use the db package; the receiver, parameters and results may not.
			if d.Recv != nil {
				flag(d.Recv)
			}
			flag(d.Type)
		case *ast.GenDecl:
			if d.Tok != token.IMPORT {
				flag(d)
			}
		}
	}
	return found
}

// isQueries reports whether e is db.Queries or *db.Queries.
func isQueries(e ast.Expr, db string) bool {
	if star, ok := e.(*ast.StarExpr); ok {
		e = star.X
	}
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	x, ok := sel.X.(*ast.Ident)
	return ok && x.Name == db && sel.Sel.Name == "Queries"
}
