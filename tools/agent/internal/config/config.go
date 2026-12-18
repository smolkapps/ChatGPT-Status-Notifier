package config

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Config holds non-secret runtime settings plus paths to external env/secret files.
// Secret values are loaded into memory on demand and never written back to disk or logs.
type Config struct {
	RepoDir        string   `json:"repo_dir"`
	StateDir       string   `json:"state_dir"`
	AMOSlug        string   `json:"amo_slug"`
	GitHubRepos    []string `json:"github_repos"`
	Maintainers    []string `json:"maintainers"`
	InboxKeywords  []string `json:"inbox_keywords"`
	InboxMboxPath  string   `json:"inbox_mbox_path,omitempty"`
	InboxMboxSSH   string   `json:"inbox_mbox_ssh,omitempty"`
	InboxJSONLPath string   `json:"inbox_jsonl_path,omitempty"`

	// EnvFiles are optional dotenv-style files (e.g. ~/.config/status-notifier-agent/secrets.env)
	// parsed strictly into process lookup without echoing values.
	EnvFiles []string `json:"env_files,omitempty"`

	// LLM triage settings (confined, zero-tool text completion).
	Triage TriageConfig `json:"triage"`

	// Notification settings (Telegram + optional webhook).
	Notify NotifyConfig `json:"notify"`

	// Verification & runner settings.
	Verify VerifyConfig `json:"verify"`

	// Coding agent settings used for `update` and `verify --auto-fix`.
	Coder CoderConfig `json:"coder"`

	// loadedSecrets holds values parsed from EnvFiles (overridden by real os.Getenv).
	loadedSecrets map[string]string
}

type TriageConfig struct {
	Enabled  bool   `json:"enabled"`
	Provider string `json:"provider"` // "openai_compat", "claude_cli", "codex_cli", or "none"
	BaseURL  string `json:"base_url,omitempty"`
	Model    string `json:"model,omitempty"`
	APIKeyEnv string `json:"api_key_env,omitempty"`
	CLIBin   string `json:"cli_bin,omitempty"`
}

type NotifyConfig struct {
	TelegramEnvFile  string `json:"telegram_env_file,omitempty"`
	TelegramTokenEnv string `json:"telegram_token_env,omitempty"`
	TelegramChatEnv  string `json:"telegram_chat_env,omitempty"`
	WebhookURLEnv    string `json:"webhook_url_env,omitempty"`
	WebhookSecretEnv string `json:"webhook_secret_env,omitempty"`
}

type VerifyConfig struct {
	IntervalDays   int      `json:"interval_days"`
	FirefoxBinary  string   `json:"firefox_binary,omitempty"`
	GeckodriverBin string   `json:"geckodriver_bin,omitempty"`
	FirefoxProfile string   `json:"firefox_profile,omitempty"`
	UVBin          string   `json:"uv_bin,omitempty"`
	NovitaKeyEnv   string   `json:"novita_key_env,omitempty"`
	NotteKeyEnv    string   `json:"notte_key_env,omitempty"`
	Providers      []string `json:"providers,omitempty"`
	QuietOnPass    bool     `json:"quiet_on_pass"`
	OpenDraftPR    bool     `json:"open_draft_pr"`
}

type CoderConfig struct {
	Backend string `json:"backend"` // "claude", "codex", "agy"
	Bin     string `json:"bin,omitempty"`
	Model   string `json:"model,omitempty"`
	Effort  string `json:"effort,omitempty"`
}

func DefaultConfig(repoDir string) *Config {
	home, _ := os.UserHomeDir()
	stateDir := filepath.Join(home, ".local", "state", "status-notifier-agent")
	if xdg := os.Getenv("XDG_STATE_HOME"); xdg != "" {
		stateDir = filepath.Join(xdg, "status-notifier-agent")
	}
	return &Config{
		RepoDir:  repoDir,
		StateDir: stateDir,
		AMOSlug:  "ai-status-notifier",
		GitHubRepos: []string{
			"smolkapps/ChatGPT-Status-Notifier",
			"msmolkin/ChatGPT-Status-Notifier",
		},
		Maintainers: []string{"msmolkin", "smolkai"},
		InboxKeywords: []string{
			"ai chat status notifier",
			"ai status notifier",
			"chatgpt status notifier",
			"chatgpt-status-notifier",
			"ai-status-notifier",
		},
		Triage: TriageConfig{
			Enabled:   true,
			Provider:  "openai_compat",
			BaseURL:   "https://api.novita.ai/openai/v1",
			Model:     "qwen/qwen3.8-flash",
			APIKeyEnv: "NOVITA_API_KEY",
		},
		Notify: NotifyConfig{
			TelegramTokenEnv: "TG_TOKEN",
			TelegramChatEnv:  "TG_CHAT_ID",
			WebhookURLEnv:    "STATUS_NOTIFIER_WEBHOOK_URL",
			WebhookSecretEnv: "STATUS_NOTIFIER_WEBHOOK_SECRET",
		},
		Verify: VerifyConfig{
			IntervalDays:   28,
			FirefoxBinary:  "firefox",
			GeckodriverBin: "geckodriver",
			UVBin:          "uv",
			NovitaKeyEnv:   "NOVITA_API_KEY",
			NotteKeyEnv:    "NOTTE_API_KEY",
			Providers:      []string{"chatgpt", "perplexity", "gemini", "claude"},
			QuietOnPass:    false,
			OpenDraftPR:    true,
		},
		Coder: CoderConfig{
			Backend: "claude",
			Model:   "claude-opus-5-5",
			Effort:  "xhigh",
		},
		loadedSecrets: map[string]string{},
	}
}

func DefaultConfigPath() string {
	if p := os.Getenv("STATUS_NOTIFIER_AGENT_CONFIG"); p != "" {
		return ExpandPath(p)
	}
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "status-notifier-agent", "config.json")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "status-notifier-agent", "config.json")
}

func ExpandPath(p string) string {
	if p == "" {
		return ""
	}
	if strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, p[2:])
		}
	}
	return os.ExpandEnv(p)
}

func Load(path, repoDir string) (*Config, error) {
	cfg := DefaultConfig(repoDir)
	if path == "" {
		path = DefaultConfigPath()
	} else {
		path = ExpandPath(path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			cfg.normalize()
			return cfg, nil
		}
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}
	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}
	if repoDir != "" && cfg.RepoDir == "" {
		cfg.RepoDir = repoDir
	}
	cfg.normalize()
	cfg.loadEnvFiles()
	return cfg, nil
}

func (c *Config) normalize() {
	c.RepoDir = ExpandPath(c.RepoDir)
	c.StateDir = ExpandPath(c.StateDir)
	c.InboxMboxPath = ExpandPath(c.InboxMboxPath)
	c.InboxJSONLPath = ExpandPath(c.InboxJSONLPath)
	c.Notify.TelegramEnvFile = ExpandPath(c.Notify.TelegramEnvFile)
	c.Verify.FirefoxBinary = ExpandPath(c.Verify.FirefoxBinary)
	c.Verify.GeckodriverBin = ExpandPath(c.Verify.GeckodriverBin)
	c.Verify.FirefoxProfile = ExpandPath(c.Verify.FirefoxProfile)
	c.Verify.UVBin = ExpandPath(c.Verify.UVBin)
	for i, f := range c.EnvFiles {
		c.EnvFiles[i] = ExpandPath(f)
	}
	if c.Verify.IntervalDays <= 0 {
		c.Verify.IntervalDays = 28
	}
	if c.loadedSecrets == nil {
		c.loadedSecrets = map[string]string{}
	}
}

func (c *Config) loadEnvFiles() {
	files := append([]string{}, c.EnvFiles...)
	if c.Notify.TelegramEnvFile != "" {
		files = append(files, c.Notify.TelegramEnvFile)
	}
	for _, f := range files {
		if f == "" {
			continue
		}
		kv, err := ParseEnvFile(f)
		if err != nil {
			continue
		}
		for k, v := range kv {
			if _, exists := c.loadedSecrets[k]; !exists {
				c.loadedSecrets[k] = v
			}
		}
	}
}

// Secret resolves an env var first from process environment, then from loaded EnvFiles.
func (c *Config) Secret(name string) string {
	if name == "" {
		return ""
	}
	if v := strings.TrimSpace(os.Getenv(name)); v != "" {
		return v
	}
	if c.loadedSecrets != nil {
		return strings.TrimSpace(c.loadedSecrets[name])
	}
	return ""
}

// ParseEnvFile parses simple KEY=VALUE or export KEY="VALUE" dotenv files safely.
func ParseEnvFile(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	out := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		}
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:eq])
		val := strings.TrimSpace(line[eq+1:])
		if len(val) >= 2 {
			if (val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'') {
				val = val[1 : len(val)-1]
			}
		}
		if key != "" && val != "" {
			out[key] = val
		}
	}
	return out, sc.Err()
}
