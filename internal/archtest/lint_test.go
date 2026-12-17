package archtest

import (
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestNoSuppressedBans checks that no Go file switches off a repo-wide ban with a nolint comment (ADR-0006 §1).
// nolintlint accepts any suppression that names a linter and gives a reason, so without this check one comment in
// a domain file could switch off depguard (database/sql, ORMs, database mocks), forbidigo (pools outside main, fresh
// contexts, the environment, unstructured logs), sloglint (logs without the request's context) or gochecknoglobals
// without touching a guardrail file. Fixtures under testdata are skipped: they break rules on purpose.
func TestNoSuppressedBans(t *testing.T) {
	fsys := os.DirFS(root)
	err := fs.WalkDir(fsys, ".", func(p string, e fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case e.IsDir() && p != "." && (e.Name() == "testdata" || strings.HasPrefix(e.Name(), ".")):
			return fs.SkipDir
		case e.IsDir() || !strings.HasSuffix(p, ".go"):
			return nil
		}
		b, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		for _, prob := range suppressionProblems(string(b)) {
			t.Errorf("%s: %s", p, prob)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// nolintList matches a nolint comment's linter list, written as golangci-lint documents it: //nolint:a,b.
// Other spellings it accepts (capitals, spaces) would be deliberate evasion, which is review's job (ADR-0006 §1).
var nolintList = regexp.MustCompile(`//nolint:([\w,-]+)`)

// suppressionProblems returns each nolint comment in src that names a linter enforcing a repo-wide ban, or all.
func suppressionProblems(src string) []string {
	var problems []string
	for i, line := range strings.Split(src, "\n") {
		for _, m := range nolintList.FindAllStringSubmatch(line, -1) {
			for _, name := range strings.Split(m[1], ",") {
				switch name {
				case "depguard", "forbidigo", "gochecknoglobals", "sloglint", "all":
					problems = append(problems, fmt.Sprintf("line %d switches off %s; its ban holds everywhere, so change the code or, with the owner, the rule in .golangci.yml (ADR-0006 §1)", i+1, name))
				}
			}
		}
	}
	return problems
}
