package notify

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNotifierTelegramAndSignedWebhook(t *testing.T) {
	var tgCalled, hookCalled bool
	var sigHeader string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "/botsecret-tok/sendMessage"):
			tgCalled = true
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true}`))
		case r.URL.Path == "/webhook":
			hookCalled = true
			sigHeader = r.Header.Get("X-Signature-256")
			w.WriteHeader(http.StatusAccepted)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	n := &Notifier{
		Client:          srv.Client(),
		TelegramAPIBase: srv.URL,
		TelegramToken:   "secret-tok",
		TelegramChatID:  "12345",
		WebhookURL:      srv.URL + "/webhook",
		WebhookSecret:   "hmac-key",
	}
	errs := n.Send(context.Background(), "hello", map[string]string{"event": "test"})
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if !tgCalled || !hookCalled {
		t.Fatalf("expected both telegram (%v) and webhook (%v) calls", tgCalled, hookCalled)
	}
	if !strings.HasPrefix(sigHeader, "sha256=") {
		t.Fatalf("expected sha256 signature header, got %q", sigHeader)
	}
}
