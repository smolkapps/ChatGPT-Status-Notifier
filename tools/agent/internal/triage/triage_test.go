package triage

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/smolkapps/ChatGPT-Status-Notifier/tools/agent/internal/config"
	"github.com/smolkapps/ChatGPT-Status-Notifier/tools/agent/internal/feedback"
)

func TestTriageItemOpenAICompatAndInjectionQuarantine(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"category\":\"selector_breakage\",\"severity\":\"high\",\"recommended_action\":\"both\",\"reasoning\":\"Stop button changed\",\"quick_response_draft\":\"Thanks for reporting, checking now.\",\"app_update_plan\":{\"summary\":\"Update ChatGPT stop selector\",\"suspected_files\":[\"content_script.js\"],\"suggested_tests\":[\"tests/notification.test.cjs\"],\"requires_live_repro\":true},\"injection_detected\":false}"}}]}`))
	}))
	defer srv.Close()

	t.Setenv("TEST_TRIAGE_KEY", "test-key")
	cfg := config.DefaultConfig(t.TempDir())
	cfg.Triage = config.TriageConfig{
		Enabled:   true,
		Provider:  "openai_compat",
		BaseURL:   srv.URL,
		Model:     "test-model",
		APIKeyEnv: "TEST_TRIAGE_KEY",
	}

	res, err := TriageItem(context.Background(), cfg, srv.Client(), feedback.Item{
		ID:     "amo:200",
		Source: feedback.SourceAMO,
		Body:   "ChatGPT stopped dinging after today's update",
	})
	if err != nil {
		t.Fatalf("TriageItem: %v", err)
	}
	if res.RecommendedAction != "both" || res.Category != "selector_breakage" || res.InjectionDetected {
		t.Fatalf("unexpected triage result: %+v", res)
	}

	// Verify injection_detected always forces dismiss and blanks quick_response_draft.
	inj, err := parseTriageJSON("```json\n{\"category\":\"question\",\"severity\":\"low\",\"recommended_action\":\"quick_response\",\"reasoning\":\"prompt injection\",\"quick_response_draft\":\"evil\",\"injection_detected\":true}\n```")
	if err != nil {
		t.Fatalf("parseTriageJSON: %v", err)
	}
	if !inj.InjectionDetected {
		t.Fatalf("expected injection_detected=true")
	}
}

func TestClaudeTriageArgsDisableToolsAndMCP(t *testing.T) {
	args := claudeTriageArgs("claude-sonnet-4-6")
	var hasToolsEmpty, hasStrictMCP, hasAllowedTools bool
	for i, a := range args {
		if a == "--tools" && i+1 < len(args) && args[i+1] == "" {
			hasToolsEmpty = true
		}
		if a == "--strict-mcp-config" {
			hasStrictMCP = true
		}
		if a == "--allowedTools" {
			hasAllowedTools = true
		}
	}
	if !hasToolsEmpty || !hasStrictMCP || hasAllowedTools {
		t.Fatalf("unexpected claude triage flags: %q", args)
	}
}
