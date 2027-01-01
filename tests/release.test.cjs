const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { execFileSync, spawnSync } = require('node:child_process');

const root = path.join(__dirname, '..');
const read = file => fs.readFileSync(path.join(root, file), 'utf8');
const releaseNotesTool = path.join(root, 'tools/release-notes.mjs');
const workflow = read('.github/workflows/publish.yml');
const tmpDir = () => fs.mkdtempSync(path.join(os.tmpdir(), 'release-test-'));

// Step blocks of the publish job. Only the text after "steps:" is considered,
// because the trigger section also contains "- main" list items.
const steps = () => {
  const lines = workflow.slice(workflow.indexOf('    steps:')).split('\n');
  const starts = lines.flatMap((line, i) => (/^      - /.test(line) ? [i] : []));
  return starts.map((start, n) => lines.slice(start, n + 1 < starts.length ? starts[n + 1] : lines.length).join('\n'));
};
const stepWith = re => steps().find(step => re.test(step));
const ifOf = step => (step.match(/^ {8}if: (.+)$/m) || [])[1];

// The shell script of a step: either "run: <command>" or a "run: |" block whose
// lines are indented 10 spaces (dedented here).
function runOf(step) {
  const lines = step.split('\n');
  const i = lines.findIndex(line => /^ {8}run: /.test(line));
  if (i < 0) return '';
  const inline = lines[i].match(/^ {8}run: (?!\|)(.+)$/);
  if (inline) return inline[1];
  const body = [];
  for (const line of lines.slice(i + 1)) {
    if (line.trim() !== '' && !/^ {10}/.test(line)) break;
    body.push(line.replace(/^ {10}/, ''));
  }
  return body.join('\n');
}

const git = (args, cwd) => execFileSync('git', args, { cwd, stdio: 'pipe', encoding: 'utf8' });

test('release-notes: current version has notes equal to its CHANGELOG section', () => {
  const out = path.join(tmpDir(), 'amo.json');
  execFileSync(process.execPath, [releaseNotesTool, out], { cwd: os.tmpdir(), stdio: 'pipe' });
  const { version: { release_notes: notes } } = JSON.parse(fs.readFileSync(out, 'utf8'));
  const version = JSON.parse(read('manifest.json')).version;
  // Everything after the heading line, up to the next level-2 heading.
  const expected = read('CHANGELOG.md').split(`## [${version}]`)[1].split('\n').slice(1).join('\n').split('\n## ')[0].trim();
  const plain = text => text.replace(/^### (.+)$/gm, '**$1**');
  assert.deepEqual(Object.keys(notes), ['en-US']);
  assert.ok(notes['en-US'].length > 0);
  assert.equal(notes['en-US'], plain(expected));
  assert.doesNotMatch(notes['en-US'], /^#/m, 'AMO strips Markdown headings');
});

test('release-notes: listing text is sent in every language AMO offers and we translate', () => {
  const out = path.join(tmpDir(), 'amo.json');
  execFileSync(process.execPath, [releaseNotesTool, out], { stdio: 'pipe' });
  const { name, summary, description } = JSON.parse(fs.readFileSync(out, 'utf8'));
  // PROD_LANGUAGES in mozilla/addons-server; AMO rejects any other code.
  const amo = ['cs', 'de', 'dsb', 'el', 'en-CA', 'en-GB', 'en-US', 'es-AR', 'es-CL', 'es-ES', 'es-MX', 'fa', 'fi', 'fr',
    'fur', 'fy-NL', 'he', 'hr', 'hsb', 'hu', 'ia', 'it', 'ja', 'ka', 'kab', 'ko', 'nb-NO', 'nl', 'nn-NO', 'pl', 'pt-BR',
    'pt-PT', 'ro', 'ru', 'sk', 'sl', 'sq', 'sr', 'sv-SE', 'tr', 'uk', 'vi', 'zh-CN', 'zh-TW'];
  // No translation of ours, or English that would only repeat the default.
  const untranslated = ['dsb', 'en-CA', 'en-GB', 'fur', 'fy-NL', 'hsb', 'ia', 'ka', 'kab', 'sq'];
  const expected = amo.filter(code => !untranslated.includes(code));
  assert.deepEqual(Object.keys(summary).sort(), expected);
  assert.deepEqual(Object.keys(description).sort(), expected);
  assert.deepEqual(Object.keys(name).sort(), expected.filter(code => code !== 'en-US'), 'a release must not rename the store page');
  assert.equal(description.de, read('store-listings/de/amo-description.md').trim());
  assert.equal(description['nn-NO'], read('store-listings/nn/amo-description.md').trim());
  assert.notEqual(name['nn-NO'], name['nb-NO'], 'nn-NO must ship authentic Nynorsk, not Bokmål');
  assert.match(read('store-listings/fa/amo-description.md'), /\u200c/);
  assert.doesNotMatch(description.fa, /\u200c/, 'AMO deletes this character, joining Persian words');
  for (const text of Object.values(name)) assert.ok(text.length > 0 && text.length <= 50);
  for (const text of Object.values(summary)) assert.ok(text.length > 0 && text.length <= 250);
});

test('release-notes: a missing or empty section fails and writes nothing', () => {
  const dir = tmpDir();
  fs.mkdirSync(path.join(dir, 'tools'));
  fs.copyFileSync(releaseNotesTool, path.join(dir, 'tools/release-notes.mjs'));
  fs.writeFileSync(path.join(dir, 'manifest.json'), JSON.stringify({ version: '9.9.9' }));
  const out = path.join(dir, 'amo.json');
  const run = () => spawnSync(process.execPath, [path.join(dir, 'tools/release-notes.mjs'), out], { encoding: 'utf8' });

  fs.writeFileSync(path.join(dir, 'CHANGELOG.md'), '# Changelog\n\n## [0.1.2] - 2026-01-01\n\n- old\n');
  let result = run();
  assert.notEqual(result.status, 0);
  assert.match(result.stderr, /no section for 9.9.9/);

  fs.writeFileSync(path.join(dir, 'CHANGELOG.md'), '# Changelog\n\n## [9.9.9] - 2026-12-23\n\n## [0.1.2] - 2026-01-01\n- old\n');
  result = run();
  assert.notEqual(result.status, 0);
  assert.match(result.stderr, /is empty/);
  assert.equal(fs.existsSync(out), false);
});

test('manifests agree on a semver version', () => {
  const version = JSON.parse(read('manifest.json')).version;
  assert.match(version, /^\d+\.\d+\.\d+$/);
  assert.equal(JSON.parse(read('edge-build/manifest.json')).version, version);
});

test('publish triggers on push to main and manual dispatch only; no tag trigger', () => {
  const on = workflow.slice(workflow.indexOf('\non:'), workflow.indexOf('\npermissions:'));
  assert.match(on, /push:\s*\n\s*branches:\s*\n\s*- main\b/);
  assert.match(on, /workflow_dispatch:/);
  assert.doesNotMatch(on, /tags/);
});

test('job is gated to the upstream repository and main, and keeps the runs-on expression', () => {
  assert.match(workflow, /^ {4}if: github\.repository == 'smolkapps\/ChatGPT-Status-Notifier' && github\.ref == 'refs\/heads\/main'$/m);
  const runsOn = "runs-on: ${{ fromJSON(format(github.event_name == 'pull_request' && github.event.pull_request.head.repo.full_name != github.repository && '\"ubuntu-latest\"' || vars.STUDIO_CI_UBUNTU_LATEST || '[\"self-hosted\",\"macOS\",\"ARM64\",\"studio-macos\",\"studio-run-{0}\"]', github.run_id)) }}";
  assert.ok(workflow.includes(runsOn), 'runs-on must match ci.yml exactly');
  assert.ok(read('.github/workflows/ci.yml').includes(runsOn));
});

test('job can push tags and runs one publish at a time without cancelling', () => {
  assert.match(workflow, /^permissions:\n {2}contents: write$/m);
  assert.match(workflow, /^concurrency:\n {2}group: publish\n {2}cancel-in-progress: false$/m);
});

test('no step is continue-on-error, so a rejected upload fails the job', () => {
  assert.doesNotMatch(workflow, /continue-on-error:/);
});

test('tag check runs before any release work and gates every later step on release == true', () => {
  const all = steps();
  assert.match(all[0], /uses: actions\/checkout@v4/);
  assert.match(all[1], /uses: actions\/setup-node@v4/); // the check itself runs node
  assert.match(all[2], /id: version/);
  for (const step of all.slice(3)) {
    assert.equal(ifOf(step), "steps.version.outputs.release == 'true'", step.split('\n')[0]);
  }
});

test('tag check uses ls-remote on origin and prints the skip message', () => {
  const script = runOf(stepWith(/id: version/));
  assert.match(script, /git ls-remote --tags origin "refs\/tags\/v\$VERSION"/);
  assert.match(script, /v\$VERSION already released; nothing to do/);
});

test('tag-check logic: tag missing releases, tag present skips, unreachable origin fails', () => {
  const base = tmpDir();
  const bare = path.join(base, 'origin.git');
  const work = path.join(base, 'work');
  git(['init', '--bare', '-q', bare], base);
  fs.mkdirSync(work);
  git(['init', '-q'], work);
  fs.writeFileSync(path.join(work, 'manifest.json'), JSON.stringify({ version: '0.1.3' }));
  git(['add', 'manifest.json'], work);
  git(['-c', 'user.name=test', '-c', 'user.email=test@example.invalid', 'commit', '-qm', 'init'], work);
  git(['remote', 'add', 'origin', bare], work);
  git(['push', '-q', 'origin', 'HEAD'], work);

  const script = runOf(stepWith(/id: version/));
  const check = (cwd = work) => {
    const output = path.join(base, `github_output_${Math.random().toString(36).slice(2)}`);
    fs.writeFileSync(output, '');
    const result = spawnSync('bash', ['-c', script], {
      cwd, encoding: 'utf8',
      env: { PATH: `${path.dirname(process.execPath)}${path.delimiter}${process.env.PATH}`, GITHUB_OUTPUT: output },
    });
    return { ...result, outputs: fs.readFileSync(output, 'utf8') };
  };

  const missing = check();
  assert.equal(missing.status, 0, missing.stderr);
  assert.match(missing.outputs, /^version=0\.1\.3$/m);
  assert.match(missing.outputs, /^release=true$/m);

  git(['tag', 'v0.1.3'], work);
  git(['push', '-q', 'origin', 'refs/tags/v0.1.3'], work);
  const present = check();
  assert.equal(present.status, 0, present.stderr);
  assert.match(present.stdout, /v0\.1\.3 already released; nothing to do/);
  assert.match(present.outputs, /^release=false$/m);

  git(['remote', 'set-url', 'origin', path.join(base, 'missing.git')], work);
  const unreachable = check();
  assert.notEqual(unreachable.status, 0);
  assert.doesNotMatch(unreachable.outputs, /^release=/m);
});

test('tests run before sign, and lint runs before sign', () => {
  const sign = workflow.indexOf('npx --yes web-ext@9.1.0 sign');
  assert.ok(sign > 0);
  assert.ok(workflow.indexOf('node --test tests/*.test.cjs') < sign);
  assert.ok(workflow.indexOf('npx --yes web-ext@9.1.0 lint') < sign);
});

test('AMO credentials go to web-ext through env, never on a command line', () => {
  const signStep = stepWith(/web-ext@9\.1\.0 sign/);
  assert.match(signStep, /^ {10}WEB_EXT_API_KEY: \$\{\{ secrets\.AMO_JWT_ISSUER \}\}$/m);
  assert.match(signStep, /^ {10}WEB_EXT_API_SECRET: \$\{\{ secrets\.AMO_JWT_SECRET \}\}$/m);
  const script = runOf(signStep);
  assert.doesNotMatch(script, /--api-key|--api-secret|secrets\./);
  for (const step of steps()) {
    assert.doesNotMatch(runOf(step), /\$\{\{/, 'run scripts must not interpolate ${{ }} expressions');
  }
});

test('sign uses listed channel, no approval wait, and the generated release-notes metadata', () => {
  const script = runOf(stepWith(/web-ext@9\.1\.0 sign/));
  assert.match(script, /--channel=listed/);
  assert.match(script, /--approval-timeout=0/);
  assert.match(script, /--amo-metadata="\$RUNNER_TEMP\/amo-metadata\.json"/);
  const notes = stepWith(/tools\/release-notes\.mjs/);
  assert.match(notes, /node tools\/release-notes\.mjs "\$RUNNER_TEMP\/amo-metadata\.json"/);
  assert.ok(workflow.indexOf('tools/release-notes.mjs') < workflow.indexOf('web-ext@9.1.0 sign'));
});

test('tag is pushed only after signing succeeds, and only for the released version', () => {
  const sign = workflow.indexOf('npx --yes web-ext@9.1.0 sign');
  const tag = workflow.indexOf('git tag "v$VERSION"');
  const push = workflow.indexOf('git push origin "refs/tags/v$VERSION"');
  assert.ok(tag > sign && push > tag);
  assert.equal(steps().at(-1).includes('git push origin'), true);
  assert.match(stepWith(/git push origin/), /if: steps\.version\.outputs\.release == 'true'/);
});
