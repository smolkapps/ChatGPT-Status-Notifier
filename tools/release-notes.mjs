// Writes the AMO metadata for the version in manifest.json: release notes plus
// the store listing text in every language the AMO site offers.
//
// Usage: node tools/release-notes.mjs <output.json>
//
// Takes the CHANGELOG.md section headed "## [<version>] - <date>" and writes
//   {"name":{...},"summary":{...},"description":{...},
//    "version":{"release_notes":{"en-US":"<section body>"}}}
// which web-ext sign sends to AMO via --amo-metadata. AMO keys translated fields
// by locale; en-US is the default. Listing text comes from store-listings/. The
// English name is left out so a release never renames the add-on's store page.
// Exits non-zero when the section is missing or empty, so a release cannot be
// submitted without notes. No dependencies.

import { readFileSync, writeFileSync } from 'node:fs';

// AMO site language -> store-listings/ folder. AMO rejects codes it does not
// offer (PROD_LANGUAGES in mozilla/addons-server), which would fail the release.
const LISTINGS = {
  'en-US': 'en', cs: 'cs', de: 'de', el: 'el', 'es-AR': 'es_419', 'es-CL': 'es_419',
  'es-ES': 'es', 'es-MX': 'es_419', fa: 'fa', fi: 'fi', fr: 'fr', he: 'he', hr: 'hr',
  hu: 'hu', it: 'it', ja: 'ja', ko: 'ko', 'nb-NO': 'no', nl: 'nl', 'nn-NO': 'no',
  pl: 'pl', 'pt-BR': 'pt_BR', 'pt-PT': 'pt_PT', ro: 'ro', ru: 'ru', sk: 'sk', sl: 'sl',
  sr: 'sr', 'sv-SE': 'sv', tr: 'tr', uk: 'uk', vi: 'vi', 'zh-CN': 'zh_CN', 'zh-TW': 'zh_TW',
};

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

// AMO deletes zero-width non-joiners, which would run Persian words together.
const listing = file => Object.fromEntries(Object.entries(LISTINGS).map(([locale, folder]) =>
  [locale, readFileSync(new URL(`store-listings/${folder}/${file}`, root), 'utf8').trim().replaceAll('\u200c', ' ')]));
const { 'en-US': _englishName, ...name } = listing('name.txt');

const metadata = {
  name,
  summary: listing('summary.txt'),
  description: listing('amo-description.md'),
  version: { release_notes: { 'en-US': notes } },
};
writeFileSync(outputPath, `${JSON.stringify(metadata, null, 2)}\n`);
console.log(`release-notes: wrote ${outputPath} for ${version} (${notes.length} characters of notes, ${Object.keys(LISTINGS).length} listing languages)`);
