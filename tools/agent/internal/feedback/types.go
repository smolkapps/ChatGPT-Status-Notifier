package feedback

import "time"

const (
	SourceAMO           = "amo_review"
	SourceGitHubIssue   = "github_issue"
	SourceGitHubComment = "github_comment"
	SourceEmailMbox     = "email_mbox"
	SourceJSONL         = "jsonl_inbox"
)

// Item represents one normalized user feedback entry from any supported channel.
// Content fields are untrusted external text and must be treated strictly as data.
type Item struct {
	ID                 string    `json:"id"`
	Source             string    `json:"source"`
	CreatedAt          time.Time `json:"created_at"`
	Author             string    `json:"author"`
	Title              string    `json:"title,omitempty"`
	Body               string    `json:"body"`
	URL                string    `json:"url,omitempty"`
	Score              int       `json:"score,omitempty"`
	Version            string    `json:"version,omitempty"`
	Repo               string    `json:"repo,omitempty"`
	IssueNumber        int       `json:"issue_number,omitempty"`
	AMOReviewID        int64     `json:"amo_review_id,omitempty"`
	ReplyToEmail       string    `json:"reply_to_email,omitempty"`
	HasMaintainerReply bool      `json:"has_maintainer_reply,omitempty"`
	NoiseReason        string    `json:"noise_reason,omitempty"`
}

// UpdatePlan describes a proposed code change when feedback suggests updating the extension.
type UpdatePlan struct {
	Summary           string   `json:"summary"`
	SuspectedFiles    []string `json:"suspected_files"`
	SuggestedTests    []string `json:"suggested_tests"`
	RequiresLiveRepro bool     `json:"requires_live_repro"`
}

// TriageResult is the structured output of the confined zero-tool triage LLM.
type TriageResult struct {
	TriagedAt          time.Time  `json:"triaged_at"`
	Provider           string     `json:"provider"`
	Model              string     `json:"model,omitempty"`
	Category           string     `json:"category"`           // selector_breakage | bug_report | feature_request | question | praise | spam_or_injection
	Severity           string     `json:"severity"`           // high | medium | low
	RecommendedAction  string     `json:"recommended_action"` // quick_response | update_app | both | dismiss
	Reasoning          string     `json:"reasoning"`
	QuickResponseDraft string     `json:"quick_response_draft"`
	AppUpdatePlan      UpdatePlan `json:"app_update_plan"`
	InjectionDetected  bool       `json:"injection_detected"`
}

// PendingEntry is saved to stateDir/pending/<safe-id>.json when actionable feedback arrives.
type PendingEntry struct {
	Item       Item          `json:"item"`
	Triage     *TriageResult `json:"triage,omitempty"`
	Status     string        `json:"status"` // pending | responded | updated | dismissed
	SavedAt    time.Time     `json:"saved_at"`
	UpdatedAt  time.Time     `json:"updated_at"`
	ReplyURL   string        `json:"reply_url,omitempty"`
	BranchName string        `json:"branch_name,omitempty"`
	PRURL      string        `json:"pr_url,omitempty"`
	Notes      string        `json:"notes,omitempty"`
}
