package feedback

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const DefaultAMOBaseURL = "https://addons.mozilla.org"

type AMOReviewPage struct {
	Count   int         `json:"count"`
	Results []AMOReview `json:"results"`
}

type AMOReview struct {
	ID      int64  `json:"id"`
	Created string `json:"created"`
	Score   int    `json:"score"`
	Body    string `json:"body"`
	Version *struct {
		Version string `json:"version"`
	} `json:"version"`
	User *struct {
		Name string `json:"name"`
	} `json:"user"`
	Reply *struct {
		ID      int64  `json:"id"`
		Body    string `json:"body"`
		Created string `json:"created"`
	} `json:"reply"`
}

var spamDomainRe = regexp.MustCompile(`(?i)(https?://|\b[a-z0-9-]{2,}\.(us|xyz|top|vip|icu|buzz|cc|cn)\b)`)

// ClassifyAMONoise deterministically filters non-actionable reviews using zero LLM tokens.
// Returns empty string when the review IS actionable.
func ClassifyAMONoise(r AMOReview) string {
	body := strings.TrimSpace(r.Body)
	author := ""
	if r.User != nil {
		author = strings.TrimSpace(r.User.Name)
	}
	if r.Reply != nil && strings.TrimSpace(r.Reply.Body) != "" {
		return "already_replied"
	}
	if body == "" && spamDomainRe.MatchString(author) {
		return "spam_username_empty_body"
	}
	if body == "" && r.Score >= 4 {
		return "empty_positive_rating"
	}
	if body != "" && r.Score >= 4 && spamDomainRe.MatchString(author) && len([]rune(body)) < 40 {
		return "spam_username_short_positive"
	}
	// Classic mechanical crowd-worker test string seen on AMO.
	if strings.HasPrefix(strings.ToUpper(body), "WORKER ID ") {
		return "mechanical_worker_id"
	}
	return ""
}

func FetchAMOReviews(ctx context.Context, client *http.Client, baseURL, slug string) ([]Item, error) {
	if baseURL == "" {
		baseURL = DefaultAMOBaseURL
	}
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	endpoint := strings.TrimRight(baseURL, "/") + "/api/v5/ratings/rating/?addon=" + url.QueryEscape(slug) + "&page_size=25"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "status-notifier-agent/1.0")
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch AMO reviews: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("read AMO response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("AMO API HTTP %d", resp.StatusCode)
	}

	var page AMOReviewPage
	if err := json.Unmarshal(raw, &page); err != nil {
		return nil, fmt.Errorf("parse AMO reviews: %w", err)
	}

	out := make([]Item, 0, len(page.Results))
	for _, r := range page.Results {
		created, _ := time.Parse(time.RFC3339, r.Created)
		author := "Anonymous"
		if r.User != nil && strings.TrimSpace(r.User.Name) != "" {
			author = strings.TrimSpace(r.User.Name)
		}
		version := ""
		if r.Version != nil {
			version = r.Version.Version
		}
		hasReply := r.Reply != nil && strings.TrimSpace(r.Reply.Body) != ""
		noise := ClassifyAMONoise(r)
		out = append(out, Item{
			ID:                 fmt.Sprintf("amo:%d", r.ID),
			Source:             SourceAMO,
			CreatedAt:          created,
			Author:             author,
			Title:              fmt.Sprintf("AMO %d★ review (v%s)", r.Score, version),
			Body:               strings.TrimSpace(r.Body),
			URL:                AMOReviewURL(slug, r.ID),
			Score:              r.Score,
			Version:            version,
			AMOReviewID:        r.ID,
			HasMaintainerReply: hasReply,
			NoiseReason:        noise,
		})
	}
	return out, nil
}

// AMOReviewURL returns the public Mozilla Add-ons page for a specific review.
// Developer replies must be pasted manually in a signed-in browser: AMO's
// RatingViewSet does not enable JWT authentication and returns HTTP 401 to
// AMO_JWT_ISSUER/AMO_JWT_SECRET keys. Mozilla also emails reviewers only when
// a reply is newly posted, not when an existing reply is edited.
func AMOReviewURL(slug string, reviewID int64) string {
	return fmt.Sprintf("https://addons.mozilla.org/en-US/firefox/addon/%s/reviews/%d/", url.PathEscape(slug), reviewID)
}
