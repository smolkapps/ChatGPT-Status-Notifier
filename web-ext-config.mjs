// Shared web-ext configuration used by both the CI (lint + build) job and the
// publish job. Keeping the ignore list in one place guarantees the
// artifact that CI lints/builds is identical to the one that gets signed.
export default {
  // Files that are NOT part of the shipped Firefox add-on. These are repo
  // scaffolding (docs, build helpers, Chrome-port notes, screenshots), stale
  // signature debris, and source-only vector art.
  ignoreFiles: [
    'META-INF/**',        // leftover signature dir from a previously-signed .xpi
    'porting_to_chrome/**',
    'edge-build/**',       // separate legacy Edge source package
    'store-listings/**',   // store listing copy for AMO and Chrome Web Store
    'tests/**',            // source regression tests
    'tools/**',            // local/scheduled feedback & verification agent
    'test-*.js',
    'images/**',          // README screenshots, not add-on assets
    'build',              // interactive bash build helper
    'addon_v*.zip',       // local build outputs
    'web-ext-config.mjs', // this config
    '*.md',               // README / CHANGELOG
    '.github/**',
    'icons/*.svg',        // design sources; only the rasterized PNGs ship
    'icons/source_glyph.png', // input to tools/build-icons.sh
  ],
  build: {
    overwriteDest: true,
  },
};
