package archtest

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The ADR-0002 check that squawk can't express. Where the pool is opened (§1) is forbidigo's
// job in .golangci.yml; TestLintFlagsFixture is its self-test. The schema, ID and money conventions
// (§2, §3, §4) need the migrated database, so they are checked in internal/testdb/schema_test.go.

// root is the repo root; go test runs in internal/archtest.
const root = "../.."

// TestMigrationsSetTimeouts checks that every migration sets both timeouts before anything else
// (ADR-0002 §5). Squawk asks for them only before a lock on an existing table.
func TestMigrationsSetTimeouts(t *testing.T) {
	for name, sql := range readSQL(t, filepath.Join(root, "migrations")) {
		for _, problem := range migrationProblems(sql) {
			t.Errorf("%s: %s (ADR-0002 §5)", name, problem)
		}
	}
}

// readSQL returns the contents of each .sql file in dir, by file name.
func readSQL(t *testing.T, dir string) map[string]string {
	t.Helper()
	fsys := os.DirFS(dir)
	names, err := fs.Glob(fsys, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	if len(names) == 0 {
		t.Fatalf("found no .sql files in %s", dir)
	}
	files := make(map[string]string, len(names))
	for _, name := range names {
		content, err := fs.ReadFile(fsys, name)
		if err != nil {
			t.Fatal(err)
		}
		files[name] = string(content)
	}
	return files
}

// migrationProblems names each timeout the SQL doesn't set before its first other statement.
func migrationProblems(sql string) []string {
	set := map[string]bool{}
	for stmt := range strings.SplitSeq(stripSQLComments(sql), ";") {
		stmt = strings.ToLower(strings.Join(strings.Fields(stmt), " "))
		if stmt == "" {
			continue
		}
		name, ok := strings.CutPrefix(stmt, "set local ")
		if !ok {
			break
		}
		name, _, _ = strings.Cut(name, " ")
		set[name] = true
	}
	var problems []string
	for _, name := range []string{"lock_timeout", "statement_timeout"} {
		if !set[name] {
			problems = append(problems, "doesn't SET LOCAL "+name+" before its first other statement")
		}
	}
	return problems
}

// stripSQLComments removes -- line comments. Migrations don't use block comments or put "--" in strings.
func stripSQLComments(sql string) string {
	lines := strings.Split(sql, "\n")
	for i, line := range lines {
		lines[i], _, _ = strings.Cut(line, "--")
	}
	return strings.Join(lines, "\n")
}
