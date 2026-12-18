package feedback

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestClassifyAMONoise(t *testing.T) {
	cases := []struct {
		name      string
		review    AMOReview
		wantNoise string
	}{
		{
			name: "spam domain username empty body",
			review: AMOReview{
				ID: 1, Score: 5, Body: "",
				User: &struct{ Name string `json:"name"` }{Name: "退出党团队远离中共邪教访问 c22c.us"},
			},
			wantNoise: "spam_username_empty_body",
		},
		{
			name: "empty 5 star rating",
			review: AMOReview{
				ID: 2, Score: 5, Body: "   ",
				User: &struct{ Name string `json:"name"` }{Name: "Jacob"},
			},
			wantNoise: "empty_positive_rating",
		},
		{
			name: "empty 1 star rating is actionable",
			review: AMOReview{
				ID: 3, Score: 1, Body: "",
				User: &struct{ Name string `json:"name"` }{Name: "Unhappy"},
			},
			wantNoise: "",
		},
		{
			name: "text bug report is actionable",
			review: AMOReview{
				ID: 4, Score: 2, Body: "Stopped working on ChatGPT today",
				User: &struct{ Name string `json:"name"` }{Name: "Alice"},
			},
			wantNoise: "",
		},
		{
			name: "already replied is noise",
			review: AMOReview{
				ID: 5, Score: 1, Body: "Does not work",
				Reply: &struct {
					ID      int64  `json:"id"`
					Body    string `json:"body"`
					Created string `json:"created"`
				}{ID: 9, Body: "Fixed in v2.0.0"},
			},
			wantNoise: "already_replied",
		},
		{
			name: "mechanical worker id string",
			review: AMOReview{
				ID: 6, Score: 5, Body: "WORKER id A1A7HUDO6UFXIG",
			},
			wantNoise: "mechanical_worker_id",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ClassifyAMONoise(tc.review)
			if got != tc.wantNoise {
				t.Fatalf("got %q, want %q", got, tc.wantNoise)
			}
		})
	}
}

func TestFetchAMOReviewsAndSignJWT(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/ratings/rating/") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"count":2,"results":[
				{"id":101,"created":"2026-12-17T08:00:00Z","score":5,"body":null,"user":{"name":"spam cc77.xyz"},"version":{"version":"2.0.0"},"reply":null},
				{"id":102,"created":"2026-12-18T01:00:00Z","score":2,"body":"Gemini stopped notifying","user":{"name":"Bob"},"version":{"version":"2.0.0"},"reply":null}
			]}`))
			return
		}
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/102/reply/") {
			if !strings.HasPrefix(r.Header.Get("Authorization"), "JWT ") {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":999}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	items, err := FetchAMOReviews(context.Background(), srv.Client(), srv.URL, "ai-status-notifier")
	if err != nil {
		t.Fatalf("FetchAMOReviews: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(items))
	}
	if items[0].NoiseReason == "" {
		t.Fatalf("expected spam item to be filtered, got empty NoiseReason")
	}
	if items[1].NoiseReason != "" || items[1].ID != "amo:102" {
		t.Fatalf("expected actionable amo:102, got %+v", items[1])
	}

	tok, err := SignAMOJWT("user:123:456", "supersecret", time.Unix(1700000000, 0))
	if err != nil {
		t.Fatalf("SignAMOJWT: %v", err)
	}
	if len(strings.Split(tok, ".")) != 3 {
		t.Fatalf("invalid JWT shape: %q", tok)
	}

	if _, err := PostAMOReply(context.Background(), srv.Client(), srv.URL, "user:123:456", "supersecret", 102, "Thanks, checking Gemini now."); err != nil {
		t.Fatalf("PostAMOReply: %v", err)
	}
}

func TestFetchGitHubFeedbackFiltersMaintainersAndReplied(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/org/repo/issues":
			_, _ = w.Write([]byte(`[
				{"number":1,"title":"Dark mode","body":"Hard to see","html_url":"https://github.com/org/repo/issues/1","state":"open","created_at":"2026-01-01T00:00:00Z","updated_at":"2026-02-01T00:00:00Z","user":{"login":"user1"}},
				{"number":2,"title":"ChatGPT broken","body":"Does not ding","html_url":"https://github.com/org/repo/issues/2","state":"open","created_at":"2026-12-18T00:00:00Z","updated_at":"2026-12-18T00:00:00Z","user":{"login":"user2"}},
				{"number":3,"title":"A PR","body":"","html_url":"https://github.com/org/repo/pull/3","state":"open","created_at":"2026-12-18T00:00:00Z","updated_at":"2026-12-18T00:00:00Z","pull_request":{},"user":{"login":"user3"}}
			]`))
		case "/repos/org/repo/issues/comments":
			_, _ = w.Write([]byte(`[
				{"id":50,"body":"I will look at dark mode","html_url":"https://github.com/org/repo/issues/1#issuecomment-50","issue_url":"https://api.github.com/repos/org/repo/issues/1","created_at":"2026-02-01T00:00:00Z","user":{"login":"msmolkin"}},
				{"id":51,"body":"Still broken on Firefox 159","html_url":"https://github.com/org/repo/issues/1#issuecomment-51","issue_url":"https://api.github.com/repos/org/repo/issues/1","created_at":"2026-12-18T01:00:00Z","user":{"login":"user1"}}
			]`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	items, err := FetchGitHubFeedback(context.Background(), srv.Client(), srv.URL, "tok", "org/repo", []string{"msmolkin"})
	if err != nil {
		t.Fatalf("FetchGitHubFeedback: %v", err)
	}
	byID := map[string]Item{}
	for _, it := range items {
		byID[it.ID] = it
	}
	if _, hasPR := byID["gh:org/repo#3"]; hasPR {
		t.Fatalf("PR #3 should not be returned as feedback")
	}
	if byID["gh:org/repo#1"].NoiseReason != "already_replied" {
		t.Fatalf("issue #1 already has maintainer reply, got %+v", byID["gh:org/repo#1"])
	}
	if byID["gh:org/repo#2"].NoiseReason != "" {
		t.Fatalf("issue #2 should be actionable, got %+v", byID["gh:org/repo#2"])
	}
	if byID["ghcomment:org/repo#1:51"].NoiseReason != "" {
		t.Fatalf("new follow-up comment #51 should be actionable, got %+v", byID["ghcomment:org/repo#1:51"])
	}
}

func TestParseMboxMessages(t *testing.T) {
	mbox := `From sender@example.com Fri Dec 18 01:00:00 2026
From: User <user@example.com>
Subject: Feedback on AI Chat Status Notifier
Date: Fri, 18 Dec 2026 01:00:00 +0000
Message-ID: <msg-1@example.com>

Hey, Claude stopped notifying me today.

From mailer-daemon@example.com Fri Dec 18 01:05:00 2026
From: Mailer-Daemon <mailer-daemon@example.com>
Subject: Undelivered Mail: AI Chat Status Notifier
Date: Fri, 18 Dec 2026 01:05:00 +0000
Auto-Submitted: auto-replied

Bounce text.

From other@example.com Fri Dec 18 01:10:00 2026
From: Other <other@example.com>
Subject: Question about another app
Date: Fri, 18 Dec 2026 01:10:00 +0000

Unrelated message.
`
	items := ParseMboxMessages([]byte(mbox), []string{"ai chat status notifier"})
	if len(items) != 1 {
		t.Fatalf("expected 1 matching non-bounce message, got %d: %+v", len(items), items)
	}
	if items[0].ReplyToEmail != "user@example.com" {
		t.Fatalf("unexpected ReplyToEmail: %q", items[0].ReplyToEmail)
	}
}
