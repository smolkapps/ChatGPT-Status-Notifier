# `status-notifier-agent`

Zero-token daily feedback watcher and 4-week verification/repair agent for **AI Chat Status Notifier**.

## Design

### 1. Daily Zero-Token Feedback Watcher (`poll`)
- Polls public Mozilla Add-ons (AMO) reviews (`api/v5/ratings/rating/`), GitHub Issues and non-maintainer issue comments, and optional local/SSH mbox or JSONL feedback feeds using **zero LLM tokens**.
- Deterministically filters spam ratings (e.g. empty-body positive ratings and URL-spam usernames) and already-answered items without calling any model.
- When **no** new actionable feedback exists, updates state and exits cleanly (`llm_tokens=0`).
- When **new actionable feedback** arrives:
  1. Persists the item under `<state_dir>/pending/` (`0600`).
  2. Runs a **confined, zero-tool LLM triage pass** (pure HTTPS OpenAI-compatible chat completion or `claude -p --tools "" --strict-mcp-config` / read-only `codex exec`) with strict untrusted-data delimiters and prompt-injection quarantine.
  3. Produces both choices for the maintainer:
     - **Option 1 — Quick response:** `status-notifier-agent respond <item-id>` (prints exact target + verbatim body; posts to GitHub only after explicit `--confirm` or interactive `yes`. For Mozilla Add-ons reviews, prints the exact text and review URL to paste in a signed-in browser instead of calling the API — AMO's `POST /api/v5/ratings/rating/<id>/reply/` returns HTTP 401 to JWT API keys and accepts only a website session, and Mozilla emails reviewers only on a new reply, not on edits).
     - **Option 2 — Update the app:** `status-notifier-agent update --open-pr <item-id>` (creates an isolated git worktree/branch, invokes the configured coding agent, verifies `node --check` + `node --test tests/*.test.cjs`, commits on the branch, and optionally opens a Draft PR — never pushes to `main` or publishes to AMO).
  4. Sends an optional notification via Telegram Bot API and/or signed webhook.

### 2. Four-Week Verification & Selector Auto-Fix (`verify`)
- Supports a reboot-safe cadence gate (`verify --if-due --interval-days 28`): can be invoked daily by cron/LaunchAgent with **0 tokens and 0 sandbox spend** until 28 days have elapsed since the last run.
- **Runners (`--runner all|local|firefox|novita|notte`):**
  - `local`: JS syntax check (`node --check`), `tests/*.test.cjs`, and local `web-ext lint` when installed.
  - `novita`: spins up an ephemeral Novita Agent Sandbox (`novita-sandbox==2.1.6`), uploads extension files + tests, runs `node --check`, `node --test`, `web-ext lint`, and `web-ext build`, kills the sandbox in `finally`, and verifies deletion against `/v2/sandboxes`.
  - `firefox`: launches headless Firefox via `geckodriver` with auto-updates disabled, installs the unmodified extension via `POST /session/{id}/moz/addon/install` (`temporary: true`), verifies `popup.html` + `options.html` UI controls, and probes live AI sites (`chatgpt`, `perplexity`, `gemini`, `claude`) using the exact `check*Typing()` functions from `content_script.js`.
    - Optionally accepts `verify.firefox_profile` (a dedicated logged-in test profile cloned read-only into an ephemeral `0700` temp dir and deleted on exit) for login-gated providers like Claude or Gemini.
    - Strictly distinguishes `PASS`, `SELECTOR_BROKEN`, `BLOCKED_AUTH`, `BLOCKED_CHALLENGE`, and `INCONCLUSIVE`. Never solves or bypasses CAPTCHAs or anti-bot challenges.
  - `notte`: optional secondary cloud browser health check with `solve_captchas: false` and guaranteed session stop in `defer`.
- **Auto-Fix (`--auto-fix`):**
  - Triggers **only** when a live provider returns confirmed `SELECTOR_BROKEN` (response streamed while detector stayed `false`, or detector false-positived while idle). Never edits code on auth walls, challenges, or timeouts.
  - Captures sanitized idle vs. streaming-only button/control attributes (zero chat text or cookies), creates an isolated git worktree branch `autofix/<provider>-...`, runs the configured coding agent, verifies unit tests + live Firefox re-probe, and optionally opens a Draft PR.

## Build & Test

```bash
cd tools/agent
go test -v ./...
go build -o ~/.local/bin/status-notifier-agent ./cmd/status-notifier-agent
```

## Configuration

Runtime configuration lives outside this repository at `~/.config/status-notifier-agent/config.json` (or `$STATUS_NOTIFIER_AGENT_CONFIG`), and runtime state/pending items/reports live at `~/.local/state/status-notifier-agent/` (`0700`/`0600`) so private data never enters git.

```json
{
  "repo_dir": "/path/to/ChatGPT-Status-Notifier",
  "state_dir": "~/.local/state/status-notifier-agent",
  "amo_slug": "ai-status-notifier",
  "github_repos": [
    "smolkapps/ChatGPT-Status-Notifier",
    "msmolkin/ChatGPT-Status-Notifier"
  ],
  "maintainers": ["msmolkin", "smolkai"],
  "env_files": ["~/.config/status-notifier-agent/secrets.env"],
  "triage": {
    "enabled": true,
    "provider": "openai_compat",
    "base_url": "https://api.novita.ai/openai/v1",
    "model": "qwen/qwen3.8-flash",
    "api_key_env": "NOVITA_API_KEY"
  },
  "notify": {
    "telegram_env_file": "~/.config/status-notifier-agent/telegram.env",
    "telegram_token_env": "TG_TOKEN",
    "telegram_chat_env": "TG_CHAT_ID"
  },
  "verify": {
    "interval_days": 28,
    "firefox_binary": "firefox",
    "geckodriver_bin": "geckodriver",
    "uv_bin": "uv",
    "novita_key_env": "NOVITA_API_KEY",
    "notte_key_env": "NOTTE_API_KEY",
    "providers": ["chatgpt", "perplexity", "gemini", "claude"],
    "open_draft_pr": true
  },
  "coder": {
    "backend": "claude",
    "model": "claude-opus-5-5",
    "effort": "xhigh"
  }
}
```
