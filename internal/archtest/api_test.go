package archtest

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// apiDir holds one file per domain listing its service package's exported API.
const apiDir = "api"

// TestExportedAPIPinned checks that each domain's exported API matches api/<domain>.txt (ADR-0006 §3).
// An exported name can be called by any package, so capitalizing one is a design change. The file makes
// that change show up in the diff, and the api-change flag labels the PR and comments the exported lines
// added and removed (#61).
// After a deliberate API change, regenerate the files with:
//
//	UPDATE_API=1 go test ./internal/archtest -run TestExportedAPIPinned
func TestExportedAPIPinned(t *testing.T) {
	for _, p := range apiProblems(t, "..", apiDir, os.Getenv("UPDATE_API") == "1") {
		t.Error(p)
	}
}

// apiProblems compares each domain under internal with its pinned file in pins, or rewrites the files when update
// is set. A domain with no file fails, so a new domain's first exports are reviewed too, and so does a file with
// no domain, left over from a removed or renamed one.
func apiProblems(t *testing.T, internal, pins string, update bool) []string {
	t.Helper()
	domains := findDomains(t, internal)
	var problems []string
	for _, d := range domains {
		got, err := apiSurface(filepath.Join(internal, d))
		if err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(pins, d+".txt")
		if update {
			header := "# The exported API of internal/" + d + " (ADR-0006 §3). Generated; regenerate with UPDATE_API=1 go test ./internal/archtest -run TestExportedAPIPinned\n"
			if err := os.WriteFile(file, []byte(header+strings.Join(got, "\n")+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			continue
		}
		b, err := fs.ReadFile(os.DirFS(pins), d+".txt")
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: no pinned API (%v); if the domain is new, generate it with UPDATE_API=1 (see TestExportedAPIPinned)", d, err))
			continue
		}
		for _, p := range apiDiff(parseAPI(string(b)), got) {
			problems = append(problems, fmt.Sprintf("%s: %s; if the change is deliberate, regenerate %s (see TestExportedAPIPinned)", d, p, file))
		}
	}
	files, err := filepath.Glob(filepath.Join(pins, "*.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if d := strings.TrimSuffix(filepath.Base(f), ".txt"); !slices.Contains(domains, d) {
			problems = append(problems, fmt.Sprintf("%s pins the API of %s, which isn't a domain under internal/; delete it", f, d))
		}
	}
	return problems
}

// parseAPI returns the API lines in a pinned file, skipping comments and blank lines.
func parseAPI(s string) []string {
	var lines []string
	for l := range strings.Lines(s) {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
			lines = append(lines, l)
		}
	}
	return lines
}

// apiDiff names each line that is in only one of the pinned and the current API.
func apiDiff(pinned, current []string) []string {
	var out []string
	for _, l := range current {
		if !slices.Contains(pinned, l) {
			out = append(out, "exports "+l+", which isn't pinned")
		}
	}
	for _, l := range pinned {
		if !slices.Contains(current, l) {
			out = append(out, "pins "+l+", which the code no longer exports")
		}
	}
	return out
}

// apiSurface returns, sorted, one line per exported name in the package in dir: functions, methods on any type,
// types with their exported fields and interface methods (also those of unexported types), vars and consts. Parameter names are left out, so only
// a change other packages can see changes a line.
func apiSurface(dir string) ([]string, error) {
	_, files, err := parseNonTest(dir)
	if err != nil {
		return nil, err
	}
	var lines []string
	for _, f := range files {
		for _, decl := range f.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if !d.Name.IsExported() {
					continue
				}
				if d.Recv == nil {
					lines = append(lines, "func "+d.Name.Name+signature(d.Type))
				} else {
					lines = append(lines, "method ("+types.ExprString(d.Recv.List[0].Type)+") "+d.Name.Name+signature(d.Type))
				}
			case *ast.GenDecl:
				lines = append(lines, genDeclAPI(d)...)
			}
		}
	}
	slices.Sort(lines)
	return lines, nil
}

// genDeclAPI returns the API lines for the exported names in a type, var or const declaration.
func genDeclAPI(d *ast.GenDecl) []string {
	var lines []string
	for _, spec := range d.Specs {
		switch s := spec.(type) {
		case *ast.TypeSpec:
			// An unexported type adds no line of its own, but its exported fields and interface methods are listed:
			// embedded in an exported type, they are promoted and callable from other packages.
			exported := s.Name.IsExported()
			name := "type " + s.Name.Name + typeParams(s.TypeParams)
			switch tt := s.Type.(type) {
			case *ast.StructType:
				if exported {
					lines = append(lines, name+" struct")
				}
				for _, field := range tt.Fields.List {
					for _, n := range fieldNames(field) {
						lines = append(lines, name+" struct, "+n+" "+types.ExprString(field.Type))
					}
				}
			case *ast.InterfaceType:
				if exported {
					lines = append(lines, name+" interface")
				}
				for _, m := range tt.Methods.List {
					if len(m.Names) == 0 {
						// An embedded interface or type constraint: any change to it changes the method set.
						lines = append(lines, name+" interface, embedded "+types.ExprString(m.Type))
						continue
					}
					for _, n := range fieldNames(m) {
						lines = append(lines, name+" interface, "+n+signature(m.Type.(*ast.FuncType)))
					}
				}
			default:
				if !exported {
					continue
				}
				if s.Assign.IsValid() {
					lines = append(lines, name+" = "+types.ExprString(s.Type))
				} else {
					lines = append(lines, name+" "+types.ExprString(s.Type))
				}
			}
		case *ast.ValueSpec:
			kind := "var "
			if d.Tok == token.CONST {
				kind = "const "
			}
			for _, n := range s.Names {
				if !n.IsExported() {
					continue
				}
				if s.Type != nil {
					lines = append(lines, kind+n.Name+" "+types.ExprString(s.Type))
				} else {
					lines = append(lines, kind+n.Name)
				}
			}
		}
	}
	return lines
}

// fieldNames returns the exported names a field adds: its exported names, or "embedded" for an embedded field
// whose type's name is exported (the line then reads "embedded *T").
func fieldNames(f *ast.Field) []string {
	var names []string
	for _, n := range f.Names {
		if n.IsExported() {
			names = append(names, n.Name)
		}
	}
	if len(f.Names) == 0 {
		if ast.IsExported(embeddedName(f.Type)) {
			names = append(names, "embedded")
		}
	}
	return names
}

// embeddedName returns the field name Go gives an embedded type: its type name without package or pointer.
func embeddedName(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.StarExpr:
		return embeddedName(t.X)
	case *ast.SelectorExpr:
		return t.Sel.Name
	case *ast.Ident:
		return t.Name
	case *ast.IndexExpr:
		return embeddedName(t.X)
	case *ast.IndexListExpr:
		return embeddedName(t.X)
	}
	return ""
}

// typeParams prints a type's type parameters with their constraints, such as [T any], or "" for none.
func typeParams(fl *ast.FieldList) string {
	if fl == nil {
		return ""
	}
	var ps []string
	for _, f := range fl.List {
		for _, n := range f.Names {
			ps = append(ps, n.Name+" "+types.ExprString(f.Type))
		}
	}
	return "[" + strings.Join(ps, ", ") + "]"
}

// signature prints a function's type parameters, parameters and results without their names,
// such as (context.Context, uuid.UUID) (Order, error).
func signature(ft *ast.FuncType) string {
	var b strings.Builder
	if ft.TypeParams != nil {
		fmt.Fprintf(&b, "[%s]", fieldTypes(ft.TypeParams))
	}
	fmt.Fprintf(&b, "(%s)", fieldTypes(ft.Params))
	if ft.Results != nil {
		r := fieldTypes(ft.Results)
		if len(ft.Results.List) == 1 && len(ft.Results.List[0].Names) <= 1 {
			b.WriteString(" " + r)
		} else {
			b.WriteString(" (" + r + ")")
		}
	}
	return b.String()
}

// fieldTypes prints a field list's types, one per name, separated by commas.
func fieldTypes(fl *ast.FieldList) string {
	var ts []string
	for _, f := range fl.List {
		for range max(1, len(f.Names)) {
			ts = append(ts, types.ExprString(f.Type))
		}
	}
	return strings.Join(ts, ", ")
}
