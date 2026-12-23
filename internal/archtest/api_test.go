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
	for _, problem := range apiProblems(t, "..", apiDir, os.Getenv("UPDATE_API") == "1") {
		t.Error(problem)
	}
}

// apiProblems compares each domain under internal with its pinned file in pins, or rewrites the files when update
// is set. A domain with no file fails, so a new domain's first exports are reviewed too, and so does a file with
// no domain, left over from a removed or renamed one.
func apiProblems(t *testing.T, internal string, pins string, update bool) []string {
	t.Helper()
	domains := findDomains(t, internal)
	var problems []string
	for _, domain := range domains {
		got, err := apiSurface(filepath.Join(internal, domain))
		if err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(pins, domain+".txt")
		if update {
			header := "# The exported API of internal/" + domain + " (ADR-0006 §3). Generated; regenerate with UPDATE_API=1 go test ./internal/archtest -run TestExportedAPIPinned\n"
			if err := os.WriteFile(file, []byte(header+strings.Join(got, "\n")+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			continue
		}
		content, err := fs.ReadFile(os.DirFS(pins), domain+".txt")
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: no pinned API (%v); if the domain is new, generate it with UPDATE_API=1 (see TestExportedAPIPinned)", domain, err))
			continue
		}
		for _, problem := range apiDiff(parseAPI(string(content)), got) {
			problems = append(problems, fmt.Sprintf("%s: %s; if the change is deliberate, regenerate %s (see TestExportedAPIPinned)", domain, problem, file))
		}
	}
	files, err := filepath.Glob(filepath.Join(pins, "*.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if domain := strings.TrimSuffix(filepath.Base(file), ".txt"); !slices.Contains(domains, domain) {
			problems = append(problems, fmt.Sprintf("%s pins the API of %s, which isn't a domain under internal/; delete it", file, domain))
		}
	}
	return problems
}

// parseAPI returns the API lines in a pinned file, skipping comments and blank lines.
func parseAPI(text string) []string {
	var lines []string
	for line := range strings.Lines(text) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			lines = append(lines, line)
		}
	}
	return lines
}

// apiDiff names each line that is in only one of the pinned and the current API.
func apiDiff(pinned []string, current []string) []string {
	var out []string
	for _, line := range current {
		if !slices.Contains(pinned, line) {
			out = append(out, "exports "+line+", which isn't pinned")
		}
	}
	for _, line := range pinned {
		if !slices.Contains(current, line) {
			out = append(out, "pins "+line+", which the code no longer exports")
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
	for _, file := range files {
		for _, decl := range file.Decls {
			switch decl := decl.(type) {
			case *ast.FuncDecl:
				if !decl.Name.IsExported() {
					continue
				}
				if decl.Recv == nil {
					lines = append(lines, "func "+decl.Name.Name+signature(decl.Type))
				} else {
					lines = append(lines, "method ("+types.ExprString(decl.Recv.List[0].Type)+") "+decl.Name.Name+signature(decl.Type))
				}
			case *ast.GenDecl:
				lines = append(lines, genDeclAPI(decl)...)
			}
		}
	}
	slices.Sort(lines)
	return lines, nil
}

// genDeclAPI returns the API lines for the exported names in a type, var or const declaration.
func genDeclAPI(decl *ast.GenDecl) []string {
	var lines []string
	for _, spec := range decl.Specs {
		switch spec := spec.(type) {
		case *ast.TypeSpec:
			// An unexported type adds no line of its own, but its exported fields and interface methods are listed:
			// embedded in an exported type, they are promoted and callable from other packages.
			exported := spec.Name.IsExported()
			name := "type " + spec.Name.Name + typeParams(spec.TypeParams)
			switch typeExpr := spec.Type.(type) {
			case *ast.StructType:
				if exported {
					lines = append(lines, name+" struct")
				}
				for _, field := range typeExpr.Fields.List {
					for _, fieldName := range fieldNames(field) {
						lines = append(lines, name+" struct, "+fieldName+" "+types.ExprString(field.Type))
					}
				}
			case *ast.InterfaceType:
				if exported {
					lines = append(lines, name+" interface")
				}
				for _, method := range typeExpr.Methods.List {
					if len(method.Names) == 0 {
						// An embedded interface or type constraint: any change to it changes the method set.
						lines = append(lines, name+" interface, embedded "+types.ExprString(method.Type))
						continue
					}
					for _, methodName := range fieldNames(method) {
						lines = append(lines, name+" interface, "+methodName+signature(method.Type.(*ast.FuncType)))
					}
				}
			default:
				if !exported {
					continue
				}
				if spec.Assign.IsValid() {
					lines = append(lines, name+" = "+types.ExprString(spec.Type))
				} else {
					lines = append(lines, name+" "+types.ExprString(spec.Type))
				}
			}
		case *ast.ValueSpec:
			kind := "var "
			if decl.Tok == token.CONST {
				kind = "const "
			}
			for _, ident := range spec.Names {
				if !ident.IsExported() {
					continue
				}
				if spec.Type != nil {
					lines = append(lines, kind+ident.Name+" "+types.ExprString(spec.Type))
				} else {
					lines = append(lines, kind+ident.Name)
				}
			}
		}
	}
	return lines
}

// fieldNames returns the exported names a field adds: its exported names, or "embedded" for an embedded field
// whose type's name is exported (the line then reads "embedded *T").
func fieldNames(field *ast.Field) []string {
	var names []string
	for _, ident := range field.Names {
		if ident.IsExported() {
			names = append(names, ident.Name)
		}
	}
	if len(field.Names) == 0 {
		if ast.IsExported(embeddedName(field.Type)) {
			names = append(names, "embedded")
		}
	}
	return names
}

// embeddedName returns the field name Go gives an embedded type: its type name without package or pointer.
func embeddedName(expr ast.Expr) string {
	switch expr := expr.(type) {
	case *ast.StarExpr:
		return embeddedName(expr.X)
	case *ast.SelectorExpr:
		return expr.Sel.Name
	case *ast.Ident:
		return expr.Name
	case *ast.IndexExpr:
		return embeddedName(expr.X)
	case *ast.IndexListExpr:
		return embeddedName(expr.X)
	}
	return ""
}

// typeParams prints a type's type parameters with their constraints, such as [T any], or "" for none.
func typeParams(list *ast.FieldList) string {
	if list == nil {
		return ""
	}
	var params []string
	for _, field := range list.List {
		for _, ident := range field.Names {
			params = append(params, ident.Name+" "+types.ExprString(field.Type))
		}
	}
	return "[" + strings.Join(params, ", ") + "]"
}

// signature prints a function's type parameters, parameters and results without their names,
// such as (context.Context, uuid.UUID) (Order, error).
func signature(funcType *ast.FuncType) string {
	var builder strings.Builder
	if funcType.TypeParams != nil {
		fmt.Fprintf(&builder, "[%s]", fieldTypes(funcType.TypeParams))
	}
	fmt.Fprintf(&builder, "(%s)", fieldTypes(funcType.Params))
	if funcType.Results != nil {
		results := fieldTypes(funcType.Results)
		if len(funcType.Results.List) == 1 && len(funcType.Results.List[0].Names) <= 1 {
			builder.WriteString(" " + results)
		} else {
			builder.WriteString(" (" + results + ")")
		}
	}
	return builder.String()
}

// fieldTypes prints a field list's types, one per name, separated by commas.
func fieldTypes(list *ast.FieldList) string {
	var typeStrings []string
	for _, field := range list.List {
		for range max(1, len(field.Names)) {
			typeStrings = append(typeStrings, types.ExprString(field.Type))
		}
	}
	return strings.Join(typeStrings, ", ")
}
