package verify

import (
	"testing"
	"time"
)

func TestIsDue(t *testing.T) {
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	if !IsDue(time.Time{}, now, 28) {
		t.Fatalf("zero lastRun must be due")
	}
	if IsDue(now.Add(-27*24*time.Hour), now, 28) {
		t.Fatalf("27 days ago should not yet be due for 28-day cadence")
	}
	if !IsDue(now.Add(-28*24*time.Hour), now, 28) {
		t.Fatalf("28 days ago should be due")
	}
}

func TestShouldAutoFixGating(t *testing.T) {
	blocked := &VerificationReport{
		ProviderProbes: []ProviderProbeResult{
			{Provider: "claude", Status: StatusBlockedAuth},
			{Provider: "perplexity", Status: StatusBlockedChallenge},
			{Provider: "gemini", Status: StatusInconclusive},
			{Provider: "chatgpt", Status: StatusPass},
		},
	}
	blocked.ComputeSummary()
	if ShouldAutoFix(blocked) {
		t.Fatalf("ShouldAutoFix must NEVER trigger on auth/challenge/inconclusive/pass")
	}
	if blocked.OverallStatus != StatusPass {
		t.Fatalf("expected PASS when at least one provider passed and none broke/errored, got %s", blocked.OverallStatus)
	}

	broken := &VerificationReport{
		ProviderProbes: []ProviderProbeResult{
			{Provider: "chatgpt", Status: StatusSelectorBroken},
			{Provider: "claude", Status: StatusBlockedAuth},
		},
	}
	broken.ComputeSummary()
	if !ShouldAutoFix(broken) {
		t.Fatalf("ShouldAutoFix must trigger on SELECTOR_BROKEN")
	}
	if broken.OverallStatus != StatusSelectorBroken {
		t.Fatalf("expected SELECTOR_BROKEN, got %s", broken.OverallStatus)
	}
	if len(broken.BrokenProviders) != 1 || broken.BrokenProviders[0] != "chatgpt" {
		t.Fatalf("unexpected BrokenProviders: %v", broken.BrokenProviders)
	}
}

func TestChallengeAndAuthDetection(t *testing.T) {
	if detectChallenge("Just a moment...", "Checking if the site connection is secure") == "" {
		t.Fatalf("expected Cloudflare challenge detection")
	}
	if detectChallenge("ChatGPT", "Ask anything") != "" {
		t.Fatalf("normal page should not trigger challenge detection")
	}
	if !detectAuthGate("https://claude.ai/login", "Claude", "Continue with Google") {
		t.Fatalf("expected auth gate detection on claude login")
	}
}
