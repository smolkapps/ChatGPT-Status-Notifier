# Worklog

## 2026-10-16 — Studio CI migration

Goal: execute existing CI on the local Studio with explicit hosted rollback.

Changed only runs-on selection to the per-repository STUDIO_CI profile(s), retaining a unique admitted run label. Public fork pull requests retain their original hosted runner label. web-ext lint/syntax/build are portable Node steps; publishing remains manual/tag-only and retains existing AMO side effects. All triggers, job IDs, matrix values, conditions, services, steps and publication gates are preserved.

Validation: parsed before/after workflow comparison permits only runs-on changes; runner variables and default/hosted/fork resolutions checked with a sample run ID. No builds, tests, installs, dispatches, deployments, releases, commits or API writes were performed during preparation. Actual admitted runtime validation remains after central review/application.

Hosted rollback values (JSON quotation marks are required): STUDIO_CI_UBUNTU_LATEST = "ubuntu-latest".

## 2026-11-01 — Related notifier source reconciliation

Goal: preserve completed notifier work in the canonical smolkapps repository without changing release authority.

Compared separate msmolkin/ChatGPT-Status-Notifier main ade880a516bb5d53c9b00f27f1927c117c015fb4 (same Gecko ID, common ancestor 7733187, README canonical link to smolkapps). Its nine unique commits add per-tab background-driven polling, global toolbar aggregation, title completion notices, popup feedback, version 2.0.0 and a no-data declaration. Existing October 18 package receipt and successful manual run 39153174474 bind the exact source blobs and explicitly exclude AMO submission; no earlier functional acceptance is inferred.

Integrated that completed source and preserved the canonical split CI/manual-or-tag publishing workflow. Related automatic main-push signing, old signature debris and stale archives are not imported. Related repository is read-only. PR2 platform work is next; checks and final outcome will be appended before the canonical push.

## 2026-11-01 — PR2 reconciliation and focused verification

Merged the outstanding platform branch 8a3e6d02e02c2cd6359842bc00c41cdca90297a2 against the related completed v2 source. Preserved the current ChatGPT composer selectors, Gemini, Claude, response timing, background per-tab polling, global toolbar aggregation, title notices, popup feedback and dark icons. Added Perplexity bare/www matches, incoming Claude streaming/Stop and legacy ChatGPT fallbacks, and a bounded wait helper. Retained the PR's separate chrome.* Manifest V2 source as a documented legacy Edge package; current Chrome acceptance is not claimed. No Manifest V3 migration or store action.

The PR review already identified cross-tab false completion and badge visibility defects. Production-source fixtures reproduce the remaining completion badge being immediately overwritten and disconnected/closed-tab stale work in the related source. Fixed the shared background boundary: keep completion visible for three seconds before restoring aggregate state, allow one pending check per tab, ignore late removed-tab replies and clear disconnected generating state. No focus filter or notification suppression policy was added. Inspected desktop UI also exposed the inherited feedback link's dark color being overridden by a later CSS rule; corrected only selector specificity in both popup copies.

Validation: 15 production-source Node regression cases pass with zero skips, and the original PR's five independent button examples pass (they copy logic and are not extension acceptance). web-ext 9.1.0 lint/build and all root/Edge JavaScript syntax checks pass. Final Firefox lint reports zero errors/notices/warnings. The package is unsigned and has no test/legacy package/signature/archive payloads; every runtime file and manifest reference is checked against the source. Generated 0.0.5 archives are preserved in PR ancestry, not represented as current artifacts. Prior related October 18 manual package receipt remains separate evidence.

Browser verification uses task-owned Camoufox DOM/API fixtures, no provider requests, personal profile, signed-in chats, outgoing feedback, store navigation or audible playback. Earlier desktop fixtures accepted 1365x900 and exercised four provider flows plus popup/options controls. Final narrow fixtures accepted 390x844 after the dark-link fix and replayed those flows with zero page/console/network errors. A final desktop replay did not reach the expected native inner dimensions within five seconds and is unverified; no further native resizing or relaunch loop was used. The final narrow screenshots were inspected for clipping and link color. Two native addon probes timed out on internal extension/debug URLs, so installed Firefox/Edge/Chrome acceptance is unverified. Earlier fixture initialization/automatic-function invocation and viewport mismatch failures were corrected in the harness; a viewport-resize attempt hit Juggler's known hang and was not repeated. Current fixtures use fresh matching contexts without resizing. Narrow browser evidence does not establish physical mobile compatibility. Full audit evidence is retained outside the public extension source.

Canonical publication workflow is byte-identical to base deaa6ea3997dc34e51c48bb0af045679e688ef8e: normal main pushes run existing CI only; AMO signing/submission remains manual or v* tag and requires separate approval. No signing, dispatch, tag, release, deployment, scheduler, account or service changes were made. No original local checkout for either repository identity was found in the bounded inventory; original review pool refs remain preserved. Final canonical push and remote containment are recorded in the audit receipt.

## 2026-12-18 — Zero-token feedback agent, 4-week verification runner, and live ChatGPT selector fix

Goal: build a daily zero-token feedback watcher (with explicit Quick Response vs. Update App actions) and a 4-week verification/auto-fix runner using cloud sandboxes and real Firefox, synced to canonical `smolkapps/ChatGPT-Status-Notifier`.

Decisions & actions:
- Fast-forwarded local checkout from legacy `msmolkin/ChatGPT-Status-Notifier` (`ade880a`) to canonical `smolkapps/ChatGPT-Status-Notifier` (`0eeb9f3`), setting `origin` to `smolkapps` and marking `legacy-msmolkin` push-disabled.
- Built Go stdlib CLI `tools/agent` (`status-notifier-agent`):
  - `poll`: zero-token daily watcher across Mozilla Add-ons (AMO) API v5 reviews, GitHub Issues/comments (both repos), and optional mbox/JSONL feeds, with deterministic zero-token spam filtering, advisory file locking (`state.lock`), confined zero-tool LLM triage (only when new actionable items appear), and Telegram/signed-webhook notifications.
  - `respond`: Option 1 (Quick Response) enforcing an exact-text preview and explicit `--confirm` / interactive approval gate before posting to GitHub or AMO (HS256 JWT).
  - `update`: Option 2 (Update App) creating an isolated git worktree/branch, running the configured frontier coding agent, enforcing `node --check` + `node --test`, and optionally opening a Draft PR without touching `main` or AMO publishing.
  - `verify`: 28-day cadence-gated (`--if-due --interval-days 28`) verification across local checks, ephemeral Novita Agent Sandbox (`scripts/novita_verify.py` with guaranteed kill + deletion check), real headless Firefox + geckodriver (`moz/addon/install`, popup/options UI smoke, and live DOM streaming probes for ChatGPT, Perplexity, Gemini, Claude with strict `PASS`/`SELECTOR_BROKEN`/`BLOCKED_AUTH`/`BLOCKED_CHALLENGE` classification — never bypassing CAPTCHAs), optional Notte cloud browser check (`solve_captchas=false`), and `SELECTOR_BROKEN`-only worktree auto-fix.
- Added `'tools/**'` to `web-ext-config.mjs` `ignoreFiles` and added `.github/workflows/periodic-verify.yml` (cloud-scheduled 4-week CI verification without AMO publish).
- Live Day-0 discovery & TDD fix: the first live Firefox probe caught a real `chatgpt.com` UI change — OpenAI replaced `#composer-submit-button` / `data-testid="stop-button"` with an icon-only `<button aria-label="Stop generating">` (empty `innerText`). Added failing regression tests in `tests/notification.test.cjs`, updated `content_script.js` and synchronized `edge-build/content_script.js`, and re-verified live.

Validation:
- `node --test tests/*.test.cjs`: 17/17 pass (both `browser` and `chrome` builds + manifest/publish-gate invariants).
- `cd tools/agent && go test -v ./...`: all unit tests pass (AMO noise/JWT, GitHub maintainer filter, mbox parser, confined triage + injection quarantine, notifier HMAC/Telegram, cadence/autofix gating, prompt containment).
- Live `status-notifier-agent verify --runner all --no-notify` (`verify-20261218-074423`): `overall_status=PASS`; local JS syntax & 17/17 unit tests PASS; Novita sandbox (`ikagbbu2urkmrz1036ela`, deletion verified) upload/syntax/17-test/`web-ext lint` (0 errors, 0 notices, 0 warnings)/`web-ext build` PASS; real headless Firefox installed `{47d018dd-59c1-4de0-abca-c010ca272a81}` + popup/options PASS; live `chatgpt.com` PASS (`false->true->false`, +64 chars); live `gemini.google.com` PASS (`false->true->false`, +95 chars); `perplexity.ai` and `claude.ai` honestly classified `BLOCKED_AUTH` unauthenticated.
- Live LaunchAgents (`org.smolkin.status-notifier-feedback` daily, `org.smolkin.status-notifier-verify` daily with 28-day `--if-due` gate) verified via `launchctl kickstart`: both exit 0 with `llm_tokens=0` and zero stderr.
- PII/secret scan across tracked repo files: 0 leaks (all host config, secret references, logs, pending feedback, and reports stay outside git under `~/.config/status-notifier-agent/` and `~/.local/state/status-notifier-agent/`).

Next steps:
- Optionally point `verify.firefox_profile` in `~/.config/status-notifier-agent/config.json` to a dedicated Firefox test profile signed into Claude and Perplexity to cover those two auth-gated sites live as well.
- Push `main` to `origin` (`smolkapps/ChatGPT-Status-Notifier`) and, when ready to ship the live ChatGPT fix to Firefox users, bump `manifest.json` version and tag `v*` to trigger `.github/workflows/publish.yml`.

## 2026-12-23 — Issue #1: dark mode visibility and "didn't work at all"

Goal: determine whether issue #1 still applies, and fix what remains.

Findings, measured in real Firefox 159 with the published 0.1.0 and 0.1.2 packages:
- The report (2025-11-04) was against 0.1.0, which had only a black toolbar icon. 0.1.2 added a white variant and Firefox selects it correctly, but its hairline strokes fade at 16px: 17% of the slot reached 3:1 contrast on a dark toolbar. `about:addons` still showed black on near-black.
- "Didn't work at all" still applies to the published version. 0.1.2 does not recognise ChatGPT's current "Stop generating" button, so it never reacts. With the older markup its "!" badge was not observed, and its event page stopped at 30s. Unreleased 2.0.0 source already fixes detection, badge visibility and long responses.

Changes: `tools/build-icons.sh` generates toolbar icons at 16/32/64px with a solid bubble and heavier knot (46-48% of the slot at 3:1), and puts the general icon on a light tile for places that cannot switch by theme (`about:addons`, Edge). `tests/icons.test.cjs` measures contrast at 16px and failed before the change.

Validation: 19/19 Node tests; web-ext 9.1.0 lint 0 errors/notices/warnings. Built package in headless Firefox: dark, light and system-dark themes plus `about:addons` screenshots inspected; local fixture 5s response shows "…" then "!" for 3s; a 45s response also notified (run before the icon change; scripts unchanged). Live signed-out chatgpt.com: new package showed "…" then "!"; 0.1.2 showed nothing for the same prompt. Not run: Edge/Chrome, physical displays, audible playback, live Claude/Gemini/Perplexity.

Next: push, then publish 2.0.0 through the gated `v*` tag workflow. Users stay on the broken 0.1.2 until then. Close issue #1 after the release.

## 2026-12-23 — 0.1.3 extension changes: alert until seen

Goal: tell the user when a response has finished, including when they are on another tab with sound off.

Changes: the "!" badge and "(!) " title mark stay until the tab is viewed (they still clear after 3s/1s if it is already being watched); persistent background; Claude's open menus no longer count as generating; menu items such as Retry are noticed; a click that starts nothing no longer polls forever; Perplexity is an optional permission with a popup checkbox in the Firefox build; unused permissions, resources, code, `sounds.js` and the popup Options button removed. Version untouched. README, INSTALLATION and CHANGELOG are handled separately.

Validation: 40/40 Node tests (new ones failed first); web-ext 9.1.0 lint 0 errors/notices/warnings; go vet and go test pass; the agent's popup/options smoke passes in real Firefox. Built package in headless Firefox against local copies of the sites: a 45s response in a background tab kept badge and title through a site rename until the tab was selected; two unseen tabs, closing a tab and focusing a second window behaved as intended; the popup checkbox raised Firefox's permission prompt, and Perplexity was detected only while the permission was held. Popup checked in light and dark. Not run: live provider sites, audible playback, Edge/Chrome, an upgrade from the published build.

## 2026-12-23 — 0.1.3 release review and automatic publishing

Version: 0.1.3, continuing from the published 0.1.2. The 2.0.0 number was never released.

Release: `publish.yml` now runs on every push to `main` and submits to AMO when the manifest version has no `v<version>` tag. A rejected upload fails the run. Notes come from `CHANGELOG.md`.

Permissions: a new required host makes Firefox hold an update until each user approves it, so Perplexity is optional. Firefox's own comparison of 0.1.2 and the built 0.1.3 shows nothing added and no prompt.

Independent review found several defects in the release candidate, fixed here with tests: reloading mid-response announced a false completion and missed the real one; a reloaded unseen tab lost its title mark; a tab activated in an unfocused window counted as seen; turning Perplexity on or off had no effect in tabs already open.

Validation: 62/62 Node tests; lint 0 errors/notices/warnings; the review's reproductions replayed on the built package in Firefox 159, all corrected. Live signed-out chatgpt.com with the user on another tab: "…", then "!" and the title mark until the chat was opened. Not run: live Claude, Gemini or Perplexity, audible playback, Edge, windows narrower than 500px.

Known limit: pressing Stop yourself, or switching to another chat mid-response, still alerts.

## 2026-12-23 — First automatic release attempt

`main` was pushed at 2ec6201. The self-hosted runner's disk was saturated and Setup Node.js made no progress for 46 minutes, so both runs were cancelled and `STUDIO_CI_UBUNTU_LATEST` was set to the documented hosted value, `"ubuntu-latest"`. Hosted runners are free for this public repository, and releases no longer wait on local builds. To go back, restore the self-hosted label list recorded in the 2026-10-16 change.

Run 51304734356 passed tests and lint on the hosted runner. AMO then refused the upload with a 403: the account owner must accept the updated Firefox Add-on Distribution Agreement. Nothing was submitted and no tag was created; 0.1.2 is still the public version.

Next: the owner accepts the agreement, the publish workflow runs again, AMO's version list and tag `v0.1.3` are checked, then the product page is deployed.

## 2026-12-25 — Global WebExtension i18n and store listing localization (54 locales)

Goal: wire full WebExtension localization across the Firefox root package, legacy Edge package, and store metadata without altering any third-party AI DOM detection selectors.

Changes:
- Configured `"default_locale": "en"`, `"name": "__MSG_appName__"`, `"description": "__MSG_appDesc__"`, and `"default_title": "__MSG_appName__"` in `manifest.json` and `edge-build/manifest.json`.
- Wired `browser.i18n` / `chrome.i18n` across `background.js` (stateful localized toolbar tooltips for idle, `$SITE$` generating, and unread response ready), `popup.html`/`popup.js`, and `options.html`/`options.js` (including automatic `lang` and `dir="rtl"` hydration, logical CSS properties, tall-script line-height headroom, and emoji-free controls). Left all third-party AI site DOM selectors in `content_script.js` untouched.
- Generated 54 localized WebExtension catalogs under `_locales/<locale>/messages.json` (mirrored to `edge-build/_locales/<locale>/messages.json`) and companion AMO & Chrome Web Store listings under `store-listings/<locale>/` (`name.txt`, `summary.txt`, `cws-description.txt`, `amo-description.md`, locked via `store-listings/policy_revision.json`), covering all supported Chrome Web Store / Firefox AMO locales plus Burmese (`my`).
- Added `tests/test_extension_i18n.py` (wired into `.github/workflows/ci.yml`) enforcing strict JSON validity, `default_locale: "en"`, 100% key and `$PLACEHOLDER$` parity, Chrome Web Store character limits (`len(appName) <= 45`, `len(appDesc) <= 132`), UI-to-store terminology parity, native-script checks, and third-party DOM selector preservation. Added `'store-listings/**'` to `web-ext-config.mjs` `ignoreFiles`.

Validation:
- `python3 tests/test_extension_i18n.py`: 5/5 pass across all 54 locales.
- `node --check` across all 8 root and `edge-build/` JS scripts: pass.
- `node --test tests/*.test.cjs`: 66/66 pass (including new background tooltip and RTL popup i18n unit tests, icon contrast checks, and release workflow checks).
- `cd tools/agent && go vet ./... && go test ./...`: 5/5 test packages pass.
- `npx --yes web-ext@9.1.0 lint --source-dir=. --self-hosted`: 0 errors, 0 notices, 0 warnings; `web-ext build` produces a clean unsigned `.zip` containing `_locales/**`.
- Headless Firefox via `geckodriver`: temporary add-on `{47d018dd-59c1-4de0-abca-c010ca272a81}` installed cleanly; `popup.html` and `options.html` verified interactively across 5 structural canary locales (`en`, `de`, `ja`, `ar` RTL, `my` Burmese tall script) with zero clipping or errors.

## 2026-12-27 — Agreement accepted; Norwegian fix before the 0.1.3 release

The owner accepted the AMO agreement (recorded by AMO at 09:12 UTC). AMO still lists 0.1.2 as the newest upload.

Reviewed the localization commit before releasing it. Firefox's own locale matching (159.0.1) never selects `_locales/no`, because Firefox names Norwegian `nb-NO` and `nn-NO`; Norwegian users would have seen English. Added `nb` and `nn` copies with a test that failed first. `am`, `es_419`, `fil`, `ml` and `sw` are also never selected, because Firefox has no matching interface language; they stay for Chrome and Edge.

Merged `fix/novita-verify-i18n-upload`, which uploads the new files the sandbox verifier needs.

Validation: 6/6 i18n tests, 66/66 Node tests, 1/1 verifier upload test, web-ext lint 0/0/0.

Next: push (this triggers the release), confirm tag `v0.1.3` and AMO's version list, then update the store listing text in every language AMO supports, and the product page, once 0.1.3 is public.

## 2026-12-27 — 0.1.3 submitted; verifier works on its schedule

Release: run 52096964979 submitted 0.1.3 from ca62960 and pushed tag `v0.1.3`. AMO lists it as `unreviewed`; 0.1.2 stays public until Mozilla approves it.

Store listing: the translated listing text existed only in this repo. `tools/release-notes.mjs` now sends it with each release, for the 34 AMO languages we have text for (AMO offers 44). The English store name is not sent, so releases do not rename the page. 0.1.3 was submitted before this change, so its listing needs one manual update after approval. The text describes 0.1.3 and must not go live while 0.1.2 is public.

Scheduled verifier on the Mac: Full Disk Access removed the hang on opening this repository. The next stall was `uv` unpacking into its cache on an overloaded external drive, so the LaunchAgent now sets `UV_CACHE_DIR` to the agent's own state folder. A full run under launchd finished in 65s with overall PASS (live ChatGPT and Gemini pass; Claude and Perplexity need a login). That run also caught `store-listings/` missing from the sandbox upload list; fixed, and the upload test now runs in CI.

Next: after approval, update the listing and the product page to 0.1.3.

## 2026-12-27 — 0.1.3 public, store page translated, website live

AMO approved 0.1.3 within minutes of the upload. The public package's scripts, pages and Norwegian text match tag `v0.1.3`, and it ran correctly in Firefox 159 against a local copy of ChatGPT.

Store page: name, summary and description are live in 34 languages. AMO deletes zero-width non-joiners, which joined Persian words, so the release script now sends spaces instead. It also drops right-to-left marks from the Hebrew text, which does not change the words.

Website: the product page, add-ons index, home page link, `llms.txt` and sitemap describe 0.1.3. Pages checked at 1365px and 390px, light and dark; all assets return 200.

Next: post the owner-approved replies on issue #1 and the two one-star reviews, then close the issue.

## 2026-12-27 — Issue #1 closed; review replies need a signed-in browser

The owner-approved reply is on issue #1 and the issue is closed.

The two one-star AMO reviews still show replies saying 0.1.2 fixed the problem. AMO refuses API keys for review replies (401; its ratings API accepts only a signed-in session), so the owner has to paste the corrected text. AMO emails a reviewer about a new reply but not an edited one.

Next: owner updates the two replies. Translating the product page is with the localization campaign.

## 2026-12-27 — Review replies corrected and store icon replaced

Both one-star AMO reviews now carry the owner-approved replies about 0.1.3, posted from a signed-in Firefox and read back from the public API. The store page still used the old black icon, which nearly disappears in dark mode; it now uses `icons/icon128.png`.

Next: watch reviews and daily users.

## 2027-01-01 — Pass-2 target-language native-speaker audit across UI, Store, and Web

Goal: complete the mandatory Pass-2 100%-target-language Character-0 native-speaker localization check across all three applicable surfaces (UI `_locales/`, Store `store-listings/` + live AMO, and Web `smolkin.org/addons/`) for AI Status Notifier 0.1.3.

Audit method: ran isolated single-language Character-0 native-speaker reviews (zero English preambles, zero multi-language bundles) across all 54 unique non-English locale tracks covering all 55 non-English UI catalogs (`nb` mirrored to `no`), all 54 non-English store listings, and all 34 localized `/addons/` pages, using independent frontier models (`gpt-6.2-sol` for 50 locales; failover to `claude-opus-5-5-high` via `agy-3p` for `uk`, `vi`, `zh_CN`, `zh_TW`, plus Character-0 polish cap-tightening for 33 length-capped items). Prompt catalog sourced from `agent-fleet-config/guides/native-speaker-review-prompts.json` (46 tracks) plus verified Character-0 target-language prompts for the 8 locales absent from that catalog (`am`, `bg`, `et`, `fil`, `lt`, `lv`, `sr`, `sw`).

Changes:
- UI (`_locales/` + byte-identical `edge-build/_locales/`): refined 347 strings across all 55 non-English locales while preserving `$SITE$` placeholders, `appName <= 45`, and `appDesc <= 132`. Promoted Norwegian Nynorsk (`nn`) from a Bokmål alias copy to an independent Nynorsk translation across UI, Store (`store-listings/nn/`, `tools/release-notes.mjs` `'nn-NO': 'nn'`, `store-listings/policy_revision.json`), and live AMO `nn-NO`. Staged on `main` for the next XPI release; `0.1.3` (`v0.1.3`) remains the published signed AMO binary.
- Store (`store-listings/` + live AMO addon `2798018`): updated all 54 non-English store listings (fixing Pass-1 semantic drifts such as hidden-window vs hidden-tab phrasing, unread-completed tab marker conditions, and regional idioms, while maintaining 1:1 exact citations of `popupSoundLabel` and `popupPerplexityLabel` and preserving Persian ZWNJ in repo files while sending spaces to AMO). Patched live AMO across all 34 AMO locales (`name` for 33 non-English locales, `summary` and `description` for all 34) and verified public API read-back.
- Web (`smolkin.org/addons/`): updated 731 localized slots across 131 files in all 34 non-English locale directories (`ChatGPT-Status-Notifier.html`, `ChatGPT-Status-Notifier.json`, `index.html`, `index.json`), localized previously English `aria-label="Breadcrumb"` and `aria-label="Primary"` attributes (updating the CSS selector to `header nav[aria-label]` to preserve styling), verified 1:1 AMO/UI title alignment and Mozilla Firefox UI labels, preserved balanced RTL Bidi isolates (`\u2066`/`\u2068`...`\u2069`) on `ar`/`he`/`fa`, and pushed `ff-only` to `prod/master` and `origin/master`.

Validation:
- `node --check` on all 8 root & `edge-build/` JS files: PASS.
- `node --test tests/*.test.cjs`: 67/67 PASS (including new `nn-NO` independent Nynorsk assertions).
- `python3 tests/test_extension_i18n.py`: 6/6 PASS across all 56 shipped locales and 55 store listing directories.
- `python3 tools/agent/scripts/test_novita_verify.py`: 1/1 PASS.
- `web-ext lint --source-dir=. --self-hosted`: 0 errors, 0 notices, 0 warnings.
- Deterministic HTML/JSON-LD/ARIA/CSS/RTL validator across all 34 localized `/addons/` directories (136 files): 0 issues.
- Live read-back verified for all 34 AMO locales (`GET /api/v5/addons/addon/ai-status-notifier/`) and all 35 `smolkin.org/addons/` URLs (`HTTP 200`).
