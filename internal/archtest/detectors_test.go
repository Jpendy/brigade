package archtest

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The detectors' self-tests: each check must flag the fixture that breaks its rule
// (testdata/internal/README.md), so a detector that stops firing turns CI red.
const fixtures = "testdata/internal"

func TestFindDomainsFindsFixtures(t *testing.T) {
	got := findDomains(t, fixtures)
	want := []string{"badimports", "builder", "extrapkg", "handwritten", "layered", "leakyrows", "noregister", "noservice", "tagged", "unnamed"}
	if !slices.Equal(got, want) {
		t.Errorf("findDomains = %v, want %v", got, want)
	}
}

func TestCheckDomainFlagsFixtures(t *testing.T) {
	cases := []struct {
		domain string
		want   []string // one substring per problem, in order
	}{
		{"layered", nil},
		{"tagged", []string{"has a struct tag"}},
		{"noservice", []string{"has no service package"}},
		{"noregister", []string{"noregisterhttp doesn't declare Register"}},
		{"extrapkg", []string{"has the folder extrapkgdb", "has internal/cache", "has the folder repo", "has the folder extrapkghttp/sub"}},
		// The exported field, the embedded Queries, the alias, Pool's and Find's results, Visit's callback and
		// Tx's result from pgx's root package. The unexported fields, find's signature and New's pool parameter are allowed.
		{"leakyrows", []string{
			"service.go:12 puts rows.Row", "service.go:13 puts rows.Queries", "service.go:17 puts rows.Row",
			"service.go:19 puts pgxpool.Pool", "service.go:21 puts rows.Row", "service.go:23 puts rows.Queries",
			"service.go:29 puts pgx.Tx", "service.go:36 puts rows.Queries",
		}},
		// Hand-written files under a generated header, flagged by their names (extra.sql.go has no extra.sql),
		// and a generated name with no header.
		{"handwritten", []string{
			"has internal/handwrittendb/extra.sql.go, which sqlc doesn't generate",
			"internal/handwrittendb/models.go doesn't start with sqlc's header",
			"has internal/handwrittendb/pricing.go, which sqlc doesn't generate",
		}},
		{"unnamed", []string{"declares no type Service", "declares no func New"}},
	}
	for _, testCase := range cases {
		checkProblems(t, testCase.domain, checkDomain(filepath.Join(fixtures, testCase.domain), testCase.domain), testCase.want)
	}
}

func TestImportProblemsFlagsFixtures(t *testing.T) {
	checkProblems(t, "layered", importProblems(filepath.Join(fixtures, "layered"), "layered"), nil)
	checkProblems(t, "badimports", importProblems(filepath.Join(fixtures, "badimports"), "badimports"), []string{
		"service.go:4 imports encoding/json;", "service.go:5 imports encoding/json/v2", "service.go:6 imports net/http;",
		"service.go:7 imports net/http/httptest", "service.go:9 imports github.com/Jpendy/brigade/internal/httpjson",
		"service.go:10 imports github.com/Jpendy/brigade/internal/testdb; it opens a database",
		"service.go:11 imports github.com/Jpendy/brigade/internal/gen/brigade/badimports/v1; the service never sees proto",
		"service.go:12 imports connectrpc.com/connect; the service never sees proto",
		"service.go:13 imports google.golang.org/protobuf/types/known/timestamppb; the service never sees proto",
		"service.go:14 imports github.com/Jpendy/brigade/internal/connecterr; the service never sees proto",
		"service.go:15 imports github.com/Jpendy/brigade/internal/auth; the service takes the caller's ID",
		"badimportshttp/handler.go:6 imports github.com/jackc/pgx/v5",
		"badimportshttp/handler.go:8 imports github.com/Jpendy/brigade/pkg/dbx; from this module",
		"badimportshttp/handler.go:10 dot-imports",
		"badimportshttp/handler.go:11 imports github.com/Jpendy/brigade/internal/badimports/internal/badimportsdb",
		"badimportshttp/handler.go:12 imports github.com/Jpendy/brigade/internal/layered/internal/layereddb",
		"badimportshttp/handler.go:13 imports github.com/Jpendy/brigade/internal/testdb; it opens a database",
		"badimportshttp/handler.go:15 imports github.com/Jpendy/brigade/internal/gen/brigade/layered/v1; a transport imports only its own",
	})
}

// checkProblems fails unless there is one problem per want, each containing its want.
func checkProblems(t *testing.T, name string, got []string, want []string) {
	t.Helper()
	ok := len(got) == len(want)
	for i := range want {
		ok = ok && strings.Contains(got[i], want[i])
	}
	if !ok {
		t.Errorf("%s: want problems containing %q, got %q", name, want, got)
	}
}

func TestAPISurfaceListsFixture(t *testing.T) {
	got, err := apiSurface(filepath.Join(fixtures, "layered"))
	if err != nil {
		t.Fatal(err)
	}
	// Unexported names (note, q, pool, row) are left out, and so are parameter names.
	want := []string{
		"const Max",
		"func New(*pgxpool.Pool) *Service",
		"method (*Service) Get(context.Context, int64) (Thing, error)",
		"type ID = int64",
		"type Page[T any] struct",
		"type Page[T any] struct, Items []T",
		"type Reader interface",
		"type Reader interface, Read() error",
		"type Reader interface, embedded io.Closer",
		"type Service struct",
		"type Thing struct",
		"type Thing struct, ID int64",
		"type Thing struct, Name string",
		"var ErrMissing",
	}
	if !slices.Equal(got, want) {
		t.Errorf("apiSurface(layered) =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	leaky, err := apiSurface(filepath.Join(fixtures, "leakyrows"))
	if err != nil {
		t.Fatal(err)
	}
	// The embedded field, and the exported field of an unexported type, which embedding would promote.
	for _, wantLine := range []string{"type Service struct, embedded *rows.Queries", "type raw struct, Insert func()"} {
		if !slices.Contains(leaky, wantLine) {
			t.Errorf("apiSurface(leakyrows) misses %q: %q", wantLine, leaky)
		}
	}
}

func TestSkipProblemsFlagsFixture(t *testing.T) {
	problems, err := skipProblems("testdata/skips/skips_test.go")
	if err != nil {
		t.Fatal(err)
	}
	// Skip(), Skip("  ") and Skipf("") give no reason, and SkipNow can't; the two calls with reasons pass.
	want := []string{"line 11: Skip has no reason", "line 12: Skip has no reason", "line 13: Skipf has no reason", "line 14: SkipNow"}
	if len(problems) != len(want) {
		t.Fatalf("want %d problems, got %v", len(want), problems)
	}
	for i, wantPrefix := range want {
		if !strings.HasPrefix(problems[i], wantPrefix) {
			t.Errorf("problem %d: want prefix %q, got %q", i, wantPrefix, problems[i])
		}
	}
}

func TestSharedTypeProblemsFlagsFixture(t *testing.T) {
	problems, err := sharedTypeProblems("testdata/params/params.go")
	if err != nil {
		t.Fatal(err)
	}
	// Separate and TypeParams' [Key, Value comparable] pass; parameters, results, a func literal and an interface
	// method don't.
	checkProblems(t, "params", problems, []string{
		"line 5: first, second share one type", "line 7: count, total share one type",
		"line 12: first, second share one type", "line 16: first, second share one type",
	})
}

func TestCrossDomainNewsFlagsFixture(t *testing.T) {
	isDomain := map[string]bool{"builder": true, "layered": true, "tagged": true}
	var calls []string
	// The service and its transport, as TestNoCrossDomainConstruction walks them.
	for _, dir := range domainPackages(filepath.Join(fixtures, "builder"), "builder") {
		dirCalls, err := crossDomainNews(dir, "builder", isDomain)
		if err != nil {
			t.Fatal(err)
		}
		calls = append(calls, dirCalls...)
	}
	// One plain import and one aliased in the service, and one in the transport: all must be caught.
	want := []string{"layered.New", "tags.New", "layered.New"}
	ok := len(calls) == len(want)
	for i := range want {
		ok = ok && strings.Contains(calls[i], want[i])
	}
	if !ok || !strings.Contains(calls[2], "builderhttp") {
		t.Errorf("want calls to %v, the last in builderhttp, got %v", want, calls)
	}
}

func TestSharedImportProblemsFlagsFixture(t *testing.T) {
	checkProblems(t, "shared/leaky", sharedImportProblems("testdata/shared/leaky"), []string{
		"leaky.go:6 imports github.com/jackc/pgx/v5", "leaky.go:8 imports github.com/Jpendy/brigade/internal/orders/internal/ordersdb",
		"leaky.go:9 imports github.com/Jpendy/brigade/internal/testdb", "leaky.go:10 imports github.com/Jpendy/brigade/pkg/dbx",
	})
}

func TestSuppressionProblemsFlagsFixture(t *testing.T) {
	src, err := fs.ReadFile(os.DirFS("testdata/nolint"), "suppressed.go")
	if err != nil {
		t.Fatal(err)
	}
	checkProblems(t, "nolint", suppressionProblems(string(src)), []string{
		"line 6 switches off depguard", "line 7 switches off gochecknoglobals", "line 8 switches off forbidigo",
		"line 9 switches off all", "line 10 switches off sloglint",
	})
}

func TestAPIProblemsFlagsFixture(t *testing.T) {
	// drifted's pin is out of date both ways, pinned matches its file, unpinned has none, and gone.txt pins a
	// domain that doesn't exist. The comment lines in each pin are skipped.
	checkProblems(t, "api", apiProblems(t, "testdata/api/internal", "testdata/api/pins", false), []string{
		"drifted: exports func Extra(), which isn't pinned", "drifted: pins func Gone(), which the code no longer exports",
		"unpinned: no pinned API", "gone.txt pins the API of gone",
	})
}

func TestMigrationProblemsFlagsFixture(t *testing.T) {
	files := readSQL(t, "testdata/migrations")
	if problems := migrationProblems(files["ok.sql"]); len(problems) > 0 {
		t.Errorf("ok.sql: want no problems, got %v", problems)
	}
	if problems := migrationProblems(files["late_timeout.sql"]); len(problems) != 1 || !strings.Contains(problems[0], "statement_timeout") {
		t.Errorf("late_timeout.sql: want one problem about statement_timeout, got %v", problems)
	}
	if problems := migrationProblems(files["no_timeouts.sql"]); len(problems) != 2 || !strings.Contains(problems[0], "lock_timeout") || !strings.Contains(problems[1], "statement_timeout") {
		t.Errorf("no_timeouts.sql: want problems about lock_timeout and statement_timeout, got %v", problems)
	}
}

// TestLintFlagsFixture is the self-test for every ban golangci-lint enforces (forbidigo, depguard, sloglint, varnamelen). It runs
// golangci-lint with the repo's config, as CI does, so dropping a linter, a rule or a pattern fails it. Each file in
// internal/archtest/testdata/lintbans breaks one ban, and every break must be reported; a new ban adds its fixture
// file there and its message here. cmd/brigade/testdata/lintbans/allowed.go sits where some bans are lifted, and
// checks that each exclusion covering cmd/ lifts only its own ban (ADR-0007 §4). The env exclusion doesn't cover cmd/,
// so this doesn't check it (docs/guardrails.md).
func TestLintFlagsFixture(t *testing.T) {
	out, err := lintFixtures(t)
	var bans, allowed strings.Builder
	for line := range strings.Lines(out) {
		if strings.Contains(line, "allowed.go:") {
			allowed.WriteString(line)
		} else {
			bans.WriteString(line)
		}
	}
	for _, want := range []string{
		// ADR-0002 §1: only main opens the pool, through a plain, an aliased and a dot import; pgx, not database/sql or
		// pgx's adapter for it.
		"use of `pgxpool.New` forbidden", "use of `pp.NewWithConfig` forbidden", "use of `New` forbidden",
		"import 'database/sql' is not allowed from list 'pgx-only'",
		"import 'github.com/jackc/pgx/v5/stdlib' is not allowed from list 'pgx-only'",
		// ADR-0010 §2: only internal/auth verifies tokens.
		"import 'github.com/coreos/go-oidc/v3/oidc' is not allowed from list 'tokens-only-in-auth'",
		"import 'github.com/go-jose/go-jose/v4/jwt' is not allowed from list 'tokens-only-in-auth'",
		// ADR-0011: only tests sign tokens, and only the auth middleware sets the caller.
		"import 'github.com/Jpendy/brigade/internal/auth/authtest' is not allowed from list 'test-helpers-only-in-tests'",
		"use of `auth.WithCaller` forbidden",
		// ADR-0007: no fresh contexts, no environment reads outside internal/config, slog only, with the context.
		"use of `context.Background` forbidden", "use of `context.TODO` forbidden",
		"use of `os.Getenv` forbidden", "use of `os.LookupEnv` forbidden", "use of `os.Environ` forbidden",
		"use of `log.Printf` forbidden", "use of `fmt.Println` forbidden",
		"InfoContext should be used instead (sloglint)",
		// docs/guides/go-style.md: short names outside the guide's list.
		"parameter name 'in' is too short", "variable name 'o' is too short", "return value name 'n' is too short",
	} {
		if !strings.Contains(bans.String(), want) {
			t.Errorf("want %q (golangci-lint err: %v), got:\n%s", want, err, out)
		}
	}
	if !strings.Contains(allowed.String(), "use of `os.Getenv` forbidden") {
		t.Errorf("want os.Getenv flagged under cmd/: an exclusion lifts more than its own ban; got:\n%s", out)
	}
	// names.go also uses the allowed short names listed in its header past the next line; only o, in and n may be flagged.
	// Count names.go's lines alone: the other fixtures' short names sit on lines golangci-lint reports once, for their ban.
	flagged := 0
	for line := range strings.Lines(out) {
		if strings.Contains(line, "names.go:") && strings.Contains(line, "(varnamelen)") {
			flagged++
		}
	}
	if flagged != 3 {
		t.Errorf("want varnamelen to flag only o, in and n, got %d names:\n%s", flagged, out)
	}
	for _, lifted := range []string{"context.Background", "fmt.Println"} {
		if strings.Contains(allowed.String(), lifted) {
			t.Errorf("%s is flagged under cmd/, where ADR-0007 allows it; got:\n%s", lifted, out)
		}
	}
}

// lintFixtures runs golangci-lint with the repo's config on both lint fixture folders and returns its output.
func lintFixtures(t *testing.T) (string, error) {
	t.Helper()
	// go test caches by the files this process reads, not golangci-lint's, so read its inputs here:
	// a change to the config or a fixture then reruns the test instead of reusing a cached pass.
	fsys := os.DirFS(root)
	var inputs []string
	for _, pattern := range []string{"internal/archtest/testdata/lintbans/*.go", "cmd/brigade/testdata/lintbans/*.go"} {
		matches, err := fs.Glob(fsys, pattern)
		if err != nil || len(matches) == 0 {
			t.Fatalf("no fixtures match %s (err: %v)", pattern, err)
		}
		inputs = append(inputs, matches...)
	}
	for _, file := range append(inputs, ".golangci.yml") {
		if _, err := fs.ReadFile(fsys, file); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.CommandContext(t.Context(), "golangci-lint", "run",
		"./internal/archtest/testdata/lintbans", "./cmd/brigade/testdata/lintbans")
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestDocsDomainProblemsFlagsFixture(t *testing.T) {
	checkProblems(t, "docs", docsDomainProblems("testdata/docs/architecture", []string{"alpha", "beta"}), []string{
		"domain beta has no page", "domain beta has no row", "domain beta has no box", "names ghost, which isn't a domain",
	})
}

func TestDiagramLinkProblemsFlagsFixture(t *testing.T) {
	got, err := diagramLinkProblems("testdata/docs")
	if err != nil {
		t.Fatal(err)
	}
	checkProblems(t, "diagram links", got, []string{
		`architecture/components.md:9: diagram link "../missing/" points to no page`,
		`architecture/components.md:11: diagram link "../people/#nobody" points to no heading`,
	})
}
