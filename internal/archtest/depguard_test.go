package archtest

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"go.yaml.in/yaml/v3"
)

// TestDepguardGuardsDBPackages checks that every domain's db package has the depguard rule that keeps it
// inside the domain's service.go (ADR-0002 §2, ADR-0003 §1). depguard has no wildcards, so each new domain
// adds its own rule, and this catches the one that was forgotten or loosened.
func TestDepguardGuardsDBPackages(t *testing.T) {
	cfg, err := fs.ReadFile(os.DirFS(root), ".golangci.yml")
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, d := range findDomains(t, "..") {
		if _, err := os.Stat(filepath.Join("..", d, d+"db")); err != nil {
			continue
		}
		checked++
		for _, p := range depguardProblems(t, cfg, d) {
			t.Errorf("%s: %s", d, p)
		}
	}
	if checked == 0 {
		t.Fatal("found no domain with a <d>db package")
	}
}

// golangciConfig is the part of .golangci.yml that depguardProblems reads.
type golangciConfig struct {
	Linters struct {
		Enable   []string `yaml:"enable"`
		Settings struct {
			Depguard struct {
				Rules map[string]struct {
					Files []string       `yaml:"files"`
					Deny  []depguardDeny `yaml:"deny"`
				} `yaml:"rules"`
			} `yaml:"depguard"`
		} `yaml:"settings"`
		Exclusions struct {
			Rules []struct {
				Linters []string `yaml:"linters"`
			} `yaml:"rules"`
		} `yaml:"exclusions"`
	} `yaml:"linters"`
}

type depguardDeny struct {
	Pkg string `yaml:"pkg"`
}

// depguardProblems returns every way cfg fails to keep domain's db package inside its service.go:
// depguard isn't enabled, an exclusion rule names it, or no rule denies the package everywhere but service.go.
// Broader switches (an exclusion rule naming no linter, exclusions.paths) aren't checked; the guardrail flag
// marks any change to .golangci.yml for review.
func depguardProblems(t *testing.T, cfg []byte, domain string) []string {
	t.Helper()
	var c golangciConfig
	if err := yaml.Unmarshal(cfg, &c); err != nil {
		t.Fatal(err)
	}
	var problems []string
	if !slices.Contains(c.Linters.Enable, "depguard") {
		problems = append(problems, "depguard isn't in linters.enable")
	}
	for _, r := range c.Linters.Exclusions.Rules {
		if slices.Contains(r.Linters, "depguard") {
			problems = append(problems, "an exclusion rule turns depguard off for some files")
		}
	}
	pkg := internalPath + domain + "/" + domain + "db"
	// Exactly these files: one more "!" pattern would let another file import the package.
	files := []string{"$all", "!**/internal/" + domain + "/service.go"}
	for _, r := range c.Linters.Settings.Depguard.Rules {
		denies := slices.ContainsFunc(r.Deny, func(d depguardDeny) bool { return d.Pkg == pkg })
		if denies && slices.Equal(r.Files, files) {
			return problems
		}
	}
	return append(problems, "no depguard rule denies "+pkg+` with files exactly ["$all", "`+files[1]+`"]`)
}
