// Package archtest checks the domain structure rules that lint can't express (ADR-0003).
// depguard covers the import rules; this covers file layout and struct tags.
package archtest

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"testing"
)

// notYetLayered lists domains that don't follow ADR-0003 yet, each with the ticket that moves it.
// The test fails if an exempt domain already passes, so a stale entry can't linger.
var notYetLayered = map[string]string{
	"catalog": "#20",
}

func TestDomainLayers(t *testing.T) {
	// go test runs in the package's folder, so internal/ is the parent.
	internal := ".."
	domains := findDomains(t, internal)
	if len(domains) == 0 {
		t.Fatal("found no domains: a domain is a folder under internal/ with a <name>db package")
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

// findDomains returns the folders under internal/ that own a generated db package (ADR-0002).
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
		if _, err := os.Stat(filepath.Join(internal, e.Name(), e.Name()+"db")); err == nil {
			domains = append(domains, e.Name())
		}
	}
	return domains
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
