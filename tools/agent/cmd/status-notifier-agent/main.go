package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/smolkapps/ChatGPT-Status-Notifier/tools/agent/internal/config"
	"github.com/smolkapps/ChatGPT-Status-Notifier/tools/agent/internal/feedback"
	"github.com/smolkapps/ChatGPT-Status-Notifier/tools/agent/internal/notify"
	"github.com/smolkapps/ChatGPT-Status-Notifier/tools/agent/internal/state"
	"github.com/smolkapps/ChatGPT-Status-Notifier/tools/agent/internal/triage"
	"github.com/smolkapps/ChatGPT-Status-Notifier/tools/agent/internal/updater"
	"github.com/smolkapps/ChatGPT-Status-Notifier/tools/agent/internal/verify"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	sub := os.Args[1]
	args := os.Args[2:]
	ctx := context.Background()

	var err error
	switch sub {
	case "poll":
		err = cmdPoll(ctx, args)
	case "list":
		err = cmdList(args)
	case "show":
		err = cmdShow(args)
	case "triage":
		err = cmdTriage(ctx, args)
	case "respond":
		err = cmdRespond(ctx, args)
	case "update":
		err = cmdUpdate(ctx, args)
	case "dismiss":
		err = cmdDismiss(args)
	case "verify":
		err = cmdVerify(ctx, args)
	case "status":
		err = cmdStatus(args)
	case "-h", "--help", "help":
		usage()
		return
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand %q\n", sub)
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Print(`status-notifier-agent — zero-token daily feedback watcher & 4-week verification/repair agent

Usage:
  status-notifier-agent poll    [--config PATH] [--seed] [--no-triage] [--no-notify]
  status-notifier-agent list    [--config PATH] [--all]
  status-notifier-agent show    [--config PATH] <item-id>
  status-notifier-agent triage  [--config PATH] <item-id>
  status-notifier-agent respond [--config PATH] [--message TEXT | --message-file PATH] [--confirm] <item-id>
  status-notifier-agent update  [--config PATH] [--open-pr] [--dry-run] <item-id>
  status-notifier-agent dismiss [--config PATH] [--reason TEXT] <item-id>
  status-notifier-agent verify  [--config PATH] [--if-due] [--interval-days 28] [--runner all|local|firefox|novita|notte] [--auto-fix] [--skip-live] [--dry-run-fix] [--no-notify]
  status-notifier-agent status  [--config PATH]
`)
}

func loadRuntime(configPath, repoFlag string) (*config.Config, *state.Store, error) {
	repoDir := repoFlag
	if repoDir == "" {
		repoDir = detectRepoDir()
	}
	cfg, err := config.Load(configPath, repoDir)
	if err != nil {
		return nil, nil, err
	}
	if cfg.RepoDir == "" {
		cfg.RepoDir = repoDir
	}
	store, err := state.NewStore(cfg.StateDir)
	if err != nil {
		return nil, nil, err
	}
	return cfg, store, nil
}

func detectRepoDir() string {
	cwd, err := os.Getwd()
	if err != nil {
		return "."
	}
	dir := cwd
	for i := 0; i < 6; i++ {
		if _, err := os.Stat(filepath.Join(dir, "manifest.json")); err == nil {
			if _, err := os.Stat(filepath.Join(dir, "content_script.js")); err == nil {
				return dir
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return cwd
}

func cmdPoll(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("poll", flag.ExitOnError)
	cfgPath := fs.String("config", "", "config JSON path")
	repoFlag := fs.String("repo", "", "repo directory override")
	seed := fs.Bool("seed", false, "mark currently fetched items as already seen without triaging or notifying")
	noTriage := fs.Bool("no-triage", false, "skip LLM triage even when new feedback is found")
	noNotify := fs.Bool("no-notify", false, "skip Telegram/webhook notifications")
	_ = fs.Parse(args)

	cfg, store, err := loadRuntime(*cfgPath, *repoFlag)
	if err != nil {
		return err
	}
	st, err := store.Load()
	if err != nil {
		return err
	}

	var allItems []feedback.Item
	var sourceErrs []string

	// 1. Mozilla Add-ons (AMO) reviews (public, zero tokens).
	if cfg.AMOSlug != "" {
		amoItems, err := feedback.FetchAMOReviews(ctx, nil, "", cfg.AMOSlug)
		if err != nil {
			sourceErrs = append(sourceErrs, fmt.Sprintf("amo: %v", err))
		} else {
			allItems = append(allItems, amoItems...)
		}
	}

	// 2. GitHub Issues & non-maintainer Comments across configured repos (zero tokens).
	// Read public repos without shelling out to macOS Keychain (`gh auth token`) so non-interactive LaunchAgents never block.
	ghToken := cfg.Secret("GH_TOKEN")
	if ghToken == "" {
		ghToken = cfg.Secret("GITHUB_TOKEN")
	}
	for _, repo := range cfg.GitHubRepos {
		ghItems, err := feedback.FetchGitHubFeedback(ctx, nil, "", ghToken, repo, cfg.Maintainers)
		if err != nil {
			sourceErrs = append(sourceErrs, fmt.Sprintf("github(%s): %v", repo, err))
		} else {
			allItems = append(allItems, ghItems...)
		}
	}

	// 3. Optional JSONL feedback inbox.
	if cfg.InboxJSONLPath != "" {
		if items, err := feedback.FetchJSONLInbox(cfg.InboxJSONLPath, "ai-status-notifier"); err != nil {
			sourceErrs = append(sourceErrs, fmt.Sprintf("jsonl: %v", err))
		} else {
			allItems = append(allItems, items...)
		}
	}

	// 4. Optional local or SSH mbox inbox (keyword-filtered).
	if cfg.InboxMboxPath != "" {
		if items, err := feedback.FetchMboxFeedback(ctx, cfg.InboxMboxSSH, cfg.InboxMboxPath, cfg.InboxKeywords); err != nil {
			sourceErrs = append(sourceErrs, fmt.Sprintf("mbox: %v", err))
		} else {
			allItems = append(allItems, items...)
		}
	}

	now := time.Now().UTC()
	var newActionable []feedback.Item
	noiseSkipped := 0
	seededCount := 0

	for _, item := range allItems {
		if _, seen := st.Seen[item.ID]; seen {
			continue
		}
		if *seed {
			status := "seeded"
			if item.NoiseReason != "" {
				status = "noise_spam"
			}
			st.Seen[item.ID] = state.SeenRecord{
				ID:        item.ID,
				Source:    item.Source,
				Status:    status,
				FirstSeen: now,
				UpdatedAt: now,
				Note:      item.NoiseReason,
			}
			seededCount++
			continue
		}
		if item.NoiseReason != "" {
			st.Seen[item.ID] = state.SeenRecord{
				ID:        item.ID,
				Source:    item.Source,
				Status:    "noise_spam",
				FirstSeen: now,
				UpdatedAt: now,
				Note:      item.NoiseReason,
			}
			noiseSkipped++
			continue
		}
		newActionable = append(newActionable, item)
	}

	if *seed {
		if err := store.Update(func(cur *state.State) error {
			cur.LastPollAt = now
			for k, v := range st.Seen {
				if _, exists := cur.Seen[k]; !exists {
					cur.Seen[k] = v
				}
			}
			return nil
		}); err != nil {
			return err
		}
		fmt.Printf("SEEDED count=%d total_fetched=%d source_errors=%d\n", seededCount, len(allItems), len(sourceErrs))
		for _, se := range sourceErrs {
			fmt.Fprintf(os.Stderr, "warn: %s\n", se)
		}
		return nil
	}

	// Zero-token fast path: no new actionable feedback.
	if len(newActionable) == 0 {
		if err := store.Update(func(cur *state.State) error {
			cur.LastPollAt = now
			for k, v := range st.Seen {
				if _, exists := cur.Seen[k]; !exists {
					cur.Seen[k] = v
				}
			}
			return nil
		}); err != nil {
			return err
		}
		fmt.Printf("NO_NEW_FEEDBACK checked=%d noise_filtered=%d source_errors=%d llm_tokens=0\n", len(allItems), noiseSkipped, len(sourceErrs))
		for _, se := range sourceErrs {
			fmt.Fprintf(os.Stderr, "warn: %s\n", se)
		}
		return nil
	}

	// New actionable feedback found -> persist pending entries, run confined triage (if enabled), and notify.
	notifier := notify.FromConfig(cfg)
	var saved []feedback.PendingEntry
	for _, item := range newActionable {
		entry := feedback.PendingEntry{
			Item:      item,
			Status:    "pending",
			SavedAt:   now,
			UpdatedAt: now,
		}
		if !*noTriage && cfg.Triage.Enabled {
			tr, terr := triage.TriageItem(ctx, cfg, nil, item)
			if terr != nil {
				fmt.Fprintf(os.Stderr, "warn: triage %s failed: %v\n", item.ID, terr)
			} else {
				entry.Triage = tr
			}
		}
		if err := store.SavePending(item.ID, entry); err != nil {
			return err
		}
		st.Seen[item.ID] = state.SeenRecord{
			ID:        item.ID,
			Source:    item.Source,
			Status:    "pending",
			FirstSeen: now,
			UpdatedAt: now,
		}
		saved = append(saved, entry)
	}
	if err := store.Update(func(cur *state.State) error {
		cur.LastPollAt = now
		for k, v := range st.Seen {
			if _, exists := cur.Seen[k]; !exists {
				cur.Seen[k] = v
			}
		}
		return nil
	}); err != nil {
		return err
	}

	fmt.Printf("NEW_FEEDBACK count=%d noise_filtered=%d source_errors=%d\n", len(saved), noiseSkipped, len(sourceErrs))
	for _, e := range saved {
		printEntrySummary(e)
		if !*noNotify && notifier.Enabled() {
			msg := formatFeedbackNotification(e)
			for _, nerr := range notifier.Send(ctx, msg, map[string]any{
				"event": "new_feedback",
				"entry": e,
			}) {
				fmt.Fprintf(os.Stderr, "warn: notify %s: %v\n", e.Item.ID, nerr)
			}
		}
	}
	return nil
}

func cmdList(args []string) error {
	fs := flag.NewFlagSet("list", flag.ExitOnError)
	cfgPath := fs.String("config", "", "config JSON path")
	repoFlag := fs.String("repo", "", "repo directory override")
	all := fs.Bool("all", false, "include responded/updated/dismissed items")
	_ = fs.Parse(args)

	_, store, err := loadRuntime(*cfgPath, *repoFlag)
	if err != nil {
		return err
	}
	files, err := store.ListPendingFiles()
	if err != nil {
		return err
	}
	shown := 0
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var e feedback.PendingEntry
		if err := json.Unmarshal(raw, &e); err != nil {
			continue
		}
		if !*all && e.Status != "pending" {
			continue
		}
		printEntrySummary(e)
		shown++
	}
	if shown == 0 {
		fmt.Println("No pending feedback items.")
	}
	return nil
}

func cmdShow(args []string) error {
	fs := flag.NewFlagSet("show", flag.ExitOnError)
	cfgPath := fs.String("config", "", "config JSON path")
	repoFlag := fs.String("repo", "", "repo directory override")
	_ = fs.Parse(args)
	if fs.NArg() < 1 {
		return fmt.Errorf("usage: show <item-id>")
	}
	_, store, err := loadRuntime(*cfgPath, *repoFlag)
	if err != nil {
		return err
	}
	var e feedback.PendingEntry
	if err := store.LoadPending(fs.Arg(0), &e); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(e, "", "  ")
	fmt.Println(string(b))
	return nil
}

func cmdTriage(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("triage", flag.ExitOnError)
	cfgPath := fs.String("config", "", "config JSON path")
	repoFlag := fs.String("repo", "", "repo directory override")
	_ = fs.Parse(args)
	if fs.NArg() < 1 {
		return fmt.Errorf("usage: triage <item-id>")
	}
	cfg, store, err := loadRuntime(*cfgPath, *repoFlag)
	if err != nil {
		return err
	}
	id := fs.Arg(0)
	var e feedback.PendingEntry
	if err := store.LoadPending(id, &e); err != nil {
		return err
	}
	tr, err := triage.TriageItem(ctx, cfg, nil, e.Item)
	if err != nil {
		return err
	}
	e.Triage = tr
	e.UpdatedAt = time.Now().UTC()
	if err := store.SavePending(id, e); err != nil {
		return err
	}
	printEntrySummary(e)
	return nil
}

func cmdRespond(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("respond", flag.ExitOnError)
	cfgPath := fs.String("config", "", "config JSON path")
	repoFlag := fs.String("repo", "", "repo directory override")
	message := fs.String("message", "", "explicit response text overriding triage draft")
	messageFile := fs.String("message-file", "", "path to file containing response text")
	confirm := fs.Bool("confirm", false, "explicitly approve sending the exact verbatim response")
	_ = fs.Parse(args)
	if fs.NArg() < 1 {
		return fmt.Errorf("usage: respond [--message TEXT | --message-file PATH] [--confirm] <item-id>")
	}
	cfg, store, err := loadRuntime(*cfgPath, *repoFlag)
	if err != nil {
		return err
	}
	id := fs.Arg(0)
	return runRespond(ctx, cfg, store, id, *message, *messageFile, *confirm, os.Stdout, os.Stdin, isInteractiveStdin())
}

func runRespond(ctx context.Context, cfg *config.Config, store *state.Store, id, message, messageFile string, confirm bool, out io.Writer, in io.Reader, interactive bool) error {
	var e feedback.PendingEntry
	if err := store.LoadPending(id, &e); err != nil {
		return err
	}

	replyText := strings.TrimSpace(message)
	if messageFile != "" {
		data, err := os.ReadFile(messageFile)
		if err != nil {
			return err
		}
		replyText = strings.TrimSpace(string(data))
	}
	if replyText == "" && e.Triage != nil {
		replyText = strings.TrimSpace(e.Triage.QuickResponseDraft)
	}
	if replyText == "" {
		return fmt.Errorf("no drafted response found for %s; pass --message or run `triage %s` first", id, id)
	}

	target := strings.TrimSpace(e.Item.URL)
	if target == "" && e.Item.Source == feedback.SourceAMO && cfg.AMOSlug != "" && e.Item.AMOReviewID > 0 {
		target = feedback.AMOReviewURL(cfg.AMOSlug, e.Item.AMOReviewID)
	}
	if target == "" {
		target = e.Item.ReplyToEmail
	}
	fmt.Fprintf(out, "=== EXACT RESPONSE PREVIEW ===\n")
	fmt.Fprintf(out, "Item ID: %s\nSource:  %s\nTarget:  %s\nAuthor:  %s\nTitle:   %s\n", e.Item.ID, e.Item.Source, target, e.Item.Author, e.Item.Title)
	fmt.Fprintf(out, "--- VERBATIM REPLY BODY ---\n%s\n--- END VERBATIM REPLY BODY ---\n", replyText)

	if e.Item.Source == feedback.SourceAMO {
		fmt.Fprintf(out, "\nMozilla Add-ons (AMO) review replies cannot be posted with JWT API keys\n")
		fmt.Fprintf(out, "(POST /api/v5/ratings/rating/<id>/reply/ returns HTTP 401; RatingViewSet accepts only a signed-in web session).\n")
		fmt.Fprintf(out, "Open the review in a signed-in browser and paste the exact text above:\n  %s\n", target)
		fmt.Fprintf(out, "Note: Mozilla emails the reviewer only when a reply is newly posted, not when an existing reply is edited.\n")
		fmt.Fprintf(out, "Item %q remains pending until the next `poll` sees the live reply (or run `dismiss`).\n", id)
		return nil
	}

	if !confirm {
		if !interactive {
			fmt.Fprintf(out, "\nApproval required. Re-run with --confirm to send this exact text:\n  status-notifier-agent respond --confirm %q\n", id)
			return nil
		}
		fmt.Fprint(out, "\nSend this exact verbatim reply? Type 'yes' to confirm: ")
		reader := bufio.NewReader(in)
		ans, _ := reader.ReadString('\n')
		if strings.ToLower(strings.TrimSpace(ans)) != "yes" {
			fmt.Fprintln(out, "Canceled. Nothing sent.")
			return nil
		}
	}

	var (
		replyURL string
		err      error
	)
	switch e.Item.Source {
	case feedback.SourceGitHubIssue, feedback.SourceGitHubComment:
		ghToken := feedback.ResolveGitHubToken(cfg.Secret("GH_TOKEN"))
		if ghToken == "" {
			ghToken = cfg.Secret("GITHUB_TOKEN")
		}
		replyURL, err = feedback.PostGitHubComment(ctx, nil, "", ghToken, e.Item.Repo, e.Item.IssueNumber, replyText)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Posted GitHub comment: %s\n", replyURL)
	default:
		return fmt.Errorf("automated reply delivery not configured for source %q (recipient: %s); send via your mail responder after approval", e.Item.Source, e.Item.ReplyToEmail)
	}

	now := time.Now().UTC()
	e.Status = "responded"
	e.ReplyURL = replyURL
	e.UpdatedAt = now
	if err := store.SavePending(id, e); err != nil {
		return err
	}
	st, err := store.Load()
	if err == nil {
		rec := st.Seen[id]
		rec.Status = "responded"
		rec.ReplyURL = replyURL
		rec.UpdatedAt = now
		st.Seen[id] = rec
		_ = store.Save(st)
	}
	return nil
}

func cmdUpdate(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("update", flag.ExitOnError)
	cfgPath := fs.String("config", "", "config JSON path")
	repoFlag := fs.String("repo", "", "repo directory override")
	openPR := fs.Bool("open-pr", false, "push feature branch and open a Draft PR if verification passes")
	dryRun := fs.Bool("dry-run", false, "preview branch and coding-agent command without modifying files")
	_ = fs.Parse(args)
	if fs.NArg() < 1 {
		return fmt.Errorf("usage: update [--open-pr] [--dry-run] <item-id>")
	}
	cfg, store, err := loadRuntime(*cfgPath, *repoFlag)
	if err != nil {
		return err
	}
	id := fs.Arg(0)
	var e feedback.PendingEntry
	if err := store.LoadPending(id, &e); err != nil {
		return err
	}

	prompt := updater.BuildFeedbackUpdatePrompt(e)
	commitMsg := fmt.Sprintf("Address user feedback %s", e.Item.ID)
	prTitle := fmt.Sprintf("Feedback update (%s): %s", e.Item.ID, e.Item.Title)
	prBody := fmt.Sprintf("Implements app update for feedback `%s` (%s).\n\nVerified with `node --check` and `node --test tests/*.test.cjs`. AMO publishing remains gated.", e.Item.ID, e.Item.URL)

	res, err := updater.RunInWorktree(ctx, cfg, "feedback", e.Item.ID, prompt, commitMsg, prTitle, prBody, *openPR, *dryRun)
	if res != nil {
		b, _ := json.MarshalIndent(res, "", "  ")
		fmt.Println(string(b))
	}
	if err != nil {
		return err
	}
	if !*dryRun && res != nil && res.CommitSHA != "" {
		now := time.Now().UTC()
		e.Status = "updated"
		e.BranchName = res.BranchName
		e.PRURL = res.PRURL
		e.Notes = res.Summary
		e.UpdatedAt = now
		_ = store.SavePending(id, e)
		if st, serr := store.Load(); serr == nil {
			rec := st.Seen[id]
			rec.Status = "updated"
			rec.BranchName = res.BranchName
			rec.PRURL = res.PRURL
			rec.UpdatedAt = now
			st.Seen[id] = rec
			_ = store.Save(st)
		}
	}
	return nil
}

func cmdDismiss(args []string) error {
	fs := flag.NewFlagSet("dismiss", flag.ExitOnError)
	cfgPath := fs.String("config", "", "config JSON path")
	repoFlag := fs.String("repo", "", "repo directory override")
	reason := fs.String("reason", "dismissed", "reason for dismissing")
	_ = fs.Parse(args)
	if fs.NArg() < 1 {
		return fmt.Errorf("usage: dismiss [--reason TEXT] <item-id>")
	}
	_, store, err := loadRuntime(*cfgPath, *repoFlag)
	if err != nil {
		return err
	}
	id := fs.Arg(0)
	var e feedback.PendingEntry
	if err := store.LoadPending(id, &e); err != nil {
		return err
	}
	now := time.Now().UTC()
	e.Status = "dismissed"
	e.Notes = *reason
	e.UpdatedAt = now
	if err := store.SavePending(id, e); err != nil {
		return err
	}
	if st, serr := store.Load(); serr == nil {
		rec := st.Seen[id]
		rec.Status = "dismissed"
		rec.Note = *reason
		rec.UpdatedAt = now
		st.Seen[id] = rec
		_ = store.Save(st)
	}
	fmt.Printf("Dismissed %s (%s)\n", id, *reason)
	return nil
}

func cmdVerify(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("verify", flag.ExitOnError)
	cfgPath := fs.String("config", "", "config JSON path")
	repoFlag := fs.String("repo", "", "repo directory override")
	ifDue := fs.Bool("if-due", false, "exit 0 immediately with 0 tokens/credits if interval-days has not elapsed")
	intervalDays := fs.Int("interval-days", 0, "minimum days between scheduled runs (defaults to config verify.interval_days, 28)")
	runner := fs.String("runner", "all", "runners to execute: all, local, firefox, novita, notte")
	autoFix := fs.Bool("auto-fix", false, "automatically open a fix branch/draft PR ONLY when a live provider returns SELECTOR_BROKEN")
	dryRunFix := fs.Bool("dry-run-fix", false, "simulate auto-fix without invoking the coding agent")
	skipLive := fs.Bool("skip-live", false, "skip live AI website probes in Firefox runner (still runs addon install + popup/options smoke)")
	noNotify := fs.Bool("no-notify", false, "skip Telegram/webhook report notification")
	_ = fs.Parse(args)

	cfg, store, err := loadRuntime(*cfgPath, *repoFlag)
	if err != nil {
		return err
	}
	st, err := store.Load()
	if err != nil {
		return err
	}

	days := *intervalDays
	if days <= 0 {
		days = cfg.Verify.IntervalDays
	}
	now := time.Now().UTC()
	if *ifDue && !verify.IsDue(st.LastVerifyAt, now, days) {
		nextDue := st.LastVerifyAt.Add(time.Duration(days) * 24 * time.Hour)
		fmt.Printf("VERIFY_NOT_DUE last_run=%s next_due=%s llm_tokens=0\n", st.LastVerifyAt.Format(time.RFC3339), nextDue.Format(time.RFC3339))
		return nil
	}

	report := &verify.VerificationReport{
		RunID:     "verify-" + now.Format("20060102-150405"),
		StartedAt: now,
		Runner:    *runner,
	}

	mode := strings.ToLower(strings.TrimSpace(*runner))
	runLocal := mode == "all" || mode == "local"
	runNovita := mode == "all" || mode == "novita"
	runFirefox := mode == "all" || mode == "firefox"
	runNotte := mode == "notte"

	if runLocal {
		report.LocalChecks = verify.RunLocalChecks(ctx, cfg.RepoDir)
	}
	if runNovita {
		steps, sbxLabel := verify.RunNovitaSandbox(ctx, cfg.RepoDir, cfg.Verify.UVBin, cfg.Secret(cfg.Verify.NovitaKeyEnv))
		report.SandboxChecks = append(report.SandboxChecks, steps...)
		report.SandboxIDVerified = sbxLabel
	}
	if runNotte {
		step := verify.RunNotteHealthCheck(ctx, "", cfg.Secret(cfg.Verify.NotteKeyEnv), nil)
		report.SandboxChecks = append(report.SandboxChecks, step)
	}
	if runFirefox {
		smoke, probes := verify.RunFirefoxSuite(ctx, verify.FirefoxOptions{
			RepoDir:        cfg.RepoDir,
			FirefoxBinary:  cfg.Verify.FirefoxBinary,
			GeckodriverBin: cfg.Verify.GeckodriverBin,
			SourceProfile:  cfg.Verify.FirefoxProfile,
			Providers:      cfg.Verify.Providers,
			SkipLiveProbes: *skipLive,
		})
		report.AddonSmoke = &smoke
		report.ProviderProbes = probes
	}

	report.ComputeSummary()

	if *autoFix && verify.ShouldAutoFix(report) {
		if ferr := verify.RunAutoFix(ctx, cfg, report, *dryRunFix); ferr != nil {
			fmt.Fprintf(os.Stderr, "warn: autofix failed: %v\n", ferr)
		}
	}

	report.FinishedAt = time.Now().UTC()
	reportPath, err := store.SaveReport(report.RunID, report)
	if err != nil {
		return err
	}

	if err := store.Update(func(cur *state.State) error {
		cur.LastVerifyAt = report.FinishedAt
		cur.LastVerifyStatus = string(report.OverallStatus)
		return nil
	}); err != nil {
		return err
	}

	b, _ := json.MarshalIndent(report, "", "  ")
	fmt.Println(string(b))
	fmt.Fprintf(os.Stderr, "saved report: %s\n", reportPath)

	notifier := notify.FromConfig(cfg)
	shouldNotify := !*noNotify && notifier.Enabled() && (!cfg.Verify.QuietOnPass || report.OverallStatus != verify.StatusPass)
	if shouldNotify {
		msg := formatVerifyNotification(report, reportPath)
		for _, nerr := range notifier.Send(ctx, msg, map[string]any{
			"event":       "periodic_verify",
			"report_path": reportPath,
			"report":      report,
		}) {
			fmt.Fprintf(os.Stderr, "warn: notify verify: %v\n", nerr)
		}
	}

	if report.OverallStatus == verify.StatusError {
		return fmt.Errorf("verification finished with ERROR status (see %s)", reportPath)
	}
	return nil
}

func cmdStatus(args []string) error {
	fs := flag.NewFlagSet("status", flag.ExitOnError)
	cfgPath := fs.String("config", "", "config JSON path")
	repoFlag := fs.String("repo", "", "repo directory override")
	_ = fs.Parse(args)

	cfg, store, err := loadRuntime(*cfgPath, *repoFlag)
	if err != nil {
		return err
	}
	st, err := store.Load()
	if err != nil {
		return err
	}

	counts := map[string]int{}
	for _, r := range st.Seen {
		counts[r.Status]++
	}
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	fmt.Printf("RepoDir:           %s\n", cfg.RepoDir)
	fmt.Printf("StateDir:          %s\n", cfg.StateDir)
	fmt.Printf("LastPollAt:        %s\n", fmtTime(st.LastPollAt))
	fmt.Printf("LastVerifyAt:      %s (status=%s)\n", fmtTime(st.LastVerifyAt), st.LastVerifyStatus)
	if !st.LastVerifyAt.IsZero() {
		nextDue := st.LastVerifyAt.Add(time.Duration(cfg.Verify.IntervalDays) * 24 * time.Hour)
		fmt.Printf("NextVerifyDue:     %s (every %d days)\n", nextDue.Format(time.RFC3339), cfg.Verify.IntervalDays)
	}
	fmt.Printf("TrackedItems:      %d", len(st.Seen))
	if len(keys) > 0 {
		var parts []string
		for _, k := range keys {
			parts = append(parts, fmt.Sprintf("%s=%d", k, counts[k]))
		}
		fmt.Printf(" (%s)", strings.Join(parts, ", "))
	}
	fmt.Println()
	fmt.Printf("SecretsConfigured: novita=%v notte=%v telegram=%v\n",
		cfg.Secret(cfg.Verify.NovitaKeyEnv) != "",
		cfg.Secret(cfg.Verify.NotteKeyEnv) != "",
		cfg.Secret(cfg.Notify.TelegramTokenEnv) != "" && cfg.Secret(cfg.Notify.TelegramChatEnv) != "",
	)
	return nil
}

func fmtTime(t time.Time) string {
	if t.IsZero() {
		return "never"
	}
	return t.Format(time.RFC3339)
}

func printEntrySummary(e feedback.PendingEntry) {
	fmt.Printf("[%s] %s | %s | author=%s | status=%s\n", e.Item.ID, e.Item.Source, e.Item.Title, e.Item.Author, e.Status)
	if e.Item.URL != "" {
		fmt.Printf("  URL: %s\n", e.Item.URL)
	}
	if e.Item.Body != "" {
		body := strings.ReplaceAll(e.Item.Body, "\n", " ")
		if len(body) > 180 {
			body = body[:180] + "..."
		}
		fmt.Printf("  Body: %s\n", body)
	}
	if e.Triage != nil {
		fmt.Printf("  Triage: action=%s category=%s severity=%s injection=%v\n",
			e.Triage.RecommendedAction, e.Triage.Category, e.Triage.Severity, e.Triage.InjectionDetected)
		if e.Triage.Reasoning != "" {
			fmt.Printf("  Why: %s\n", e.Triage.Reasoning)
		}
		if e.Triage.QuickResponseDraft != "" {
			fmt.Printf("  Draft reply: %s\n", e.Triage.QuickResponseDraft)
		}
		if e.Triage.AppUpdatePlan.Summary != "" {
			fmt.Printf("  Update plan: %s\n", e.Triage.AppUpdatePlan.Summary)
		}
	}
	fmt.Printf("  Option 1 (Quick response): status-notifier-agent respond %q\n", e.Item.ID)
	fmt.Printf("  Option 2 (Update app):     status-notifier-agent update --open-pr %q\n", e.Item.ID)
	fmt.Printf("  Option 3 (Dismiss):        status-notifier-agent dismiss %q\n\n", e.Item.ID)
}

func formatFeedbackNotification(e feedback.PendingEntry) string {
	var b strings.Builder
	fmt.Fprintf(&b, "AI Chat Status Notifier — New Feedback\n")
	fmt.Fprintf(&b, "ID: %s (%s)\nAuthor: %s\nTitle: %s\n", e.Item.ID, e.Item.Source, e.Item.Author, e.Item.Title)
	if e.Item.URL != "" {
		fmt.Fprintf(&b, "Link: %s\n", e.Item.URL)
	}
	body := e.Item.Body
	if len(body) > 400 {
		body = body[:400] + "..."
	}
	if body != "" {
		fmt.Fprintf(&b, "\nFeedback:\n%s\n", body)
	}
	if e.Triage != nil {
		fmt.Fprintf(&b, "\nRecommended: %s (%s / %s)\nReason: %s\n",
			e.Triage.RecommendedAction, e.Triage.Category, e.Triage.Severity, e.Triage.Reasoning)
		if e.Triage.QuickResponseDraft != "" {
			fmt.Fprintf(&b, "\nDraft Quick Response (requires approval):\n%s\n", e.Triage.QuickResponseDraft)
		}
		if e.Triage.AppUpdatePlan.Summary != "" {
			fmt.Fprintf(&b, "\nProposed App Update:\n%s\n", e.Triage.AppUpdatePlan.Summary)
		}
	}
	fmt.Fprintf(&b, "\nActions:\n1) status-notifier-agent respond %s\n2) status-notifier-agent update --open-pr %s\n3) status-notifier-agent dismiss %s",
		e.Item.ID, e.Item.ID, e.Item.ID)
	return b.String()
}

func formatVerifyNotification(r *verify.VerificationReport, reportPath string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "AI Chat Status Notifier — 4-Week Verification: %s\nRun: %s (runner=%s)\n", r.OverallStatus, r.RunID, r.Runner)
	for _, s := range r.LocalChecks {
		fmt.Fprintf(&b, "• %s: %s\n", s.Name, s.Status)
	}
	for _, s := range r.SandboxChecks {
		fmt.Fprintf(&b, "• %s: %s\n", s.Name, s.Status)
	}
	if r.AddonSmoke != nil {
		fmt.Fprintf(&b, "• %s: %s\n", r.AddonSmoke.Name, r.AddonSmoke.Status)
	}
	for _, p := range r.ProviderProbes {
		fmt.Fprintf(&b, "• live/%s: %s — %s\n", p.Provider, p.Status, p.Detail)
	}
	if r.AutoFixTriggered {
		fmt.Fprintf(&b, "\nAuto-fix: %s\n", r.AutoFixSummary)
		if r.AutoFixPRURL != "" {
			fmt.Fprintf(&b, "Draft PR: %s\n", r.AutoFixPRURL)
		}
	}
	fmt.Fprintf(&b, "\nReport: %s", reportPath)
	return b.String()
}

func isInteractiveStdin() bool {
	info, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return (info.Mode() & os.ModeCharDevice) != 0
}
