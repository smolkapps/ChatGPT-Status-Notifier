package verify

import "time"

type Status string

const (
	StatusPass             Status = "PASS"
	StatusSelectorBroken   Status = "SELECTOR_BROKEN"
	StatusBlockedAuth      Status = "BLOCKED_AUTH"
	StatusBlockedChallenge Status = "BLOCKED_CHALLENGE"
	StatusInconclusive     Status = "INCONCLUSIVE"
	StatusSkipped          Status = "SKIPPED"
	StatusError            Status = "ERROR"
)

type StepResult struct {
	Name       string `json:"name"`
	Status     Status `json:"status"`
	DurationMs int64  `json:"duration_ms"`
	Output     string `json:"output,omitempty"`
}

// ControlDescriptor captures sanitized, non-sensitive attributes of buttons/controls
// around the AI chat composer so an autofix agent can update broken selectors without seeing chat content.
type ControlDescriptor struct {
	Tag        string `json:"tag"`
	ID         string `json:"id,omitempty"`
	Class      string `json:"class,omitempty"`
	TestID     string `json:"data_testid,omitempty"`
	AriaLabel  string `json:"aria_label,omitempty"`
	DataState  string `json:"data_state,omitempty"`
	Role       string `json:"role,omitempty"`
	RenderType string `json:"data_test_render_type,omitempty"`
	Text       string `json:"text,omitempty"`
	Visible    bool   `json:"visible"`
}

type ProviderProbeResult struct {
	Provider              string              `json:"provider"`
	URL                   string              `json:"url"`
	FinalURL              string              `json:"final_url,omitempty"`
	Status                Status              `json:"status"`
	IdleDetected          bool                `json:"idle_detected"`
	PromptSubmitted       bool                `json:"prompt_submitted"`
	ResponseStreamed      bool                `json:"response_streamed"`
	StreamedCharsDelta    int                 `json:"streamed_chars_delta"`
	StreamingDetected     bool                `json:"streaming_detected"`
	CompletedDetected     bool                `json:"completed_detected"`
	TitleExclamationSeen  bool                `json:"title_exclamation_seen"`
	IdleControls          []ControlDescriptor `json:"idle_controls,omitempty"`
	StreamingOnlyControls []ControlDescriptor `json:"streaming_only_controls,omitempty"`
	Detail                string              `json:"detail,omitempty"`
	DurationMs            int64               `json:"duration_ms"`
}

type VerificationReport struct {
	RunID             string                `json:"run_id"`
	StartedAt         time.Time             `json:"started_at"`
	FinishedAt        time.Time             `json:"finished_at"`
	Runner            string                `json:"runner"`
	OverallStatus     Status                `json:"overall_status"`
	LocalChecks       []StepResult          `json:"local_checks,omitempty"`
	SandboxChecks     []StepResult          `json:"sandbox_checks,omitempty"`
	AddonSmoke        *StepResult           `json:"addon_smoke,omitempty"`
	ProviderProbes    []ProviderProbeResult `json:"provider_probes,omitempty"`
	AutoFixTriggered  bool                  `json:"autofix_triggered"`
	AutoFixBranch     string                `json:"autofix_branch,omitempty"`
	AutoFixPRURL      string                `json:"autofix_pr_url,omitempty"`
	AutoFixSummary    string                `json:"autofix_summary,omitempty"`
	BrokenProviders   []string              `json:"broken_providers,omitempty"`
	BlockedProviders  []string              `json:"blocked_providers,omitempty"`
	PassedProviders   []string              `json:"passed_providers,omitempty"`
	SandboxIDVerified string                `json:"sandbox_id_verified,omitempty"`
}

// ComputeSummary rolls up step & probe results into OverallStatus and BrokenProviders.
// Only confirmed SELECTOR_BROKEN probes mark a provider eligible for automated selector repair.
func (r *VerificationReport) ComputeSummary() {
	r.BrokenProviders = nil
	r.BlockedProviders = nil
	r.PassedProviders = nil

	hasHardError := false
	for _, s := range r.LocalChecks {
		if s.Status == StatusError {
			hasHardError = true
		}
	}
	for _, s := range r.SandboxChecks {
		if s.Status == StatusError {
			hasHardError = true
		}
	}
	if r.AddonSmoke != nil && r.AddonSmoke.Status == StatusError {
		hasHardError = true
	}
	for _, p := range r.ProviderProbes {
		switch p.Status {
		case StatusSelectorBroken:
			r.BrokenProviders = append(r.BrokenProviders, p.Provider)
		case StatusPass:
			r.PassedProviders = append(r.PassedProviders, p.Provider)
		case StatusBlockedAuth, StatusBlockedChallenge:
			r.BlockedProviders = append(r.BlockedProviders, p.Provider)
		case StatusError:
			hasHardError = true
		}
	}

	switch {
	case len(r.BrokenProviders) > 0:
		r.OverallStatus = StatusSelectorBroken
	case hasHardError:
		r.OverallStatus = StatusError
	case len(r.PassedProviders) > 0:
		r.OverallStatus = StatusPass
	case len(r.BlockedProviders) > 0:
		r.OverallStatus = StatusBlockedAuth
	default:
		r.OverallStatus = StatusPass
	}
}

// IsDue returns true when lastRun is zero or at least intervalDays have elapsed since lastRun.
func IsDue(lastRun, now time.Time, intervalDays int) bool {
	if intervalDays <= 0 {
		intervalDays = 28
	}
	if lastRun.IsZero() {
		return true
	}
	return now.Sub(lastRun) >= time.Duration(intervalDays)*24*time.Hour
}
