// Regression tests for https://github.com/smolkapps/ChatGPT-Status-Notifier/issues/1
// ("barely visible in dark mode"). They measure what a user can see at the
// 16px size browsers draw toolbar icons, not merely that the files exist.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const zlib = require('node:zlib');

const DARK = [43, 42, 51], LIGHT = [249, 249, 251]; // Firefox dark/light toolbar colours
const TOOLBAR_PX = 16;

function decodePng(file) {
  const png = fs.readFileSync(file);
  const width = png.readUInt32BE(16), height = png.readUInt32BE(20);
  assert.deepEqual([...png.subarray(24, 29)], [8, 6, 0, 0, 0], `${file} must be 8-bit RGBA, non-interlaced`);
  const idat = [];
  for (let at = 8; at < png.length;) {
    const length = png.readUInt32BE(at);
    if (png.toString('latin1', at + 4, at + 8) === 'IDAT') idat.push(png.subarray(at + 8, at + 8 + length));
    at += length + 12;
  }
  const raw = zlib.inflateSync(Buffer.concat(idat)), stride = width * 4, data = Buffer.alloc(stride * height);
  for (let y = 0; y < height; y++) {
    const filter = raw[y * (stride + 1)];
    for (let x = 0; x < stride; x++) {
      const a = x >= 4 ? data[y * stride + x - 4] : 0;
      const b = y ? data[(y - 1) * stride + x] : 0;
      const c = x >= 4 && y ? data[(y - 1) * stride + x - 4] : 0;
      const p = a + b - c, pa = Math.abs(p - a), pb = Math.abs(p - b), pc = Math.abs(p - c);
      const paeth = pa <= pb && pa <= pc ? a : pb <= pc ? b : c;
      data[y * stride + x] = raw[y * (stride + 1) + 1 + x] + [0, a, b, (a + b) >> 1, paeth][filter];
    }
  }
  return { width, height, data };
}

const luminance = rgb => rgb
  .map(v => (v /= 255) <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4)
  .reduce((sum, v, i) => sum + v * [0.2126, 0.7152, 0.0722][i], 0);

/** Share of toolbar pixels that reach 3:1 contrast (WCAG 1.4.11) on `background`. */
function visibleShare(file, background) {
  const { width, height, data } = decodePng(file);
  const base = luminance(background);
  let visible = 0;
  for (let ty = 0; ty < TOOLBAR_PX; ty++) for (let tx = 0; tx < TOOLBAR_PX; tx++) {
    const sum = [0, 0, 0]; let n = 0;
    for (let y = Math.floor(ty * height / TOOLBAR_PX); y < (ty + 1) * height / TOOLBAR_PX; y++) {
      for (let x = Math.floor(tx * width / TOOLBAR_PX); x < (tx + 1) * width / TOOLBAR_PX; x++, n++) {
        const at = (y * width + x) * 4, alpha = data[at + 3] / 255;
        for (let i = 0; i < 3; i++) sum[i] += data[at + i] * alpha + background[i] * (1 - alpha);
      }
    }
    const lum = luminance(sum.map(v => v / n));
    if ((Math.max(lum, base) + 0.05) / (Math.min(lum, base) + 0.05) >= 3) visible++;
  }
  return visible / TOOLBAR_PX ** 2;
}

const assertVisible = (file, background, label) => {
  const share = visibleShare(file, background);
  assert.ok(share >= 0.25, `${file} on ${label}: only ${(share * 100).toFixed(1)}% of the icon is visible`);
};

test('Firefox toolbar icon is clearly visible on dark and light themes', () => {
  const { theme_icons: icons } = JSON.parse(fs.readFileSync('manifest.json', 'utf8')).browser_action;
  assert.ok(icons.some(icon => icon.size === TOOLBAR_PX), 'needs art drawn for the 16px toolbar slot');
  for (const icon of icons) {
    // "light" is the light-coloured icon Firefox uses with light text, i.e. on dark themes.
    assertVisible(icon.light, DARK, 'dark theme');
    assertVisible(icon.dark, LIGHT, 'light theme');
    for (const file of [icon.light, icon.dark]) assert.equal(decodePng(file).width, icon.size, file);
  }
});

test('icons that cannot vary by theme are visible on a dark background', () => {
  // about:addons uses `icons`; Edge has no theme_icons, so its toolbar uses default_icon.
  for (const dir of ['.', 'edge-build']) {
    const manifest = JSON.parse(fs.readFileSync(path.join(dir, 'manifest.json'), 'utf8'));
    const files = { ...manifest.icons, ...manifest.browser_action.default_icon };
    for (const file of new Set(Object.values(files))) {
      assertVisible(path.join(dir, file), DARK, 'dark theme');
      // The glyph itself must still stand out where the tile blends into a light page.
      assert.ok(visibleShare(path.join(dir, file), LIGHT) >= 0.1, `${file} on light theme`);
    }
  }
});
