package archtest

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestSkipsGiveReason checks that every skipped test says why (ADR-0001 §2): skipping is the cheapest way
// to silence a failing test, so the reason has to be in the code for review to see.
func TestSkipsGiveReason(t *testing.T) {
	parsed := 0
	err := fs.WalkDir(os.DirFS(root), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		// Go tooling skips testdata, and dot folders (.git) hold no tests.
		if d.IsDir() && p != "." && (d.Name() == "testdata" || strings.HasPrefix(d.Name(), ".")) {
			return fs.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(p, "_test.go") {
			return nil
		}
		parsed++
		problems, err := skipProblems(filepath.Join(root, p))
		for _, pr := range problems {
			t.Errorf("%s: %s", p, pr)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	// The repo has no skips, so a walk that parses nothing would pass the same way: fail it instead.
	if parsed == 0 {
		t.Fatal("parsed no _test.go files")
	}
}

// skipProblems returns each Skip, Skipf or SkipNow call in the file that gives no reason. It matches by
// method name without type information, which is enough in test files.
func skipProblems(name string) ([]string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	var found []string
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		why := ""
		switch sel.Sel.Name {
		case "SkipNow":
			why = "SkipNow can't give a reason; use Skip"
		case "Skip", "Skipf":
			if len(call.Args) == 0 || isBlankString(call.Args[0]) {
				why = sel.Sel.Name + " has no reason"
			}
		}
		if why != "" {
			found = append(found, fmt.Sprintf("line %d: %s (ADR-0001 §2)", fset.Position(call.Pos()).Line, why))
		}
		return true
	})
	return found, nil
}

// isBlankString reports whether e is a string literal with only whitespace in it.
func isBlankString(e ast.Expr) bool {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return false
	}
	s, err := strconv.Unquote(lit.Value)
	return err == nil && strings.TrimSpace(s) == ""
}
