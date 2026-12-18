package verify

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// RunLocalChecks runs JS syntax checks, Node unit tests, and optional local web-ext lint.
func RunLocalChecks(ctx context.Context, repoDir string) []StepResult {
	var results []StepResult

	// 1. JS syntax check across root + edge-build.
	results = append(results, runStep("js-syntax", func() (Status, string) {
		files := []string{"background.js", "content_script.js", "popup.js", "options.js", "sounds.js"}
		edgeMatches, _ := filepath.Glob(filepath.Join(repoDir, "edge-build", "*.js"))
		var checked []string
		for _, f := range files {
			full := filepath.Join(repoDir, f)
			if _, err := os.Stat(full); err == nil {
				checked = append(checked, full)
			}
		}
		checked = append(checked, edgeMatches...)
		for _, full := range checked {
			cmd := exec.CommandContext(ctx, "node", "--check", full)
			out, err := cmd.CombinedOutput()
			if err != nil {
				return StatusError, fmt.Sprintf("%s: %s", filepath.Base(full), strings.TrimSpace(string(out)))
			}
		}
		return StatusPass, fmt.Sprintf("checked %d JS files", len(checked))
	}))

	// 2. Node regression tests (tests/*.test.cjs).
	results = append(results, runStep("node-unit-tests", func() (Status, string) {
		matches, _ := filepath.Glob(filepath.Join(repoDir, "tests", "*.test.cjs"))
		if len(matches) == 0 {
			return StatusSkipped, "no tests/*.test.cjs found"
		}
		args := append([]string{"--test"}, matches...)
		cmd := exec.CommandContext(ctx, "node", args...)
		cmd.Dir = repoDir
		out, err := cmd.CombinedOutput()
		if err != nil {
			return StatusError, trimOutput(string(out), 1500)
		}
		return StatusPass, trimOutput(string(out), 800)
	}))

	// 3. Optional local web-ext lint if installed.
	results = append(results, runStep("local-web-ext-lint", func() (Status, string) {
		bin, err := exec.LookPath("web-ext")
		if err != nil {
			return StatusSkipped, "web-ext not installed locally (covered by Novita sandbox / CI)"
		}
		cmd := exec.CommandContext(ctx, bin, "lint", "--source-dir=.", "--self-hosted")
		cmd.Dir = repoDir
		out, err := cmd.CombinedOutput()
		if err != nil {
			return StatusError, trimOutput(string(out), 1500)
		}
		return StatusPass, trimOutput(string(out), 600)
	}))

	return results
}

func runStep(name string, fn func() (Status, string)) StepResult {
	start := time.Now()
	st, out := fn()
	return StepResult{
		Name:       name,
		Status:     st,
		DurationMs: time.Since(start).Milliseconds(),
		Output:     out,
	}
}

func trimOutput(s string, max int) string {
	s = strings.TrimSpace(s)
	if len(s) <= max {
		return s
	}
	return s[len(s)-max:]
}

func runCmdCapture(ctx context.Context, dir, bin string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	return buf.String(), err
}
