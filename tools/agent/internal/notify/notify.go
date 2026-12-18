package notify

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/smolkapps/ChatGPT-Status-Notifier/tools/agent/internal/config"
)

const DefaultTelegramAPIBase = "https://api.telegram.org"

type Notifier struct {
	Client          *http.Client
	TelegramAPIBase string
	TelegramToken   string
	TelegramChatID  string
	WebhookURL      string
	WebhookSecret   string
}

func FromConfig(cfg *config.Config) *Notifier {
	return &Notifier{
		Client:          &http.Client{Timeout: 15 * time.Second},
		TelegramAPIBase: DefaultTelegramAPIBase,
		TelegramToken:   cfg.Secret(cfg.Notify.TelegramTokenEnv),
		TelegramChatID:  cfg.Secret(cfg.Notify.TelegramChatEnv),
		WebhookURL:      cfg.Secret(cfg.Notify.WebhookURLEnv),
		WebhookSecret:   cfg.Secret(cfg.Notify.WebhookSecretEnv),
	}
}

func (n *Notifier) Enabled() bool {
	return (n.TelegramToken != "" && n.TelegramChatID != "") || n.WebhookURL != ""
}

// Send dispatches a plain-text notification to Telegram (if configured) and optional webhook payload.
func (n *Notifier) Send(ctx context.Context, text string, webhookPayload any) []error {
	var errs []error
	if n.TelegramToken != "" && n.TelegramChatID != "" {
		if err := n.sendTelegram(ctx, text); err != nil {
			errs = append(errs, err)
		}
	}
	if n.WebhookURL != "" && webhookPayload != nil {
		if err := n.sendWebhook(ctx, webhookPayload); err != nil {
			errs = append(errs, err)
		}
	}
	return errs
}

func (n *Notifier) sendTelegram(ctx context.Context, text string) error {
	base := n.TelegramAPIBase
	if base == "" {
		base = DefaultTelegramAPIBase
	}
	if len(text) > 3900 {
		text = text[:3900] + "\n...[truncated]"
	}
	payload, _ := json.Marshal(map[string]any{
		"chat_id":                  n.TelegramChatID,
		"text":                     text,
		"disable_web_page_preview": true,
	})
	endpoint := fmt.Sprintf("%s/bot%s/sendMessage", strings.TrimRight(base, "/"), n.TelegramToken)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	client := n.Client
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("telegram send: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// Never echo the request URL because it contains the bot token.
		return fmt.Errorf("telegram HTTP %d", resp.StatusCode)
	}
	return nil
}

func (n *Notifier) sendWebhook(ctx context.Context, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.WebhookURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "status-notifier-agent/1.0")
	if n.WebhookSecret != "" {
		mac := hmac.New(sha256.New, []byte(n.WebhookSecret))
		mac.Write(body)
		req.Header.Set("X-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	}
	client := n.Client
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("webhook POST: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("webhook HTTP %d", resp.StatusCode)
	}
	return nil
}
