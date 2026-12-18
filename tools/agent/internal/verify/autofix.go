package verify

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/smolkapps/ChatGPT-Status-Notifier/tools/agent/internal/config"
	"github.com/smolkapps/ChatGPT-Status-Notifier/tools/agent/internal/updater"
)

// ShouldAutoFix returns true ONLY when at least one provider returned confirmed SELECTOR_BROKEN.
// Auth walls, CAPTCHAs, timeouts, and inconclusive probes must NEVER trigger automated code edits.
func ShouldAutoFix(report *VerificationReport) bool {
	if report == nil {
		return false
	}
	for _, p := range report.ProviderProbes {
		if p.Status == StatusSelectorBroken {
			return true
		}
	}
	return false
}

// RunAutoFix creates an isolated git worktree, feeds the sanitized idle vs streaming DOM control snapshots
// for every SELECTOR_BROKEN provider to the configured frontier coding agent, verifies the fix with unit tests
// AND a live re-probe against the broken provider(s), and optionally opens a Draft PR.
func RunAutoFix(ctx context.Context, cfg *config.Config, report *VerificationReport, dryRun bool) error {
	if !ShouldAutoFix(report) {
		return nil
	}
	var broken []ProviderProbeResult
	var brokenNames []string
	for _, p := range report.ProviderProbes {
		if p.Status == StatusSelectorBroken {
			broken = append(broken, p)
			brokenNames = append(brokenNames, p.Provider)
		}
	}

	evidenceJSON, _ := json.MarshalIndent(broken, "", "  ")
	prompt := fmt.Sprintf(`A scheduled 4-week live interface check detected SELECTOR_BROKEN for the following AI provider(s): %s.

The extension failed to accurately detect typing state on live page(s). Below is the sanitized DOM control evidence captured when the page was idle vs actively streaming (zero chat text or secrets included):

%s

TASK:
1. Update the broken provider selector function(s) in content_script.js so they accurately detect streaming (and do not false-positive when idle).
2. Keep edge-build/content_script.js strictly synchronized (browser.* -> chrome.*) so tests/notification.test.cjs passes.
3. Add regression tests in tests/notification.test.cjs covering the newly observed DOM attributes AND idle non-matching cases.
4. Run 'node --test tests/*.test.cjs' and 'node --check' on all root and edge-build JS files.
5. Do NOT touch .github/workflows/publish.yml, do NOT tag v*, do NOT push, and do NOT publish to AMO.
`, strings.Join(brokenNames, ", "), string(evidenceJSON))

	commitMsg := fmt.Sprintf("Fix %s streaming selectors after live UI drift check", strings.Join(brokenNames, "/"))
	prTitle := fmt.Sprintf("Auto-fix: update %s typing selectors (%s)", strings.Join(brokenNames, ", "), report.RunID)
	prBody := fmt.Sprintf("Automated 4-week verification run `%s` detected `SELECTOR_BROKEN` for: **%s**.\n\nThis draft PR updates `content_script.js`, syncs `edge-build/content_script.js`, and adds regression coverage in `tests/notification.test.cjs`.\n\nPlease review before merging; AMO publishing remains manually/tag-gated.", report.RunID, strings.Join(brokenNames, ", "))

	report.AutoFixTriggered = true
	res, err := updater.RunInWorktree(ctx, cfg, "autofix", strings.Join(brokenNames, "-"), prompt, commitMsg, prTitle, prBody, cfg.Verify.OpenDraftPR, dryRun)
	if res != nil {
		report.AutoFixBranch = res.BranchName
		report.AutoFixPRURL = res.PRURL
		report.AutoFixSummary = res.Summary
	}
	if err != nil {
		return err
	}

	// Re-probe broken providers inside the fixed worktree to confirm live recovery.
	if !dryRun && res != nil && res.WorktreeDir != "" && len(res.ChangedFiles) > 0 {
		_, reprobes := RunFirefoxSuite(ctx, FirefoxOptions{
			RepoDir:        res.WorktreeDir,
			FirefoxBinary:  cfg.Verify.FirefoxBinary,
			GeckodriverBin: cfg.Verify.GeckodriverBin,
			SourceProfile:  cfg.Verify.FirefoxProfile,
			Providers:      brokenNames,
		})
		var outcomes []string
		for _, rp := range reprobes {
			outcomes = append(outcomes, fmt.Sprintf("%s=%s", rp.Provider, rp.Status))
		}
		if len(outcomes) > 0 {
			report.AutoFixSummary += " | live re-probe: " + strings.Join(outcomes, ", ")
		}
	}
	return nil
}
