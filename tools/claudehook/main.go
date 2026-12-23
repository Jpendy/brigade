// Command claudehook is Claude Code's PostToolUse hook (ADR-0001 §2, the Claude hooks layer).
// After Claude edits a file it runs the same check CI runs on that file, so a broken rule
// shows up inside the agent loop instead of minutes later in CI.
//
// Claude Code sends the tool call as JSON on stdin. Exit 2 is the only code whose stderr
// Claude sees after a PostToolUse hook, so every failure, including a broken setup, exits 2.
// The hook is built and then run, not started with `go run`, because `go run` exits 1
// whatever the program's own exit code.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
)

// hookInput is the part of Claude Code's PostToolUse payload the hook reads.
type hookInput struct {
	ToolInput struct {
		FilePath string `json:"file_path"`
	} `json:"tool_input"`
}

// runner runs a check in dir and returns its combined output.
type runner func(dir string, args []string) ([]byte, error)

func main() {
	os.Exit(run(os.Stdin, os.Stderr, os.Getenv("CLAUDE_PROJECT_DIR"), execRunner))
}

// run lints the edited file and returns the hook's exit code: 0 to pass, 2 to show stderr to Claude.
func run(stdin io.Reader, stderr io.Writer, root string, check runner) int {
	if root == "" {
		return fail(stderr, "claudehook setup error: CLAUDE_PROJECT_DIR is not set\n")
	}
	var input hookInput
	if err := json.NewDecoder(stdin).Decode(&input); err != nil {
		return fail(stderr, "claudehook setup error: reading the hook input: %v\n", err)
	}
	args := command(root, input.ToolInput.FilePath)
	if args == nil {
		return 0
	}
	out, err := check(root, args)
	if err != nil {
		return fail(stderr, "%s failed: %v\n%s", strings.Join(args, " "), err, out)
	}
	return 0
}

// fail writes the message for Claude and returns exit code 2. A failed write has nowhere to go.
func fail(stderr io.Writer, format string, args ...any) int {
	_, _ = fmt.Fprintf(stderr, format, args...)
	return 2
}

// command returns the check for a file edited under root, or nil when none applies.
// Every check goes through a task, so the hook and CI share one definition (ADR-0001: one config per check).
// A Go file lints its whole package, so typecheck and depguard see the package as CI does, and then runs the
// architecture tests, which hold the layer rules (ADR-0006).
// Keep in step with the `if` filters in .claude/settings.json: a file they don't match never reaches here.
func command(root string, file string) []string {
	rel, err := filepath.Rel(root, file)
	if err != nil {
		return nil
	}
	rel = filepath.ToSlash(rel)
	if strings.HasPrefix(rel, "../") {
		return nil
	}
	switch {
	case path.Ext(rel) == ".go":
		return []string{"task", "hook:go", "PKGS=./" + path.Dir(rel)}
	case path.Dir(rel) == "migrations" && path.Ext(rel) == ".sql":
		return []string{"task", "lint:squawk", "FILES=" + rel}
	case strings.HasPrefix(rel, "proto/") && path.Ext(rel) == ".proto":
		return []string{"task", "hook:proto"}
	}
	return nil
}

func execRunner(dir string, args []string) ([]byte, error) {
	cmd := exec.Command(args[0], args[1:]...) //nolint:gosec // G204: args come from command(), so the program is always task
	cmd.Dir = dir
	return cmd.CombinedOutput()
}
