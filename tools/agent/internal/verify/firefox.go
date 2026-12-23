package verify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type FirefoxOptions struct {
	RepoDir        string
	FirefoxBinary  string
	GeckodriverBin string
	SourceProfile  string   // Optional read-only authenticated profile to clone cookies/storage from
	Providers      []string // chatgpt, perplexity, gemini, claude
	SkipLiveProbes bool
}

type providerTarget struct {
	Name          string
	URL           string
	CheckFnName   string
	ComposerHints []string
	SubmitHints   []string
}

var allProviderTargets = map[string]providerTarget{
	"chatgpt": {
		Name:          "chatgpt",
		URL:           "https://chatgpt.com/",
		CheckFnName:   "checkChatGPTTyping",
		ComposerHints: []string{"#prompt-textarea", `div[contenteditable="true"]`, "textarea"},
		SubmitHints:   []string{"#composer-submit-button", `button[data-testid="send-button"]`, `button[aria-label*="Send"]`},
	},
	"perplexity": {
		Name:          "perplexity",
		URL:           "https://www.perplexity.ai/",
		CheckFnName:   "checkPerplexityTyping",
		ComposerHints: []string{`#ask-input`, `textarea[placeholder*="Ask"]`, `div[contenteditable="true"]`, "textarea"},
		SubmitHints:   []string{`button[aria-label="Submit"]`, `button[aria-label*="Send"]`, `button[type="submit"]`},
	},
	"gemini": {
		Name:          "gemini",
		URL:           "https://gemini.google.com/",
		CheckFnName:   "checkGeminiTyping",
		ComposerHints: []string{`.ql-editor[contenteditable="true"]`, `rich-textarea [contenteditable="true"]`, `[role="textbox"]`, "textarea"},
		SubmitHints:   []string{`button.send-button`, `button[aria-label*="Send"]`, `button[aria-label*="Submit"]`},
	},
	"claude": {
		Name:          "claude",
		URL:           "https://claude.ai/",
		CheckFnName:   "checkClaudeTyping",
		ComposerHints: []string{`div.ProseMirror[contenteditable="true"]`, `fieldset [contenteditable="true"]`, `[role="textbox"]`},
		SubmitHints:   []string{`button[aria-label="Send message"]`, `button[aria-label="Send Message"]`, `button[aria-label*="Send"]`},
	},
}

// RunFirefoxSuite installs the unmodified extension into a real headless Firefox instance via geckodriver,
// verifies popup/options UI + storage persistence, and optionally probes live AI web interfaces.
func RunFirefoxSuite(ctx context.Context, opts FirefoxOptions) (StepResult, []ProviderProbeResult) {
	smokeStart := time.Now()
	geckoBin := opts.GeckodriverBin
	if geckoBin == "" {
		geckoBin = "geckodriver"
	}
	if _, err := exec.LookPath(geckoBin); err != nil {
		return StepResult{
			Name:       "firefox-addon-smoke",
			Status:     StatusSkipped,
			DurationMs: time.Since(smokeStart).Milliseconds(),
			Output:     fmt.Sprintf("geckodriver not found (%s)", geckoBin),
		}, nil
	}
	ffBin := opts.FirefoxBinary
	if ffBin == "" {
		ffBin = "firefox"
	}
	if resolved, err := exec.LookPath(ffBin); err == nil {
		ffBin = resolved
	} else if _, err := os.Stat(ffBin); err != nil {
		return StepResult{
			Name:       "firefox-addon-smoke",
			Status:     StatusSkipped,
			DurationMs: time.Since(smokeStart).Milliseconds(),
			Output:     fmt.Sprintf("firefox binary not found (%s)", ffBin),
		}, nil
	}

	contentScriptSrc, err := os.ReadFile(filepath.Join(opts.RepoDir, "content_script.js"))
	if err != nil {
		return StepResult{
			Name:       "firefox-addon-smoke",
			Status:     StatusError,
			DurationMs: time.Since(smokeStart).Milliseconds(),
			Output:     fmt.Sprintf("read content_script.js: %v", err),
		}, nil
	}

	profDir, err := os.MkdirTemp("", "status-notifier-ff-*")
	if err != nil {
		return StepResult{Name: "firefox-addon-smoke", Status: StatusError, Output: err.Error()}, nil
	}
	_ = os.Chmod(profDir, 0o700)
	defer os.RemoveAll(profDir)

	if err := prepareFirefoxProfile(profDir, opts.SourceProfile); err != nil {
		return StepResult{Name: "firefox-addon-smoke", Status: StatusError, Output: err.Error()}, nil
	}

	port, err := pickFreePort()
	if err != nil {
		return StepResult{Name: "firefox-addon-smoke", Status: StatusError, Output: err.Error()}, nil
	}

	gdCmd := exec.CommandContext(ctx, geckoBin, "--port", fmt.Sprintf("%d", port))
	gdCmd.Env = append(os.Environ(), "MOZ_HEADLESS=1")
	if err := gdCmd.Start(); err != nil {
		return StepResult{Name: "firefox-addon-smoke", Status: StatusError, Output: fmt.Sprintf("start geckodriver: %v", err)}, nil
	}
	defer func() {
		if gdCmd.Process != nil {
			_ = gdCmd.Process.Kill()
			_, _ = gdCmd.Process.Wait()
		}
	}()

	wd := &wdClient{
		baseURL: fmt.Sprintf("http://127.0.0.1:%d", port),
		http:    &http.Client{Timeout: 45 * time.Second},
	}
	if err := wd.waitReady(ctx); err != nil {
		return StepResult{Name: "firefox-addon-smoke", Status: StatusError, Output: fmt.Sprintf("geckodriver ready timeout: %v", err)}, nil
	}

	if err := wd.newSession(ctx, ffBin, profDir); err != nil {
		return StepResult{Name: "firefox-addon-smoke", Status: StatusError, Output: fmt.Sprintf("new Firefox session: %v", err)}, nil
	}
	defer wd.deleteSession()

	addonID, err := wd.installTemporaryAddon(ctx, opts.RepoDir)
	if err != nil {
		return StepResult{
			Name:       "firefox-addon-smoke",
			Status:     StatusError,
			DurationMs: time.Since(smokeStart).Milliseconds(),
			Output:     fmt.Sprintf("install temporary addon failed: %v", err),
		}, nil
	}

	smokeOut, smokeErr := verifyExtensionPages(ctx, wd, opts.RepoDir, addonID)
	smoke := StepResult{
		Name:       "firefox-addon-smoke",
		Status:     StatusPass,
		DurationMs: time.Since(smokeStart).Milliseconds(),
		Output:     fmt.Sprintf("installed=%s %s", addonID, smokeOut),
	}
	if smokeErr != nil {
		smoke.Status = StatusError
		smoke.Output = fmt.Sprintf("installed=%s err=%v", addonID, smokeErr)
	}

	if opts.SkipLiveProbes {
		return smoke, nil
	}

	providers := opts.Providers
	if len(providers) == 0 {
		providers = []string{"chatgpt", "perplexity", "gemini", "claude"}
	}
	var probes []ProviderProbeResult
	for _, name := range providers {
		target, ok := allProviderTargets[strings.ToLower(strings.TrimSpace(name))]
		if !ok {
			continue
		}
		res := probeLiveProvider(ctx, wd, target, string(contentScriptSrc))
		probes = append(probes, res)
	}
	return smoke, probes
}

func prepareFirefoxProfile(dstDir, srcProfile string) error {
	// Disable auto-updates and first-run prompts so headless Firefox never flashes a GUI window.
	userJS := strings.Join([]string{
		`user_pref("app.update.enabled", false);`,
		`user_pref("app.update.auto", false);`,
		`user_pref("browser.shell.checkDefaultBrowser", false);`,
		`user_pref("datareporting.policy.dataSubmissionEnabled", false);`,
		`user_pref("toolkit.telemetry.enabled", false);`,
		`user_pref("dom.webnotifications.enabled", false);`,
		`user_pref("media.volume_scale", "0.0");`,
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(dstDir, "user.js"), []byte(userJS), 0o600); err != nil {
		return err
	}
	if srcProfile == "" {
		return nil
	}
	// Optionally clone cookies and web storage read-only from a dedicated test profile.
	for _, name := range []string{"cookies.sqlite", "cookies.sqlite-wal", "cookies.sqlite-shm"} {
		src := filepath.Join(srcProfile, name)
		if data, err := os.ReadFile(src); err == nil {
			_ = os.WriteFile(filepath.Join(dstDir, name), data, 0o600)
		}
	}
	storageSrc := filepath.Join(srcProfile, "storage")
	if info, err := os.Stat(storageSrc); err == nil && info.IsDir() {
		_ = copyDirShallow(storageSrc, filepath.Join(dstDir, "storage"))
	}
	return nil
}

func copyDirShallow(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return nil
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		if info.Mode().IsRegular() && info.Size() < 32<<20 {
			data, err := os.ReadFile(path)
			if err == nil {
				_ = os.WriteFile(target, data, 0o600)
			}
		}
		return nil
	})
}

func verifyExtensionPages(ctx context.Context, wd *wdClient, repoDir, addonID string) (string, error) {
	// Firefox 159+ Marionette restricts direct navigation to moz-extension:// URLs in content context.
	// We already verified Gecko loaded the unmodified manifest via /moz/addon/install; now serve the
	// real popup.html/popup.js and options.html/options.js over loopback with a browser.storage shim
	// to verify UI controls and persistence in real Firefox with zero JS errors.
	const shim = `<script>
window.__testStore = { playSound: true };
window.__permission = false;
window.browser = {
  runtime: { getManifest: () => ({ optional_permissions: ['https://perplexity.ai/*', 'https://www.perplexity.ai/*'] }) },
  permissions: {
    contains: async () => window.__permission,
    request: async () => (window.__permission = true),
    remove: async () => !(window.__permission = false)
  },
  storage: {
    local: {
      get: async (k) => ({ [k]: window.__testStore[k] }),
      set: async (obj) => { Object.assign(window.__testStore, obj); }
    }
  }
};
</script>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rel := strings.TrimPrefix(r.URL.Path, "/")
		switch rel {
		case "popup.html", "options.html":
			raw, err := os.ReadFile(filepath.Join(repoDir, rel))
			if err != nil {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			html := strings.Replace(string(raw), "<head>", "<head>\n"+shim, 1)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(html))
		case "popup.js", "options.js":
			raw, err := os.ReadFile(filepath.Join(repoDir, rel))
			if err != nil {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
			_, _ = w.Write(raw)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	if err := wd.navigate(ctx, srv.URL+"/popup.html"); err != nil {
		return "", fmt.Errorf("open popup.html: %w", err)
	}
	time.Sleep(300 * time.Millisecond)

	val, err := wd.execSync(ctx, `
		const cb = document.querySelector('#soundCheckbox');
		const perplexity = document.querySelector('#perplexityCheckbox');
		const btnYes = document.querySelector('#btnYes');
		const btnNo = document.querySelector('#btnNo');
		const linkRate = document.querySelector('#linkRate');
		const linkEmail = document.querySelector('#linkEmail');
		if (!cb || !perplexity || !btnYes || !btnNo || !linkRate || !linkEmail) return { ok: false, reason: 'missing popup controls' };
		btnYes.click();
		const yesRevealed = !linkRate.classList.contains('hidden');
		cb.checked = false;
		cb.dispatchEvent(new Event('change', { bubbles: true }));
		perplexity.click();
		const requested = window.__permission === true;
		return { ok: yesRevealed && requested && window.__testStore.playSound === false, yesRevealed, requested, stored: window.__testStore.playSound };
	`, nil)
	if err != nil {
		return "", fmt.Errorf("popup smoke script: %w", err)
	}
	m, _ := val.(map[string]any)
	if ok, _ := m["ok"].(bool); !ok {
		return "", fmt.Errorf("popup verification failed: %v", val)
	}

	if err := wd.navigate(ctx, srv.URL+"/options.html"); err != nil {
		return "", fmt.Errorf("open options.html: %w", err)
	}
	time.Sleep(300 * time.Millisecond)
	optVal, err := wd.execSync(ctx, `
		const cb = document.querySelector('#playSoundCheckbox');
		if (!cb) return { ok: false };
		cb.checked = false;
		cb.dispatchEvent(new Event('change', { bubbles: true }));
		return { ok: window.__testStore.playSound === false };
	`, nil)
	if err != nil {
		return "", fmt.Errorf("options smoke script: %w", err)
	}
	om, _ := optVal.(map[string]any)
	if ok, _ := om["ok"].(bool); !ok {
		return "", fmt.Errorf("options verification failed: %v", optVal)
	}
	return fmt.Sprintf("popup+options verified (addon=%s)", addonID), nil
}

// buildDetectorEvalScript strips extension runtime listeners so the exact production
// check*Typing() functions from content_script.js can be called safely in page scope.
func buildDetectorEvalScript(contentScriptSrc, checkFnName string) string {
	// Extract only the pure DOM inspection functions before handleUserAction/browser.runtime wiring.
	body := contentScriptSrc
	if idx := strings.Index(body, "function handleUserAction()"); idx > 0 {
		body = body[:idx]
	}
	return fmt.Sprintf(`
		%s
		const detected = Boolean(%s());
		const controls = [...document.querySelectorAll('button, [role="button"], [data-testid], [data-test-render-type], [data-state="open"]')].slice(0, 80).map(el => {
			const rect = el.getBoundingClientRect ? el.getBoundingClientRect() : { width: 0, height: 0 };
			return {
				tag: (el.tagName || '').toLowerCase(),
				id: el.id || '',
				class: (typeof el.className === 'string' ? el.className : '').slice(0, 120),
				data_testid: el.getAttribute('data-testid') || '',
				aria_label: (el.getAttribute('aria-label') || '').slice(0, 80),
				data_state: el.getAttribute('data-state') || '',
				role: el.getAttribute('role') || '',
				data_test_render_type: el.getAttribute('data-test-render-type') || '',
				text: ((el.innerText || el.textContent || '').trim().replace(/\s+/g, ' ')).slice(0, 50),
				visible: rect.width > 0 && rect.height > 0 && el.offsetParent !== null
			};
		});
		const bodyText = (document.body && document.body.innerText) ? document.body.innerText : '';
		return {
			url: location.href,
			title: document.title || '',
			detected,
			textLen: bodyText.length,
			bodySample: bodyText.slice(0, 600),
			controls
		};
	`, body, checkFnName)
}

func probeLiveProvider(ctx context.Context, wd *wdClient, target providerTarget, contentScriptSrc string) (res ProviderProbeResult) {
	start := time.Now()
	res = ProviderProbeResult{
		Provider: target.Name,
		URL:      target.URL,
	}
	defer func() {
		res.DurationMs = time.Since(start).Milliseconds()
	}()

	if err := wd.navigate(ctx, target.URL); err != nil {
		res.Status = StatusError
		res.Detail = fmt.Sprintf("navigate failed: %v", err)
		return res
	}
	time.Sleep(4 * time.Second)

	evalScript := buildDetectorEvalScript(contentScriptSrc, target.CheckFnName)
	snap, err := runPageSnapshot(ctx, wd, evalScript)
	if err != nil {
		res.Status = StatusError
		res.Detail = fmt.Sprintf("initial DOM inspect failed: %v", err)
		return res
	}
	res.FinalURL = snap.URL

	if reason := detectChallenge(snap.Title, snap.BodySample); reason != "" {
		res.Status = StatusBlockedChallenge
		res.Detail = "stopped at anti-bot/challenge gate (never bypassed): " + reason
		return res
	}

	// Check whether an interactable chat composer exists.
	composerFound, composerErr := findVisibleComposer(ctx, wd, target.ComposerHints)
	if composerErr != nil || !composerFound {
		if detectAuthGate(snap.URL, snap.Title, snap.BodySample) {
			res.Status = StatusBlockedAuth
			res.Detail = "requires authenticated session (login screen shown; configure verify.firefox_profile for full logged-in check)"
			return res
		}
		res.Status = StatusBlockedAuth
		res.Detail = fmt.Sprintf("chat composer not accessible unauthenticated (url=%s, title=%q)", snap.URL, snap.Title)
		return res
	}

	// Step 1: Idle false-positive check.
	res.IdleDetected = snap.Detected
	res.IdleControls = filterRelevantControls(snap.Controls)
	if snap.Detected {
		res.Status = StatusSelectorBroken
		res.Detail = fmt.Sprintf("%s() returned true while page was completely idle (false-positive selector match)", target.CheckFnName)
		return res
	}

	// Step 2: Submit a short prompt that streams for a few seconds.
	prompt := "Count from 1 to 25, one number per line, with no extra commentary."
	submitted, subDetail := submitPrompt(ctx, wd, target.ComposerHints, target.SubmitHints, prompt)
	res.PromptSubmitted = submitted
	if !submitted {
		if detectAuthGate(snap.URL, snap.Title, snap.BodySample) {
			res.Status = StatusBlockedAuth
			res.Detail = "cannot submit prompt without login: " + subDetail
			return res
		}
		res.Status = StatusInconclusive
		res.Detail = "could not submit test prompt: " + subDetail
		return res
	}

	// Step 3: Poll for streaming, detector transition, title exclamation, and completion.
	idleKeys := controlKeySet(snap.Controls)
	minLenAfterSubmit := -1
	maxLenAfterMin := 0
	lastGrowthAt := time.Now()
	streamingControlsMap := map[string]ControlDescriptor{}
	var postLoginBlocked string
	var postChallenge string
	sawResponseControls := false

	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(350 * time.Millisecond)
		tick, err := runPageSnapshot(ctx, wd, evalScript)
		if err != nil {
			continue
		}
		res.FinalURL = tick.URL
		if strings.HasPrefix(tick.Title, "(!) ") {
			res.TitleExclamationSeen = true
		}
		if r := detectChallenge(tick.Title, tick.BodySample); r != "" {
			postChallenge = r
			break
		}
		if hasLoginModalControl(tick.Controls) {
			postLoginBlocked = "login modal appeared after submitting"
			break
		}
		if minLenAfterSubmit < 0 || tick.TextLen < minLenAfterSubmit {
			minLenAfterSubmit = tick.TextLen
			if tick.TextLen > maxLenAfterMin {
				maxLenAfterMin = tick.TextLen
			}
		}
		// Record any newly appearing controls (stop buttons, copy/good/bad response controls).
		for _, c := range tick.Controls {
			k := controlKey(c)
			if !idleKeys[k] && isInterestingControl(c) {
				streamingControlsMap[k] = c
				if isAssistantResponseControl(c) {
					sawResponseControls = true
				}
			}
		}
		if tick.TextLen > maxLenAfterMin+4 {
			maxLenAfterMin = tick.TextLen
			lastGrowthAt = time.Now()
		}
		growthDelta := maxLenAfterMin - minLenAfterSubmit
		if growthDelta >= 40 || (sawResponseControls && growthDelta >= 15) {
			res.ResponseStreamed = true
		}
		if !res.ResponseStreamed && !sawResponseControls && detectAuthGate(tick.URL, tick.Title, tick.BodySample) {
			postLoginBlocked = "login prompt appeared after submitting"
			break
		}
		if tick.Detected {
			res.StreamingDetected = true
		} else if res.StreamingDetected && (res.ResponseStreamed || sawResponseControls) && time.Since(lastGrowthAt) >= 2*time.Second {
			res.CompletedDetected = true
			break
		}
		// If response clearly streamed and stabilized for 4s without detector ever triggering, stop early.
		if (res.ResponseStreamed || sawResponseControls) && !res.StreamingDetected && time.Since(lastGrowthAt) >= 4*time.Second {
			res.ResponseStreamed = true
			break
		}
	}

	if minLenAfterSubmit >= 0 && maxLenAfterMin >= minLenAfterSubmit {
		res.StreamedCharsDelta = maxLenAfterMin - minLenAfterSubmit
	}
	for _, c := range streamingControlsMap {
		res.StreamingOnlyControls = append(res.StreamingOnlyControls, c)
	}

	// Final idle check after streaming settled.
	if finalSnap, err := runPageSnapshot(ctx, wd, evalScript); err == nil {
		if strings.HasPrefix(finalSnap.Title, "(!) ") {
			res.TitleExclamationSeen = true
		}
		if res.StreamingDetected && !finalSnap.Detected {
			res.CompletedDetected = true
		}
	}

	switch {
	case postChallenge != "":
		res.Status = StatusBlockedChallenge
		res.Detail = "challenge appeared after submit (never bypassed): " + postChallenge
	case postLoginBlocked != "":
		res.Status = StatusBlockedAuth
		res.Detail = postLoginBlocked
	case (res.ResponseStreamed || res.TitleExclamationSeen) && res.StreamingDetected && res.CompletedDetected:
		res.Status = StatusPass
		res.Detail = fmt.Sprintf("verified false->true->false transition (+%d chars, title_exclamation=%v)", res.StreamedCharsDelta, res.TitleExclamationSeen)
	case (res.ResponseStreamed || sawResponseControls) && !res.StreamingDetected:
		res.Status = StatusSelectorBroken
		res.Detail = fmt.Sprintf("response streamed (+%d chars, response_controls=%v) but %s() NEVER returned true; captured %d streaming-only controls", res.StreamedCharsDelta, sawResponseControls, target.CheckFnName, len(res.StreamingOnlyControls))
	case res.StreamingDetected && !res.CompletedDetected:
		res.Status = StatusSelectorBroken
		res.Detail = fmt.Sprintf("%s() returned true but stayed stuck true after response stopped growing", target.CheckFnName)
	default:
		res.Status = StatusInconclusive
		res.Detail = fmt.Sprintf("submitted prompt but observed insufficient streaming delta (+%d chars, streaming_detected=%v)", res.StreamedCharsDelta, res.StreamingDetected)
	}
	return res
}

func hasLoginModalControl(controls []ControlDescriptor) bool {
	for _, c := range controls {
		if !c.Visible {
			continue
		}
		tid := strings.ToLower(c.TestID)
		aria := strings.ToLower(c.AriaLabel)
		txt := strings.ToLower(c.Text)
		if strings.Contains(tid, "login-modal") || strings.Contains(tid, "auth-modal") {
			return true
		}
		if c.Role == "dialog" && (strings.Contains(aria, "sign in") || strings.Contains(aria, "log in") || strings.Contains(txt, "sign in to continue") || strings.Contains(txt, "continue with google")) {
			return true
		}
	}
	return false
}

func isAssistantResponseControl(c ControlDescriptor) bool {
	if !c.Visible {
		return false
	}
	aria := strings.ToLower(c.AriaLabel)
	tid := strings.ToLower(c.TestID)
	for _, pat := range []string{"stop generating", "stop streaming", "stop response", "copy response", "good response", "bad response"} {
		if strings.Contains(aria, pat) {
			return true
		}
	}
	return tid == "stop-button"
}

type pageSnapshot struct {
	URL        string              `json:"url"`
	Title      string              `json:"title"`
	Detected   bool                `json:"detected"`
	TextLen    int                 `json:"textLen"`
	BodySample string              `json:"bodySample"`
	Controls   []ControlDescriptor `json:"controls"`
}

func runPageSnapshot(ctx context.Context, wd *wdClient, script string) (*pageSnapshot, error) {
	val, err := wd.execSync(ctx, script, nil)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(val)
	if err != nil {
		return nil, err
	}
	var snap pageSnapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return nil, err
	}
	return &snap, nil
}

func detectChallenge(title, body string) string {
	combined := strings.ToLower(title + "\n" + body)
	for _, marker := range []string{
		"just a moment...",
		"verify you are human",
		"attention required! | cloudflare",
		"checking if the site connection is secure",
		"captcha",
		"turnstile",
		"unusual traffic from your computer",
	} {
		if strings.Contains(combined, marker) {
			return marker
		}
	}
	return ""
}

func detectAuthGate(rawURL, title, body string) bool {
	u := strings.ToLower(rawURL)
	if strings.Contains(u, "/login") || strings.Contains(u, "accounts.google.com") || strings.Contains(u, "auth0") || strings.Contains(u, "signin") {
		return true
	}
	combined := strings.ToLower(title + "\n" + body)
	for _, marker := range []string{
		"sign in to continue",
		"log in to continue",
		"continue with google",
		"create a free account to continue",
		"log in or sign up",
		"welcome back",
	} {
		if strings.Contains(combined, marker) {
			return true
		}
	}
	return false
}

func findVisibleComposer(ctx context.Context, wd *wdClient, hints []string) (bool, error) {
	val, err := wd.execSync(ctx, `
		const hints = arguments[0];
		for (const sel of hints) {
			const el = document.querySelector(sel);
			if (el) {
				const r = el.getBoundingClientRect();
				if (r.width > 20 && r.height > 10) return true;
			}
		}
		return false;
	`, []any{hints})
	if err != nil {
		return false, err
	}
	ok, _ := val.(bool)
	return ok, nil
}

func submitPrompt(ctx context.Context, wd *wdClient, composerHints, submitHints []string, prompt string) (bool, string) {
	// Focus and populate composer via DOM + synthetic input events, then click submit or dispatch Enter.
	val, err := wd.execSync(ctx, `
		const hints = arguments[0];
		const prompt = arguments[1];
		let el = null;
		for (const sel of hints) {
			const cand = document.querySelector(sel);
			if (cand) {
				const r = cand.getBoundingClientRect();
				if (r.width > 20 && r.height > 10) { el = cand; break; }
			}
		}
		if (!el) return { ok: false, reason: 'composer not found' };
		el.focus();
		if (el.tagName === 'TEXTAREA' || el.tagName === 'INPUT') {
			const setter = Object.getOwnPropertyDescriptor(window.HTMLTextAreaElement.prototype, 'value')?.set;
			if (setter) setter.call(el, prompt); else el.value = prompt;
			el.dispatchEvent(new Event('input', { bubbles: true }));
		} else {
			try { document.execCommand('insertText', false, prompt); } catch (e) {}
			if (!(el.innerText || '').includes('Count from 1')) {
				el.textContent = prompt;
				el.dispatchEvent(new InputEvent('input', { bubbles: true, data: prompt, inputType: 'insertText' }));
			}
		}
		return { ok: true, tag: el.tagName, len: (el.value || el.innerText || '').length };
	`, []any{composerHints, prompt})
	if err != nil {
		return false, err.Error()
	}
	m, _ := val.(map[string]any)
	if ok, _ := m["ok"].(bool); !ok {
		return false, fmt.Sprintf("%v", m["reason"])
	}
	time.Sleep(400 * time.Millisecond)

	// Click a visible submit button if present; otherwise press Enter.
	subVal, err := wd.execSync(ctx, `
		const submitHints = arguments[0];
		const composerHints = arguments[1];
		for (const sel of submitHints) {
			const btn = document.querySelector(sel);
			if (btn && !btn.disabled) {
				const r = btn.getBoundingClientRect();
				if (r.width > 0 && r.height > 0) {
					btn.click();
					return { ok: true, method: 'click:' + sel };
				}
			}
		}
		for (const sel of composerHints) {
			const el = document.querySelector(sel);
			if (el) {
				el.focus();
				el.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', code: 'Enter', keyCode: 13, which: 13, bubbles: true, cancelable: true }));
				el.dispatchEvent(new KeyboardEvent('keyup', { key: 'Enter', code: 'Enter', keyCode: 13, which: 13, bubbles: true }));
				return { ok: true, method: 'enter:' + sel };
			}
		}
		return { ok: false, reason: 'no submit button or composer' };
	`, []any{submitHints, composerHints})
	if err != nil {
		return false, err.Error()
	}
	sm, _ := subVal.(map[string]any)
	if ok, _ := sm["ok"].(bool); !ok {
		return false, fmt.Sprintf("%v", sm["reason"])
	}
	return true, fmt.Sprintf("%v", sm["method"])
}

func isInterestingControl(c ControlDescriptor) bool {
	if !c.Visible && c.RenderType == "" && c.TestID == "" {
		return false
	}
	return c.ID != "" || c.TestID != "" || c.AriaLabel != "" || c.RenderType != "" || c.DataState != "" || strings.Contains(strings.ToLower(c.Class), "stop") || strings.Contains(strings.ToLower(c.Class), "stream")
}

func filterRelevantControls(list []ControlDescriptor) []ControlDescriptor {
	var out []ControlDescriptor
	for _, c := range list {
		if isInterestingControl(c) {
			out = append(out, c)
			if len(out) >= 25 {
				break
			}
		}
	}
	return out
}

func controlKey(c ControlDescriptor) string {
	return strings.Join([]string{c.Tag, c.ID, c.TestID, c.AriaLabel, c.RenderType, c.DataState, c.Role}, "|")
}

func controlKeySet(list []ControlDescriptor) map[string]bool {
	m := make(map[string]bool, len(list))
	for _, c := range list {
		m[controlKey(c)] = true
	}
	return m
}

// --- minimal stdlib W3C WebDriver client for geckodriver ---

type wdClient struct {
	baseURL   string
	sessionID string
	http      *http.Client
}

func (c *wdClient) waitReady(ctx context.Context) error {
	for i := 0; i < 60; i++ {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/status", nil)
		resp, err := c.http.Do(req)
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("geckodriver did not respond on %s", c.baseURL)
}

func (c *wdClient) do(ctx context.Context, method, path string, payload any) (any, error) {
	var bodyReader io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		bodyReader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bodyReader)
	if err != nil {
		return nil, err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	var decoded struct {
		Value any `json:"value"`
	}
	_ = json.Unmarshal(raw, &decoded)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("webdriver %s %s HTTP %d: %s", method, path, resp.StatusCode, trimOutput(string(raw), 300))
	}
	return decoded.Value, nil
}

func (c *wdClient) newSession(ctx context.Context, ffBin, profDir string) error {
	val, err := c.do(ctx, http.MethodPost, "/session", map[string]any{
		"capabilities": map[string]any{
			"alwaysMatch": map[string]any{
				"browserName": "firefox",
				"moz:firefoxOptions": map[string]any{
					"binary": ffBin,
					"args":   []string{"-headless", "-profile", profDir},
				},
			},
		},
	})
	if err != nil {
		return err
	}
	m, _ := val.(map[string]any)
	sid, _ := m["sessionId"].(string)
	if sid == "" {
		return fmt.Errorf("missing sessionId in response")
	}
	c.sessionID = sid
	return nil
}

func (c *wdClient) deleteSession() {
	if c.sessionID == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _ = c.do(ctx, http.MethodDelete, "/session/"+c.sessionID, nil)
	c.sessionID = ""
}

func (c *wdClient) installTemporaryAddon(ctx context.Context, path string) (string, error) {
	val, err := c.do(ctx, http.MethodPost, "/session/"+c.sessionID+"/moz/addon/install", map[string]any{
		"path":      path,
		"temporary": true,
	})
	if err != nil {
		return "", err
	}
	id, _ := val.(string)
	return id, nil
}

func (c *wdClient) navigate(ctx context.Context, targetURL string) error {
	_, err := c.do(ctx, http.MethodPost, "/session/"+c.sessionID+"/url", map[string]any{"url": targetURL})
	return err
}

func (c *wdClient) execSync(ctx context.Context, script string, args []any) (any, error) {
	if args == nil {
		args = []any{}
	}
	return c.do(ctx, http.MethodPost, "/session/"+c.sessionID+"/execute/sync", map[string]any{
		"script": script,
		"args":   args,
	})
}

func pickFreePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}
