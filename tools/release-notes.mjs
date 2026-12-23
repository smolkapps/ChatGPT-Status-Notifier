// Writes the AMO version metadata for the version in manifest.json.
//
// Usage: node tools/release-notes.mjs <output.json>
//
// Takes the CHANGELOG.md section headed "## [<version>] - <date>" and writes
//   {"version":{"release_notes":{"en-US":"<section body>"}}}
// which web-ext sign sends to AMO via --amo-metadata. AMO treats release_notes
// as a translated field keyed by locale; en-US is the default locale for it.
// Exits non-zero when the section is missing or empty, so a release cannot be
// submitted without notes. No dependencies.

import { readFileSync, writeFileSync } from 'node:fs';

const root = new URL('../', import.meta.url);
const outputPath = process.argv[2];

function fail(message) {
  console.error(`release-notes: ${message}`);
  process.exit(1);
}

if (!outputPath) {
  console.error('usage: node tools/release-notes.mjs <output.json>');
  process.exit(2);
}

const { version } = JSON.parse(readFileSync(new URL('manifest.json', root), 'utf8'));
if (typeof version !== 'string' || version === '') fail('manifest.json has no version');

const lines = readFileSync(new URL('CHANGELOG.md', root), 'utf8').split('\n');
const heading = `## [${version}]`;
const start = lines.findIndex(line => line.startsWith(heading));
if (start === -1) fail(`CHANGELOG.md has no section for ${version} (expected a line starting with "${heading}")`);

let end = lines.findIndex((line, i) => i > start && line.startsWith('## '));
if (end === -1) end = lines.length;

// AMO renders Markdown here but strips heading tags, so "### Fixed" becomes bold.
const notes = lines.slice(start + 1, end).join('\n').replace(/^### (.+)$/gm, '**$1**').trim();
if (notes === '') fail(`the CHANGELOG.md section for ${version} is empty`);

writeFileSync(outputPath, `${JSON.stringify({ version: { release_notes: { 'en-US': notes } } }, null, 2)}\n`);
console.log(`release-notes: wrote ${outputPath} for ${version} (${notes.length} characters)`);
