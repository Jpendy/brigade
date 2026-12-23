package archtest

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestParametersTypedSeparately checks that every parameter and named result in hand-written Go
// has its own type written out, as docs/guides/go-style.md says: `customerID uuid.UUID, orderID uuid.UUID`, not
// `customerID, orderID uuid.UUID`. No golangci-lint linter checks this (gocritic's paramTypeCombine asks for the
// opposite). Type parameters keep Go's usual form, [K, V comparable]. Generated files and testdata are skipped.
func TestParametersTypedSeparately(t *testing.T) {
	eachGoFile(t, ".go", sharedTypeProblems)
}

// eachGoFile reports check's problems for every file under the repo root whose name ends in suffix. It skips
// testdata, as Go tooling does (fixtures break rules on purpose), and dot folders (.git), which hold no Go code.
// A walk that matches nothing fails, since it would pass the same way.
func eachGoFile(t *testing.T, suffix string, check func(path string) ([]string, error)) {
	t.Helper()
	parsed := 0
	err := fs.WalkDir(os.DirFS(root), ".", func(path string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case entry.IsDir() && path != "." && (entry.Name() == "testdata" || strings.HasPrefix(entry.Name(), ".")):
			return fs.SkipDir
		case entry.IsDir() || !strings.HasSuffix(path, suffix):
			return nil
		}
		parsed++
		problems, err := check(filepath.Join(root, path))
		for _, problem := range problems {
			t.Errorf("%s: %s", path, problem)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if parsed == 0 {
		t.Fatalf("parsed no %s files", suffix)
	}
}

// sharedTypeProblems returns each parameter or result list entry in the file that gives two or more names one
// type. A generated file returns none.
func sharedTypeProblems(name string) ([]string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, nil, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil || ast.IsGenerated(file) {
		return nil, err
	}
	var found []string
	ast.Inspect(file, func(node ast.Node) bool {
		funcType, ok := node.(*ast.FuncType)
		if !ok {
			return true
		}
		for _, list := range []*ast.FieldList{funcType.Params, funcType.Results} {
			if list == nil {
				continue
			}
			for _, field := range list.List {
				if len(field.Names) < 2 {
					continue
				}
				names := make([]string, len(field.Names))
				for i, ident := range field.Names {
					names[i] = ident.Name
				}
				found = append(found, fmt.Sprintf("line %d: %s share one type; write it after each (docs/guides/go-style.md)",
					fset.Position(field.Pos()).Line, strings.Join(names, ", ")))
			}
		}
		return true
	})
	return found, nil
}
