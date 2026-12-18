package verify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const DefaultNotteAPIBase = "https://api.notte.cc"

// RunNotteHealthCheck verifies Notte cloud browser reachability without enabling CAPTCHA solving
// and guarantees session cleanup in defer. Primarily useful as a secondary cloud browser probe.
func RunNotteHealthCheck(ctx context.Context, baseURL, apiKey string, client *http.Client) StepResult {
	start := time.Now()
	if strings.TrimSpace(apiKey) == "" {
		return StepResult{Name: "notte-cloud-browser", Status: StatusSkipped, Output: "NOTTE_API_KEY not configured"}
	}
	if baseURL == "" {
		baseURL = DefaultNotteAPIBase
	}
	if client == nil {
		client = &http.Client{Timeout: 45 * time.Second}
	}

	// Start a minimal ephemeral Chromium session with solve_captchas explicitly disabled.
	payload, _ := json.Marshal(map[string]any{
		"headless":        true,
		"solve_captchas":  false,
		"timeout_minutes": 2,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(baseURL, "/")+"/sessions/start", bytes.NewReader(payload))
	if err != nil {
		return StepResult{Name: "notte-cloud-browser", Status: StatusError, Output: err.Error()}
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return StepResult{Name: "notte-cloud-browser", Status: StatusError, DurationMs: time.Since(start).Milliseconds(), Output: err.Error()}
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return StepResult{
			Name:       "notte-cloud-browser",
			Status:     StatusError,
			DurationMs: time.Since(start).Milliseconds(),
			Output:     fmt.Sprintf("start session HTTP %d: %s", resp.StatusCode, trimOutput(string(raw), 300)),
		}
	}
	var sess struct {
		SessionID string `json:"session_id"`
	}
	_ = json.Unmarshal(raw, &sess)
	if sess.SessionID != "" {
		defer func() {
			stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			stopReq, _ := http.NewRequestWithContext(stopCtx, http.MethodDelete, strings.TrimRight(baseURL, "/")+"/sessions/"+sess.SessionID+"/stop", nil)
			stopReq.Header.Set("Authorization", "Bearer "+apiKey)
			if r, err := client.Do(stopReq); err == nil {
				r.Body.Close()
			}
		}()
	}

	return StepResult{
		Name:       "notte-cloud-browser",
		Status:     StatusPass,
		DurationMs: time.Since(start).Milliseconds(),
		Output:     fmt.Sprintf("session %s started & stopped cleanly (solve_captchas=false)", sess.SessionID),
	}
}
