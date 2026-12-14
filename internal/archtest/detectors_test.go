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
	// dbonly has no Register, so it is found only through its dbonlydb package.
	want := []string{"builder", "dbonly", "layered", "noservice", "tagged"}
	if !slices.Equal(got, want) {
		t.Errorf("findDomains = %v, want %v", got, want)
	}
}

func TestCheckDomainFlagsFixtures(t *testing.T) {
	cases := map[string]string{
		"layered":   "",
		"dbonly":    "missing handler.go",
		"noservice": "missing service.go",
		"tagged":    "has a struct tag",
	}
	for domain, want := range cases {
		problems := checkDomain(filepath.Join(fixtures, domain))
		switch {
		case want == "" && len(problems) > 0:
			t.Errorf("%s: want no problems, got %v", domain, problems)
		case want != "" && (len(problems) != 1 || !strings.Contains(problems[0], want)):
			t.Errorf("%s: want one problem containing %q, got %v", domain, want, problems)
		}
	}
}

func TestCrossDomainNewsFlagsFixture(t *testing.T) {
	isDomain := map[string]bool{"builder": true, "layered": true, "tagged": true}
	calls, err := crossDomainNews(filepath.Join(fixtures, "builder"), "builder", isDomain)
	if err != nil {
		t.Fatal(err)
	}
	// One plain import and one aliased: both must be caught.
	if len(calls) != 2 || !strings.Contains(calls[0], "layered.New") || !strings.Contains(calls[1], "tags.New") {
		t.Errorf("want calls to layered.New and tags.New, got %v", calls)
	}
}

func TestMigrationProblemsFlagsFixture(t *testing.T) {
	files := readSQL(t, "testdata/migrations")
	if p := migrationProblems(files["ok.sql"]); len(p) > 0 {
		t.Errorf("ok.sql: want no problems, got %v", p)
	}
	if p := migrationProblems(files["late_timeout.sql"]); len(p) != 1 || !strings.Contains(p[0], "statement_timeout") {
		t.Errorf("late_timeout.sql: want one problem about statement_timeout, got %v", p)
	}
	if p := migrationProblems(files["no_timeouts.sql"]); len(p) != 2 || !strings.Contains(p[0], "lock_timeout") || !strings.Contains(p[1], "statement_timeout") {
		t.Errorf("no_timeouts.sql: want problems about lock_timeout and statement_timeout, got %v", p)
	}
}

// TestForbidigoFlagsPoolFixture is the self-test for the forbidigo rule in .golangci.yml that keeps
// pool opening in main (ADR-0002 §1). It runs golangci-lint with the repo's config, as CI does, so
// dropping forbidigo from the enabled linters fails it too. The fixture opens a pool through a plain,
// an aliased and a dot import.
func TestForbidigoFlagsPoolFixture(t *testing.T) {
	// go test caches by the files this process reads, not golangci-lint's, so read its inputs here:
	// a change to the config or the fixture then reruns the test instead of reusing a cached pass.
	fsys := os.DirFS(root)
	inputs, err := fs.Glob(fsys, "internal/archtest/testdata/pool/*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range append(inputs, ".golangci.yml") {
		if _, err := fs.ReadFile(fsys, f); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.CommandContext(t.Context(), "golangci-lint", "run", "./internal/archtest/testdata/pool")
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	for _, call := range []string{"`pgxpool.New`", "`pp.NewWithConfig`", "`New`"} {
		if !strings.Contains(string(out), "use of "+call+" forbidden") {
			t.Errorf("want forbidigo to flag %s (golangci-lint err: %v), got:\n%s", call, err, out)
		}
	}
}
