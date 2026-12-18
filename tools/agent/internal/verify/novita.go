package verify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// RunNovitaSandbox invokes scripts/novita_verify.py via uv to verify the extension
// inside an ephemeral Novita Agent Sandbox with guaranteed teardown.
func RunNovitaSandbox(ctx context.Context, repoDir, uvBin, apiKey string) ([]StepResult, string) {
	if strings.TrimSpace(apiKey) == "" {
		return []StepResult{{
			Name:   "novita-sandbox",
			Status: StatusSkipped,
			Output: "NOVITA_API_KEY not configured",
		}}, ""
	}
	if uvBin == "" {
		uvBin = "uv"
	}
	if _, err := exec.LookPath(uvBin); err != nil {
		return []StepResult{{
			Name:   "novita-sandbox",
			Status: StatusSkipped,
			Output: fmt.Sprintf("uv binary not found (%s)", uvBin),
		}}, ""
	}
	scriptPath := filepath.Join(repoDir, "tools", "agent", "scripts", "novita_verify.py")
	if _, err := os.Stat(scriptPath); err != nil {
		return []StepResult{{
			Name:   "novita-sandbox",
			Status: StatusError,
			Output: fmt.Sprintf("missing helper script: %s", scriptPath),
		}}, ""
	}

	start := time.Now()
	cmd := exec.CommandContext(ctx, uvBin, "run", "--with", "novita-sandbox==2.1.6", "python3", scriptPath, repoDir)
	// Pass NOVITA_API_KEY exclusively via environment, never on CLI arguments.
	cmd.Env = append(os.Environ(), "NOVITA_API_KEY="+apiKey)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()

	// Find the JSON line emitted by novita_verify.py (ignore any uv install lines).
	raw := strings.TrimSpace(stdout.String())
	jsonLine := ""
	for _, line := range strings.Split(raw, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "{") && strings.HasSuffix(t, "}") {
			jsonLine = t
		}
	}
	if jsonLine == "" {
		return []StepResult{{
			Name:       "novita-sandbox",
			Status:     StatusError,
			DurationMs: time.Since(start).Milliseconds(),
			Output:     fmt.Sprintf("novita sandbox runner failed (%v): %s", err, trimOutput(stderr.String()+"\n"+raw, 1000)),
		}}, ""
	}

	var parsed struct {
		SandboxID              string       `json:"sandbox_id"`
		SandboxDeletedVerified bool         `json:"sandbox_deleted_verified"`
		Steps                  []StepResult `json:"steps"`
		Error                  string       `json:"error"`
	}
	if uerr := json.Unmarshal([]byte(jsonLine), &parsed); uerr != nil {
		return []StepResult{{
			Name:       "novita-sandbox",
			Status:     StatusError,
			DurationMs: time.Since(start).Milliseconds(),
			Output:     fmt.Sprintf("parse novita output: %v", uerr),
		}}, ""
	}
	if parsed.Error != "" {
		return []StepResult{{
			Name:       "novita-sandbox",
			Status:     StatusError,
			DurationMs: time.Since(start).Milliseconds(),
			Output:     parsed.Error,
		}}, parsed.SandboxID
	}
	verifiedLabel := parsed.SandboxID
	if parsed.SandboxDeletedVerified {
		verifiedLabel += " (deleted_verified)"
	}
	return parsed.Steps, verifiedLabel
}
