package testdb

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// TestSchemaConventions checks the migrated database against ADR-0002's ID (§3) and money (§4)
// conventions, which squawk and archtest can't see in the SQL text. It reads every table outside
// the system schemas, so a new domain's schema is checked with no list to update. It needs Docker,
// so the after-edit hook doesn't run it; task test and CI do.
func TestSchemaConventions(t *testing.T) {
	pool := Start(t)

	t.Run("Migrations", func(t *testing.T) {
		problems, checked := schemaProblems(t, pool)
		for _, p := range problems {
			t.Error(p)
		}
		// Before the fixture loads, every column comes from the migrations: none means the query skips them.
		if checked == 0 {
			t.Error("checked no id or *_cents column in the migrated schemas")
		}
	})

	// The self-test: the same query must flag each break in the fixture schema, and nothing else.
	t.Run("FlagFixture", func(t *testing.T) {
		sql, err := os.ReadFile(filepath.Join("testdata", "schema_breaks.sql"))
		if err != nil {
			t.Fatal(err)
		}
		// No arguments, so pgx uses the simple protocol, which runs a multi-statement script.
		if _, err := pool.Exec(t.Context(), string(sql)); err != nil {
			t.Fatalf("load fixture: %v", err)
		}
		want := []string{
			`fixture.bigint_ids.id is bigint with default "", want uuid with default uuidv7() (ADR-0002 §3)`,
			"fixture.money.int_cents is integer, want bigint (ADR-0002 §4)",
			"fixture.money.positive_cents has no CHECK (positive_cents >= 0) (ADR-0002 §4)",
			"fixture.money.unchecked_cents has no CHECK (unchecked_cents >= 0) (ADR-0002 §4)",
			"fixture.money.unenforced_cents has no CHECK (unenforced_cents >= 0) (ADR-0002 §4)",
			"fixture.money.unvalidated_cents has no CHECK (unvalidated_cents >= 0) (ADR-0002 §4)",
			`fixture.random_ids.id is uuid with default "gen_random_uuid()", want uuid with default uuidv7() (ADR-0002 §3)`,
		}
		if got, _ := schemaProblems(t, pool); !slices.Equal(got, want) {
			t.Errorf("schemaProblems:\ngot  %q\nwant %q", got, want)
		}
	})
}

// conventionColumns lists every id and *_cents column of a regular or partitioned table outside
// the system schemas, with its type, its default, and whether it has a one-column CHECK that is
// validated, enforced and exactly `<column> >= 0`.
const conventionColumns = `
SELECT n.nspname || '.' || c.relname,
       a.attname,
       format_type(a.atttypid, a.atttypmod),
       coalesce(pg_get_expr(d.adbin, d.adrelid), ''),
       EXISTS (
           SELECT FROM pg_constraint k
           WHERE k.conrelid = c.oid AND k.contype = 'c' AND k.conkey = ARRAY[a.attnum]
             AND k.convalidated AND k.conenforced
             AND pg_get_expr(k.conbin, k.conrelid) = '(' || quote_ident(a.attname) || ' >= 0)'
       )
FROM pg_attribute a
JOIN pg_class c ON c.oid = a.attrelid
JOIN pg_namespace n ON n.oid = c.relnamespace
LEFT JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
WHERE c.relkind IN ('r', 'p') AND a.attnum > 0 AND NOT a.attisdropped
  AND n.nspname NOT IN ('pg_catalog', 'information_schema') AND n.nspname NOT LIKE 'pg\_%'
  AND (a.attname = 'id' OR a.attname LIKE '%\_cents')
ORDER BY 1, 2`

// schemaProblems names each id or *_cents column that breaks ADR-0002 §3 or §4, sorted by column,
// and counts the columns it checked.
func schemaProblems(t *testing.T, pool *pgxpool.Pool) (problems []string, checked int) {
	t.Helper()
	rows, err := pool.Query(t.Context(), conventionColumns)
	if err != nil {
		t.Fatalf("query columns: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		checked++
		var table, name, typ, def string
		var hasCheck bool
		if err := rows.Scan(&table, &name, &typ, &def, &hasCheck); err != nil {
			t.Fatal(err)
		}
		col, isID := table+"."+name, name == "id"
		switch {
		case isID && (typ != "uuid" || def != "uuidv7()"):
			problems = append(problems, fmt.Sprintf("%s is %s with default %q, want uuid with default uuidv7() (ADR-0002 §3)", col, typ, def))
		case !isID && typ != "bigint":
			problems = append(problems, fmt.Sprintf("%s is %s, want bigint (ADR-0002 §4)", col, typ))
		case !isID && !hasCheck:
			problems = append(problems, fmt.Sprintf("%s has no CHECK (%s >= 0) (ADR-0002 §4)", col, name))
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return problems, checked
}
