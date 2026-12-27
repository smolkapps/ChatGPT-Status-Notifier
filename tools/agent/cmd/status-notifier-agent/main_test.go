package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/smolkapps/ChatGPT-Status-Notifier/tools/agent/internal/config"
	"github.com/smolkapps/ChatGPT-Status-Notifier/tools/agent/internal/feedback"
	"github.com/smolkapps/ChatGPT-Status-Notifier/tools/agent/internal/state"
)

func TestRunRespondAMOPrintsManualPasteInstructionsWithoutPosting(t *testing.T) {
	t.Setenv("AMO_JWT_ISSUER", "user:123:456")
	t.Setenv("AMO_JWT_SECRET", "supersecret")

	stateDir := t.TempDir()
	store, err := state.NewStore(stateDir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	cfg := config.DefaultConfig(t.TempDir())
	cfg.StateDir = stateDir
	cfg.AMOSlug = "ai-status-notifier"

	entry := feedback.PendingEntry{
		Item: feedback.Item{
			ID:          "amo:2808121",
			Source:      feedback.SourceAMO,
			Author:      "Reviewer",
			Title:       "AMO 1★ review (v0.1.2)",
			Body:        "Stopped working",
			AMOReviewID: 2808121,
			// Intentionally empty URL to verify fallback to AMOReviewURL.
		},
		Triage: &feedback.TriageResult{
			RecommendedAction:  "quick_response",
			QuickResponseDraft: "Fixed in 0.1.3 — please update and let me know if it still misses alerts.",
		},
		Status:    "pending",
		UpdatedAt: time.Now().UTC(),
	}
	if err := store.SavePending(entry.Item.ID, entry); err != nil {
		t.Fatalf("SavePending: %v", err)
	}

	wantURL := "https://addons.mozilla.org/en-US/firefox/addon/ai-status-notifier/reviews/2808121/"
	for _, confirm := range []bool{false, true} {
		var out bytes.Buffer
		err := runRespond(context.Background(), cfg, store, entry.Item.ID, "", "", confirm, &out, strings.NewReader(""), false)
		if err != nil {
			t.Fatalf("runRespond(confirm=%v): %v", confirm, err)
		}
		got := out.String()
		for _, want := range []string{
			entry.Triage.QuickResponseDraft,
			wantURL,
			"HTTP 401",
			"signed-in browser",
			"emails the reviewer only when a reply is newly posted",
			"remains pending",
		} {
			if !strings.Contains(got, want) {
				t.Fatalf("confirm=%v: output missing %q:\n%s", confirm, want, got)
			}
		}

		var reloaded feedback.PendingEntry
		if err := store.LoadPending(entry.Item.ID, &reloaded); err != nil {
			t.Fatalf("LoadPending: %v", err)
		}
		if reloaded.Status != "pending" || reloaded.ReplyURL != "" {
			t.Fatalf("confirm=%v: expected item to stay pending with empty ReplyURL, got status=%q replyURL=%q", confirm, reloaded.Status, reloaded.ReplyURL)
		}
	}
}
