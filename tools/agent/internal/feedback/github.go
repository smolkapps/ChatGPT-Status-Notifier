package feedback

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const DefaultGitHubAPIBaseURL = "https://api.github.com"

type ghIssue struct {
	Number      int       `json:"number"`
	Title       string    `json:"title"`
	Body        string    `json:"body"`
	HTMLURL     string    `json:"html_url"`
	State       string    `json:"state"`
	Comments    int       `json:"comments"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	PullRequest *struct{} `json:"pull_request,omitempty"`
	User        *struct {
		Login string `json:"login"`
	} `json:"user"`
}

type ghComment struct {
	ID        int64     `json:"id"`
	Body      string    `json:"body"`
	HTMLURL   string    `json:"html_url"`
	IssueURL  string    `json:"issue_url"`
	CreatedAt time.Time `json:"created_at"`
	User      *struct {
		Login string `json:"login"`
	} `json:"user"`
}

func ResolveGitHubToken(configuredToken string) string {
	if strings.TrimSpace(configuredToken) != "" {
		return strings.TrimSpace(configuredToken)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "gh", "auth", "token")
	cmd.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func FetchGitHubFeedback(ctx context.Context, client *http.Client, baseURL, token, repo string, maintainers []string) ([]Item, error) {
	if baseURL == "" {
		baseURL = DefaultGitHubAPIBaseURL
	}
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	maint := map[string]bool{}
	for _, m := range maintainers {
		maint[strings.ToLower(strings.TrimSpace(m))] = true
	}

	issues, err := ghGet[[]ghIssue](ctx, client, token, fmt.Sprintf("%s/repos/%s/issues?state=open&sort=updated&direction=desc&per_page=30", strings.TrimRight(baseURL, "/"), repo))
	if err != nil {
		return nil, fmt.Errorf("fetch %s issues: %w", repo, err)
	}
	comments, err := ghGet[[]ghComment](ctx, client, token, fmt.Sprintf("%s/repos/%s/issues/comments?sort=updated&direction=desc&per_page=30", strings.TrimRight(baseURL, "/"), repo))
	if err != nil {
		return nil, fmt.Errorf("fetch %s comments: %w", repo, err)
	}

	latestMaintReply := map[int]time.Time{}
	issueTitles := map[int]string{}
	for _, iss := range issues {
		issueTitles[iss.Number] = iss.Title
	}
	for _, c := range comments {
		num := issueNumberFromURL(c.IssueURL)
		if num <= 0 || c.User == nil {
			continue
		}
		if maint[strings.ToLower(c.User.Login)] {
			if c.CreatedAt.After(latestMaintReply[num]) {
				latestMaintReply[num] = c.CreatedAt
			}
		}
	}

	var out []Item
	for _, iss := range issues {
		if iss.PullRequest != nil {
			continue
		}
		author := "unknown"
		if iss.User != nil && iss.User.Login != "" {
			author = iss.User.Login
		}
		if maint[strings.ToLower(author)] {
			continue
		}
		hasReply := !latestMaintReply[iss.Number].IsZero() && !latestMaintReply[iss.Number].Before(iss.CreatedAt)
		noise := ""
		if hasReply {
			noise = "already_replied"
		}
		out = append(out, Item{
			ID:                 fmt.Sprintf("gh:%s#%d", repo, iss.Number),
			Source:             SourceGitHubIssue,
			CreatedAt:          iss.CreatedAt,
			Author:             author,
			Title:              iss.Title,
			Body:               strings.TrimSpace(iss.Body),
			URL:                iss.HTMLURL,
			Repo:               repo,
			IssueNumber:        iss.Number,
			HasMaintainerReply: hasReply,
			NoiseReason:        noise,
		})
	}

	for _, c := range comments {
		if c.User == nil || maint[strings.ToLower(c.User.Login)] {
			continue
		}
		num := issueNumberFromURL(c.IssueURL)
		if num <= 0 {
			continue
		}
		hasReply := !latestMaintReply[num].IsZero() && latestMaintReply[num].After(c.CreatedAt)
		noise := ""
		if hasReply {
			noise = "already_replied"
		}
		title := issueTitles[num]
		if title == "" {
			title = fmt.Sprintf("Comment on %s#%d", repo, num)
		} else {
			title = fmt.Sprintf("Comment on #%d: %s", num, title)
		}
		out = append(out, Item{
			ID:                 fmt.Sprintf("ghcomment:%s#%d:%d", repo, num, c.ID),
			Source:             SourceGitHubComment,
			CreatedAt:          c.CreatedAt,
			Author:             c.User.Login,
			Title:              title,
			Body:               strings.TrimSpace(c.Body),
			URL:                c.HTMLURL,
			Repo:               repo,
			IssueNumber:        num,
			HasMaintainerReply: hasReply,
			NoiseReason:        noise,
		})
	}

	return out, nil
}

func PostGitHubComment(ctx context.Context, client *http.Client, baseURL, token, repo string, issueNumber int, body string) (string, error) {
	if baseURL == "" {
		baseURL = DefaultGitHubAPIBaseURL
	}
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	if token == "" {
		return "", fmt.Errorf("GitHub token required to post comment (set GH_TOKEN or run `gh auth login`)")
	}
	payload, _ := json.Marshal(map[string]string{"body": strings.TrimSpace(body)})
	endpoint := fmt.Sprintf("%s/repos/%s/issues/%d/comments", strings.TrimRight(baseURL, "/"), repo, issueNumber)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "status-notifier-agent/1.0")

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("post GitHub comment: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("GitHub comment HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var created struct {
		HTMLURL string `json:"html_url"`
	}
	_ = json.Unmarshal(raw, &created)
	if created.HTMLURL != "" {
		return created.HTMLURL, nil
	}
	return endpoint, nil
}

func ghGet[T any](ctx context.Context, client *http.Client, token, endpoint string) (T, error) {
	var zero T
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return zero, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "status-notifier-agent/1.0")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return zero, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return zero, err
	}
	if resp.StatusCode != http.StatusOK {
		return zero, fmt.Errorf("GitHub API HTTP %d", resp.StatusCode)
	}
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		return zero, err
	}
	return out, nil
}

func issueNumberFromURL(u string) int {
	idx := strings.LastIndexByte(u, '/')
	if idx < 0 || idx+1 >= len(u) {
		return 0
	}
	n, err := strconv.Atoi(u[idx+1:])
	if err != nil {
		return 0
	}
	return n
}
