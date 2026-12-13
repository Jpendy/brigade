package archtest

import (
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
