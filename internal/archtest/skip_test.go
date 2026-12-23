package archtest

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
	"testing"
)

// TestSkipsGiveReason checks that every skipped test says why (ADR-0001 §2): skipping is the cheapest way
// to silence a failing test, so the reason has to be in the code for review to see.
func TestSkipsGiveReason(t *testing.T) {
	eachGoFile(t, "_test.go", skipProblems)
}

// skipProblems returns each Skip, Skipf or SkipNow call in the file that gives no reason. It matches by
// method name without type information, which is enough in test files.
func skipProblems(name string) ([]string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	var found []string
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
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

// isBlankString reports whether expr is a string literal with only whitespace in it.
func isBlankString(expr ast.Expr) bool {
	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return false
	}
	text, err := strconv.Unquote(lit.Value)
	return err == nil && strings.TrimSpace(text) == ""
}
