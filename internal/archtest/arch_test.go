// Package archtest checks the domain structure (ADR-0003, ADR-0006), data access (ADR-0002) and test (ADR-0001)
// rules that the compiler and lint can't express, and that the docs site matches the domains (#23). The compiler
// enforces most of the layering: each domain's db package sits under the domain's internal/, and the transport is a
// separate package that sees only the service's exported API. These tests pin what the compiler relies on: the
// layout, each layer's imports, the exported API (api/<domain>.txt), and that no db or pgx type is in it. Each Test
// function's comment names the rule it checks. The Claude hook runs them after each Go edit (task hook:go), and CI
// runs them with the other tests.
package archtest

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// modulePath is the import path prefix of this module's packages.
const modulePath = "github.com/Jpendy/brigade/"

// internalPath is the import path prefix of this module's internal packages.
const internalPath = modulePath + "internal/"

// pgxPath is pgx's module path. Its packages (pgx, pgxpool, pgconn, pgtype) are all under it.
const pgxPath = "github.com/jackc/pgx"

// isShared reports whether name is one of the folders under internal/ that are shared code, not domains.
// Every other folder is a domain and gets every check, so a new domain is checked from its first file.
// Adding a shared package means adding it here, which the guardrail flag marks for review.
func isShared(name string) bool {
	switch name {
	case "archtest", "auth", "config", "connecterr", "gen", "httpjson", "httpmw", "testdb":
		return true
	}
	return false
}

// mayUseDB reports whether shared package name may import pgx: testdb starts Postgres for tests, and archtest
// only reads code. The other shared packages are imported by transports, so they follow the transport's rules.
func mayUseDB(name string) bool {
	return name == "testdb" || name == "archtest"
}

// isTransport reports whether sub is the name of domain d's transport package (ADR-0006 §2): <d>http, whose Connect
// handler serves both gRPC and JSON (ADR-0008 §3).
func isTransport(d, sub string) bool {
	return sub == d+"http"
}

// TestDomainLayers checks each domain's layout and its service package (ADR-0006 §2, §3; ADR-0003 §2, §5).
func TestDomainLayers(t *testing.T) {
	for _, d := range findDomains(t, "..") {
		for _, p := range checkDomain(filepath.Join("..", d), d) {
			t.Errorf("%s: %s", d, p)
		}
	}
}

// TestLayerImports checks what each layer imports (ADR-0006 §2). Every import is declared in the file,
// so unlike a check on names, nothing can reach around it.
func TestLayerImports(t *testing.T) {
	for _, d := range findDomains(t, "..") {
		for _, p := range importProblems(filepath.Join("..", d), d) {
			t.Errorf("%s: %s", d, p)
		}
	}
}

// TestSharedImports checks that shared packages a transport can import (httpjson) follow the transport's import
// rule, so they can't carry the database into the transport (ADR-0006 §3).
func TestSharedImports(t *testing.T) {
	entries, err := os.ReadDir("..")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !e.IsDir() || !isShared(e.Name()) || mayUseDB(e.Name()) {
			continue
		}
		for _, p := range sharedImportProblems(filepath.Join("..", e.Name())) {
			t.Errorf("%s: %s", e.Name(), p)
		}
	}
}

// sharedImportProblems returns each import in the shared package in dir that the transport's rule forbids.
func sharedImportProblems(dir string) []string {
	fset, files, err := parseNonTest(dir)
	if err != nil {
		return []string{err.Error()}
	}
	var problems []string
	for _, f := range files {
		for _, imp := range f.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			if why := transportBan(p); why != "" {
				pos := fset.Position(imp.Pos())
				problems = append(problems, fmt.Sprintf("%s:%d imports %s; %s. Transports import shared packages, so these follow the transport's rule (ADR-0006 §3)", filepath.Base(pos.Filename), pos.Line, p, why))
			}
		}
	}
	return problems
}

// TestNoCrossDomainConstruction checks that a domain receives other domains' services instead of
// building them (ADR-0003 §5). main and tests may call any domain's New; a domain's own code may not.
func TestNoCrossDomainConstruction(t *testing.T) {
	domains := findDomains(t, "..")
	isDomain := make(map[string]bool, len(domains))
	for _, d := range domains {
		isDomain[d] = true
	}
	for _, d := range domains {
		for _, dir := range domainPackages(filepath.Join("..", d), d) {
			calls, err := crossDomainNews(dir, d, isDomain)
			if err != nil {
				t.Fatal(err)
			}
			for _, c := range calls {
				t.Errorf("%s: %s; take the service as a parameter and let main build it (ADR-0003 §5)", d, c)
			}
		}
	}
}

// findDomains returns the folders under internal/ that are domains: every folder that isn't shared code.
func findDomains(t *testing.T, internal string) []string {
	t.Helper()
	entries, err := os.ReadDir(internal)
	if err != nil {
		t.Fatal(err)
	}
	var domains []string
	for _, e := range entries {
		if e.IsDir() && !isShared(e.Name()) {
			domains = append(domains, e.Name())
		}
	}
	if len(domains) == 0 {
		t.Fatalf("found no domains in %s", internal)
	}
	return domains
}

// domainPackages returns the folders of domain d's hand-written packages: the service and each transport.
func domainPackages(dir, d string) []string {
	dirs := []string{dir}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if e.IsDir() && isTransport(d, e.Name()) {
			dirs = append(dirs, filepath.Join(dir, e.Name()))
		}
	}
	return dirs
}

// checkDomain returns every way domain d, in dir, breaks the layout or the service rules.
func checkDomain(dir, d string) []string {
	var problems []string
	// The layout the compiler relies on (ADR-0006 §2): the db package under internal/, where only this domain can
	// import it, and transports named so the import rules find them. Any other package could hold a route around them.
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []string{err.Error()}
	}
	for _, e := range entries {
		switch {
		case !e.IsDir(), isTransport(d, e.Name()):
		case e.Name() == "internal":
			inner, err := os.ReadDir(filepath.Join(dir, "internal"))
			if err != nil {
				return append(problems, err.Error())
			}
			for _, i := range inner {
				if i.Name() != d+"db" {
					problems = append(problems, "has internal/"+i.Name()+"; a domain's internal/ holds only its sqlc package, "+d+"db (ADR-0006 §2)")
				}
			}
			problems = append(problems, dbProblems(dir, d)...)
		default:
			problems = append(problems, "has the folder "+e.Name()+"; a domain's only subfolders are internal/ (for "+d+"db) and its transports, such as "+d+"http (ADR-0006 §2)")
		}
	}
	for _, tdir := range domainPackages(dir, d)[1:] {
		// A transport is one package. A package nested in it could import the db package (it is inside the
		// domain's folder, so the compiler allows it) and hand it to the transport under an unchecked path.
		inner, err := os.ReadDir(tdir)
		if err != nil {
			return append(problems, err.Error())
		}
		for _, i := range inner {
			if i.IsDir() {
				problems = append(problems, "has the folder "+filepath.Base(tdir)+"/"+i.Name()+"; a transport is one package, with no packages inside it (ADR-0006 §2)")
			}
		}
		_, files, err := parseNonTest(tdir)
		if err != nil {
			return append(problems, err.Error())
		}
		if !slices.ContainsFunc(files, func(f *ast.File) bool { return declaresFunc(f, "Register") }) {
			problems = append(problems, filepath.Base(tdir)+" doesn't declare Register; the transport wires itself (ADR-0003 §5)")
		}
	}

	fset, files, err := parseNonTest(dir)
	if err != nil {
		return append(problems, err.Error())
	}
	if len(files) == 0 {
		return append(problems, "has no service package: no non-test Go files in internal/"+d+" (ADR-0006 §2)")
	}
	// Every domain has the same shape, so callers and the next domain find it in one place (ADR-0006 §2).
	if !slices.ContainsFunc(files, func(f *ast.File) bool { return declaresType(f, "Service") }) {
		problems = append(problems, "declares no type Service; a domain's service type is "+d+".Service (ADR-0006 §2)")
	}
	if !slices.ContainsFunc(files, func(f *ast.File) bool { return declaresFunc(f, "New") }) {
		problems = append(problems, "declares no func New; main builds the service with "+d+".New (ADR-0006 §2, ADR-0003 §5)")
	}
	for _, f := range files {
		name := filepath.Base(fset.Position(f.Package).Filename)
		// ADR-0003 §2: service types are plain Go; tags (json, db, ...) belong on the transport's types.
		ast.Inspect(f, func(n ast.Node) bool {
			if field, ok := n.(*ast.Field); ok && field.Tag != nil {
				problems = append(problems, fmt.Sprintf("%s:%d has a struct tag %s; tags belong on the transport's types (ADR-0003 §2)", name, fset.Position(field.Pos()).Line, field.Tag.Value))
			}
			return true
		})
		problems = append(problems, leakedRows(fset, f)...)
	}
	return problems
}

// sqlcHeader is the first line of every file sqlc generates.
const sqlcHeader = "// Code generated by sqlc. DO NOT EDIT."

// dbProblems returns each file in domain d's sqlc package that sqlc doesn't generate (ADR-0003 §1: the repository
// has no logic beyond the query). sqlc diff checks the generated files' contents but ignores extra files, so the
// names are pinned here: db.go, models.go, and <name>.sql.go for each <name>.sql in the domain's folder.
func dbProblems(dir, d string) []string {
	dbDir := filepath.Join(dir, "internal", d+"db")
	entries, err := os.ReadDir(dbDir)
	if err != nil {
		return nil // a domain with no database
	}
	var problems []string
	for _, e := range entries {
		name := e.Name()
		where := "internal/" + d + "db/" + name
		if e.IsDir() {
			problems = append(problems, "has the folder "+where+"; the sqlc package holds only sqlc's output (ADR-0003 §1)")
			continue
		}
		query, isQueryFile := strings.CutSuffix(name, ".go")
		_, statErr := os.Stat(filepath.Join(dir, query))
		if name != "db.go" && name != "models.go" && (!isQueryFile || !strings.HasSuffix(query, ".sql") || statErr != nil) {
			problems = append(problems, "has "+where+", which sqlc doesn't generate; the repository has no logic beyond the query (ADR-0003 §1)")
			continue
		}
		b, err := fs.ReadFile(os.DirFS(dbDir), name)
		if err != nil {
			return append(problems, err.Error())
		}
		if first, _, _ := strings.Cut(string(b), "\n"); strings.TrimSpace(first) != sqlcHeader {
			problems = append(problems, where+" doesn't start with sqlc's header; regenerate it with task generate (ADR-0002 §1)")
		}
	}
	return problems
}

// importProblems returns each import in domain d's packages that breaks ADR-0006 §2.
func importProblems(dir, d string) []string {
	var problems []string
	for i, pdir := range domainPackages(dir, d) {
		fset, files, err := parseNonTest(pdir)
		if err != nil {
			return append(problems, err.Error())
		}
		isService := i == 0
		for _, f := range files {
			name, _ := filepath.Rel(dir, fset.Position(f.Package).Filename)
			name = filepath.ToSlash(name)
			for _, imp := range f.Imports {
				p, _ := strconv.Unquote(imp.Path.Value)
				line := fset.Position(imp.Pos()).Line
				// The leak checks match db and pgx types by their package name, so the name must be there.
				if imp.Name != nil && imp.Name.Name == "." {
					problems = append(problems, fmt.Sprintf("%s:%d dot-imports %s; import it by name (ADR-0006 §2)", name, line, p))
				}
				switch {
				case isService && isTestDB(p):
					problems = append(problems, fmt.Sprintf("%s:%d imports %s; %s", name, line, p, testDBBan))
				case isService && (isPkgOrSub(p, "net/http") || isPkgOrSub(p, "encoding/json") || isPkgOrSub(p, internalPath+"httpjson")):
					problems = append(problems, fmt.Sprintf("%s:%d imports %s; the service has no HTTP or JSON, which belong in the transport (ADR-0003 §1)", name, line, p))
				case isService && (genDomain(p) != "" || isPkgOrSub(p, "google.golang.org/protobuf") ||
					isPkgOrSub(p, "connectrpc.com/connect") || isPkgOrSub(p, internalPath+"connecterr")):
					problems = append(problems, fmt.Sprintf("%s:%d imports %s; the service never sees proto or Connect types, which belong in the transport (ADR-0008)", name, line, p))
				case isService && isPkgOrSub(p, internalPath+"auth"):
					problems = append(problems, fmt.Sprintf("%s:%d imports %s; the service takes the caller's ID as a parameter, which the transport passes in (ADR-0011)", name, line, p))
				case !isService && genDomain(p) != "" && genDomain(p) != d:
					problems = append(problems, fmt.Sprintf("%s:%d imports %s; a transport imports only its own domain's generated API (ADR-0008)", name, line, p))
				case !isService:
					if why := transportBan(p); why != "" {
						problems = append(problems, fmt.Sprintf("%s:%d imports %s; %s", name, line, p, why))
					}
				}
			}
		}
	}
	return problems
}

// genDomain returns the domain whose generated proto package p is, such as "orders" for
// internal/gen/brigade/orders/v1, or "" if p isn't generated proto code.
func genDomain(p string) string {
	rest, ok := strings.CutPrefix(p, internalPath+"gen/brigade/")
	if !ok {
		return ""
	}
	d, _, _ := strings.Cut(rest, "/")
	return d
}

// isPkgOrSub reports whether p is the package pkg or one under it, such as encoding/json/v2 under encoding/json.
func isPkgOrSub(p, pkg string) bool {
	return p == pkg || strings.HasPrefix(p, pkg+"/")
}

// testDBBan is why no domain package imports testdb outside its tests.
const testDBBan = "it opens a database, and only tests use it (ADR-0006 §2)"

// transportBan returns why a transport, or a shared package a transport imports, may not import p, or "" if it may.
// It is the one definition of the transport's import rule (ADR-0006 §2, §3), so TestLayerImports and
// TestSharedImports can't drift apart.
func transportBan(p string) string {
	switch {
	case isTestDB(p):
		return testDBBan
	case isPkgOrSub(p, pgxPath):
		return "the transport has no database access, so map the service's domain errors instead (ADR-0006 §2)"
	case isDomainInternal(p):
		return "the transport calls only the service's exported API (ADR-0006 §2)"
	case outsideInternal(p):
		return "from this module a transport imports only packages under internal/, which archtest checks, so no package can carry the database in (ADR-0006 §3)"
	}
	return ""
}

// outsideInternal reports whether p is one of this module's packages outside internal/, which archtest doesn't check.
func outsideInternal(p string) bool {
	return strings.HasPrefix(p, modulePath) && !strings.HasPrefix(p, internalPath)
}

// isTestDB reports whether p is testdb, which starts Postgres and hands out a pool for tests.
func isTestDB(p string) bool {
	return isPkgOrSub(p, internalPath+"testdb")
}

// isDomainInternal reports whether p is under some domain's internal/, such as its db package.
func isDomainInternal(p string) bool {
	rest, ok := strings.CutPrefix(p, internalPath)
	return ok && strings.Contains(rest, "/internal/")
}

// leakedRows returns each place f puts a db or pgx type where another package can reach it (ADR-0006 §3).
// Other packages reach only exported names, so outside a function body these types may appear only in an
// unexported struct field, in an unexported function's or method's signature, or as a plain parameter of an
// exported one: a parameter flows in, so New(pool *pgxpool.Pool) is fine. Anything else is flagged: an exported
// function's results, a function type among its parameters (a callback would hand values out), an exported or
// embedded field (in any struct, since a value of an unexported type can still be returned), a type declaration
// or alias, an interface method, or a package-level var or const.
// Go forbids methods on another package's types, so a receiver can't be a db type.
func leakedRows(fset *token.FileSet, f *ast.File) []string {
	banned := map[string]bool{}
	for _, imp := range f.Imports {
		p, _ := strconv.Unquote(imp.Path.Value)
		if !isPkgOrSub(p, pgxPath) && !isDomainInternal(p) {
			continue
		}
		name := pkgName(p)
		if imp.Name != nil {
			name = imp.Name.Name
		}
		banned[name] = true
	}
	if len(banned) == 0 {
		return nil
	}
	file := filepath.Base(fset.Position(f.Package).Filename)
	var found []string
	var flag func(n ast.Node)
	flag = func(n ast.Node) {
		ast.Inspect(n, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.StructType:
				for _, field := range n.Fields.List {
					if len(field.Names) == 0 || slices.ContainsFunc(field.Names, (*ast.Ident).IsExported) {
						flag(field.Type)
					}
				}
				return false
			case *ast.SelectorExpr:
				if x, ok := n.X.(*ast.Ident); ok && banned[x.Name] {
					found = append(found, fmt.Sprintf("%s:%d puts %s.%s where other packages can reach it; db and pgx types never leave the service (ADR-0006 §3)", file, fset.Position(n.Pos()).Line, x.Name, n.Sel.Name))
				}
			}
			return true
		})
	}
	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if !d.Name.IsExported() {
				continue
			}
			if d.Type.Results != nil {
				flag(d.Type.Results)
			}
			ast.Inspect(d.Type.Params, func(n ast.Node) bool {
				if ft, ok := n.(*ast.FuncType); ok {
					flag(ft)
					return false
				}
				return true
			})
		case *ast.GenDecl:
			if d.Tok != token.IMPORT {
				flag(d)
			}
		}
	}
	return found
}

// pkgName returns the name a package is used by when imported without an alias: the last path element, or the one
// before it when the last is a major version, so github.com/jackc/pgx/v5 is pgx.
func pkgName(p string) string {
	dir, last := path.Split(p)
	if len(last) > 1 && last[0] == 'v' && strings.Trim(last[1:], "0123456789") == "" {
		return path.Base(dir)
	}
	return last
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

// declaresType reports whether f declares a top-level type with the given name.
func declaresType(f *ast.File, name string) bool {
	for _, decl := range f.Decls {
		if gd, ok := decl.(*ast.GenDecl); ok && gd.Tok == token.TYPE {
			for _, s := range gd.Specs {
				if s.(*ast.TypeSpec).Name.Name == name {
					return true
				}
			}
		}
	}
	return false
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
