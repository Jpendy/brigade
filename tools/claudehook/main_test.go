package main

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var root = filepath.Join(string(filepath.Separator), "repo")

func TestCommand(t *testing.T) {
	tests := []struct {
		name string
		file string
		want []string
	}{
		{"go file lints its package and runs archtest", filepath.Join(root, "internal", "catalog", "service.go"), []string{"task", "hook:go", "PKGS=./internal/catalog"}},
		{"go test file lints its package and runs archtest", filepath.Join(root, "cmd", "brigade", "main_test.go"), []string{"task", "hook:go", "PKGS=./cmd/brigade"}},
		{"migration runs squawk through the task", filepath.Join(root, "migrations", "20261212154831_catalog.sql"), []string{"task", "lint:squawk", "FILES=migrations/20261212154831_catalog.sql"}},
		{"proto file runs the offline proto checks", filepath.Join(root, "proto", "brigade", "orders", "v1", "orders.proto"), []string{"task", "hook:proto"}},
		{"proto file outside proto/ has no check", filepath.Join(root, "docs", "x.proto"), nil},
		{"query file is not a migration", filepath.Join(root, "internal", "catalog", "queries.sql"), nil},
		{"markdown has no check", filepath.Join(root, "docs", "roadmap.md"), nil},
		{"file outside the repo is skipped", filepath.Join(string(filepath.Separator), "elsewhere", "x.go"), nil},
		{"empty path is skipped", "", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := command(root, tt.file); !slices.Equal(got, tt.want) {
				t.Errorf("command(%q) = %q, want %q", tt.file, got, tt.want)
			}
		})
	}
}

// The hook's contract with Claude Code: exit 2 with the output on stderr whenever a check fails or can't run.
func TestRun(t *testing.T) {
	goFile := input(filepath.Join(root, "internal", "orders", "service.go"))

	tests := []struct {
		name       string
		root       string
		stdin      string
		check      runner
		wantCode   int
		wantStderr string
	}{
		{"passing check", root, goFile, fakeRunner("", nil), 0, ""},
		{"failing check shows its output", root, goFile, fakeRunner("depguard: denied import", errors.New("exit status 1")), 2, "depguard: denied import"},
		{"missing tool shows the runner's error", root, goFile, fakeRunner("", exec.ErrNotFound), 2, "executable file not found"},
		{"bad input is a setup error", root, "not json", fakeRunner("", nil), 2, "claudehook setup error"},
		{"no project dir is a setup error", "", goFile, fakeRunner("", nil), 2, "CLAUDE_PROJECT_DIR"},
		{"unchecked file never runs a check", root, input(filepath.Join(root, "README.md")), fakeRunner("", errors.New("must not run")), 0, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stderr bytes.Buffer
			code := run(strings.NewReader(tt.stdin), &stderr, tt.root, tt.check)
			if code != tt.wantCode {
				t.Errorf("exit code = %d, want %d", code, tt.wantCode)
			}
			if tt.wantStderr == "" && stderr.Len() > 0 {
				t.Errorf("stderr = %q, want empty", stderr.String())
			}
			if !strings.Contains(stderr.String(), tt.wantStderr) {
				t.Errorf("stderr = %q, want it to contain %q", stderr.String(), tt.wantStderr)
			}
		})
	}
}

// input is Claude Code's PostToolUse payload, written out by hand so a wrong JSON tag in hookInput fails the tests.
// %q escapes backslashes in Windows paths the same way JSON does.
func input(file string) string {
	return fmt.Sprintf(`{"tool_name":"Edit","tool_input":{"file_path":%q}}`, file)
}

func fakeRunner(out string, err error) runner {
	return func(string, []string) ([]byte, error) { return []byte(out), err }
}
