const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const { execFileSync } = require('node:child_process');
const flush = () => new Promise(setImmediate);
const normalizeLines = value => value.split('\n').map(line => line.trimEnd()).join('\n').trimEnd();
const source = file => process.env.NOTIFIER_SOURCE_REF
  ? execFileSync('git', ['show', `${process.env.NOTIFIER_SOURCE_REF}:${file}`], { encoding: 'utf8' })
  : fs.readFileSync(file, 'utf8');

function content(file, apiName, hostname) {
  const elements = new Map(), lists = new Map(), events = new Map(), sent = [];
  let listener, title = 'Fixture chat', titleWrites = 0;
  const observers = new Set();
  const document = {
    head: {},
    get title() { return title; },
    set title(value) {
      assert.ok(++titleWrites < 50, 'title observer must not loop');
      title = value;
      for (const notify of [...observers]) notify();
    },
    getElementById: id => elements.get(`#${id}`),
    querySelector: selector => elements.get(selector),
    querySelectorAll: selector => lists.get(selector) || [],
    addEventListener: (name, fn) => events.set(name, fn),
  };
  const context = vm.createContext({
    window: { location: { hostname, href: `https://${hostname}/` } }, document,
    console: { log() {}, warn() {} }, setInterval() { return 1; }, clearInterval() {},
    MutationObserver: class {
      constructor(callback) { this.callback = callback; }
      observe() { observers.add(this.callback); }
      disconnect() { observers.delete(this.callback); }
    },
    [apiName]: { runtime: {
      sendMessage: message => { sent.push(message); return Promise.resolve(); },
      onMessage: { addListener: fn => { listener = fn; } },
    } },
  });
  vm.runInContext(source(file), context);
  return { elements, lists, document, events, sent, observers,
    status: () => vm.runInContext('checkAITypingStatus()', context),
    receive: message => listener(message),
  };
}

function background(file, apiName, sound = true, { granted = false, contentScripts = true } = {}) {
  let receive, remove, install, activate, focus, updated, added, removed, next = 0, sounds = 0;
  // Tabs are being looked at unless a test says otherwise.
  const views = new Map(), focused = new Map(), registered = [], injected = [], openTabs = [];
  const view = id => views.get(id) || { active: true, windowId: 1 };
  const intervals = new Map(), timeouts = new Map(), responses = new Map();
  const badges = [], colors = [], sent = [], writes = [];
  const api = {
    runtime: { onMessage: { addListener: fn => { receive = fn; } }, onInstalled: { addListener: fn => { install = fn; } } },
    windows: {
      WINDOW_ID_NONE: -1,
      onFocusChanged: { addListener: fn => { focus = fn; } },
      get: async id => ({ id, focused: focused.get(id) ?? true }),
    },
    permissions: {
      contains: async () => granted,
      onAdded: { addListener: fn => { added = fn; } },
      onRemoved: { addListener: fn => { removed = fn; } },
    },
    tabs: {
      onRemoved: { addListener: fn => { remove = fn; } },
      onActivated: { addListener: fn => { activate = fn; } },
      onUpdated: { addListener: fn => { updated = fn; } },
      executeScript: async (id, { file }) => { injected.push([id, file]); },
      get: async id => ({ id, ...view(id) }),
      query: async ({ windowId, url }) => url ? openTabs : [...views].filter(([, tab]) => tab.active && tab.windowId === windowId).map(([id, tab]) => ({ id, ...tab })),
      sendMessage: (id, message) => {
        sent.push({ id, message });
        if (message.type !== 'checkStatus') return Promise.resolve();
        const response = responses.get(id);
        return typeof response === 'function' ? response() : Promise.resolve({ isGenerating: Boolean(response), site: id === 2 ? 'claude' : 'chatgpt' });
      },
    },
    storage: { local: { get: async () => ({ playSound: sound }), set: value => writes.push(value) } },
    browserAction: { setBadgeText: value => badges.push(value.text), setBadgeBackgroundColor: value => colors.push(value.color) },
  };
  if (contentScripts) {
    api.contentScripts = { register: async options => {
      const script = { options, active: true, unregister: async () => { script.active = false; } };
      registered.push(script);
      return script;
    } };
  }
  vm.runInNewContext(source(file), {
    [apiName]: api, console: { log() {}, error() {} },
    setInterval: fn => { intervals.set(++next, fn); return next; }, clearInterval: id => intervals.delete(id),
    setTimeout: (fn, ms) => { timeouts.set(++next, { fn, ms }); return next; }, clearTimeout: id => timeouts.delete(id),
    Audio: function () { this.play = async () => { sounds++; }; },
  });
  return { badges, colors, sent, writes, intervals, timeouts, responses, registered, injected, openTabs,
    update(id, status) { updated(id, { status }); },
    observe(id, site) { receive({ type: 'startObserving', site }, { tab: { id } }); },
    tab(id, active, windowId = 1) { views.set(id, { active, windowId }); },
    blur(windowId) { focused.set(windowId, false); },
    async activate(id) { views.set(id, { ...view(id), active: true }); activate({ tabId: id, windowId: view(id).windowId }); await flush(); },
    async focus(windowId) { if (windowId !== -1) focused.set(windowId, true); focus(windowId); await flush(); },
    async grant(value) { granted = value; (value ? added : removed)({}); await flush(); },
    async finish(id) { this.start(id); responses.set(id, true); await this.tick(); responses.set(id, false); await this.tick(); },
    titles: id => sent.filter(value => value.id === id && value.message.type.endsWith('TitleExclamation')).map(value => value.message.type),
    start(id) { receive({ type: 'startObserving', site: id === 2 ? 'claude' : 'chatgpt' }, { tab: { id } }); },
    remove(id) { remove(id); }, install(reason) { install({ reason }); }, sounds: () => sounds,
    async tick() { for (const fn of [...intervals.values()]) fn(); await flush(); },
    expire(ms) { for (const [id, item] of [...timeouts]) if (item.ms === ms) { timeouts.delete(id); item.fn(); } },
  };
}

for (const [prefix, api] of [['', 'browser'], ['edge-build/', 'chrome']]) {
  test(`${api}: current ChatGPT and Gemini selectors survive the older platform merge`, () => {
    const gpt = content(`${prefix}content_script.js`, api, 'chatgpt.com');
    gpt.elements.set('#composer-submit-button', { getAttribute: key => key === 'data-testid' ? 'stop-button' : null });
    assert.equal(gpt.status().isGenerating, true);
    gpt.elements.clear(); assert.equal(gpt.status().isGenerating, false);
    const gemini = content(`${prefix}content_script.js`, api, 'gemini.google.com');
    gemini.elements.set('button.stop', {}); assert.equal(gemini.status().isGenerating, true);
  });

  test(`${api}: ChatGPT icon-only aria-label Stop generating button is detected`, () => {
    const gpt = content(`${prefix}content_script.js`, api, 'chatgpt.com');
    gpt.elements.set('button[aria-label="Stop generating"], button[aria-label="Stop streaming"]', {});
    assert.equal(gpt.status().isGenerating, true);
    gpt.elements.clear();
    gpt.elements.set('#composer-submit-button', { getAttribute: key => key === 'aria-label' ? 'Stop generating' : null });
    assert.equal(gpt.status().isGenerating, true);
    gpt.elements.clear();
    assert.equal(gpt.status().isGenerating, false);
  });

  test(`${api}: incoming fallback selectors and both Perplexity hosts are retained`, () => {
    const gpt = content(`${prefix}content_script.js`, api, 'chat.openai.com');
    gpt.lists.set('button', [{ textContent: 'Stop generating' }]); assert.equal(gpt.status().isGenerating, true);
    const claude = content(`${prefix}content_script.js`, api, 'claude.ai');
    claude.elements.set('[data-test-render-type="streaming"]', {}); assert.equal(claude.status().isGenerating, true);
    for (const host of ['perplexity.ai', 'www.perplexity.ai']) {
      const page = content(`${prefix}content_script.js`, api, host);
      page.elements.set('button[aria-label="Stop generating"]', { offsetParent: {} });
      assert.equal(page.status().isGenerating, true); assert.equal(page.status().site, 'perplexity');
      page.elements.clear(); assert.equal(page.status().isGenerating, false);
    }
  });

  test(`${api}: user action starts background checks and title notification restores the title`, async () => {
    const page = content(`${prefix}content_script.js`, api, 'claude.ai');
    page.events.get('keydown')({ key: 'Enter', shiftKey: true }); assert.equal(page.sent.length, 0);
    page.events.get('keydown')({ key: 'Enter', shiftKey: false }); assert.equal(page.sent[0].type, 'startObserving');
    assert.equal(page.sent[0].site, 'claude');
    page.receive({ type: 'showTitleExclamation' }); page.receive({ type: 'showTitleExclamation' });
    assert.equal(page.document.title, '(!) Fixture chat');
    page.receive({ type: 'hideTitleExclamation' }); assert.equal(page.document.title, 'Fixture chat');
    assert.equal((await page.receive({ type: 'checkStatus' })).site, 'claude');
  });

  test(`${api}: idle tabs cannot finish another tab; completion stays visible for three seconds`, async () => {
    const bg = background(`${prefix}background.js`, api);
    bg.start(1); bg.start(2); bg.responses.set(1, true); bg.responses.set(2, false); await bg.tick();
    assert.equal(bg.badges.at(-1), '…'); assert.equal(bg.sounds(), 0);
    bg.responses.set(1, false); await bg.tick(); await bg.tick();
    assert.equal(bg.badges.at(-1), '!', 'idle polling must not immediately erase completion');
    assert.equal(bg.sounds(), 1); assert.ok([...bg.timeouts.values()].some(value => value.ms === 3000));
    assert.ok(bg.sent.some(value => value.id === 1 && value.message.type === 'showTitleExclamation'));
    bg.expire(1000); assert.ok(bg.sent.some(value => value.message.type === 'hideTitleExclamation'));
    bg.expire(3000); assert.equal(bg.badges.at(-1), '');
  });

  test(`${api}: another background response remains visible after completion clears`, async () => {
    const bg = background(`${prefix}background.js`, api);
    bg.start(1); bg.start(2); bg.responses.set(1, true); bg.responses.set(2, true); await bg.tick();
    bg.responses.set(1, false); await bg.tick(); assert.equal(bg.badges.at(-1), '!');
    bg.expire(3000); assert.equal(bg.badges.at(-1), '…'); assert.equal(bg.colors.at(-1), '#7F5AF0');
    bg.responses.set(2, false); await bg.tick(); assert.equal(bg.sounds(), 2);
  });

  test(`${api}: closed or disconnected tabs release polling without late completion alerts`, async () => {
    const bg = background(`${prefix}background.js`, api);
    bg.start(1); bg.responses.set(1, true); await bg.tick();
    let resolve;
    bg.responses.set(1, () => new Promise(done => { resolve = done; })); await bg.tick();
    const before = bg.sent.length; await bg.tick(); assert.equal(bg.sent.length, before, 'one in-flight request per tab');
    bg.remove(1); resolve({ isGenerating: false, site: 'chatgpt' }); await flush();
    assert.equal(bg.sounds(), 0); assert.equal(bg.intervals.size, 0); assert.equal(bg.badges.at(-1), '');
    bg.start(2); bg.responses.set(2, true); await bg.tick();
    bg.responses.set(2, () => Promise.reject(new Error('fixture navigation'))); await bg.tick();
    assert.equal(bg.badges.at(-1), ''); assert.equal(bg.sounds(), 0);
    for (let i = 0; i < 121; i++) await bg.tick();
    assert.equal(bg.intervals.size, 0, 'a page that never comes back is not polled forever');
  });

  test(`${api}: reloading mid-response is not a completion, and the resumed response still alerts`, async () => {
    const page = (pageId, isGenerating) => () => Promise.resolve({ pageId, isGenerating, site: 'chatgpt' });
    // The reload may be caught mid-load (no receiver) or fall between two checks.
    for (const gap of [true, false]) {
      const bg = background(`${prefix}background.js`, api);
      bg.start(1); bg.responses.set(1, page('old', true)); await bg.tick();
      if (gap) { bg.responses.set(1, () => Promise.reject(new Error('no receiver'))); await bg.tick(); }
      bg.responses.set(1, page('new', false)); await bg.tick();
      assert.equal(bg.sounds(), 0); assert.equal(bg.badges.at(-1), '');
      bg.responses.set(1, page('new', true)); await bg.tick(); assert.equal(bg.badges.at(-1), '…');
      bg.responses.set(1, page('new', false)); await bg.tick();
      assert.equal(bg.sounds(), 1); assert.equal(bg.badges.at(-1), '!');
    }
  });

  test(`${api}: muted completion and extension update preserve saved sound choice`, async () => {
    const bg = background(`${prefix}background.js`, api, false);
    bg.start(1); bg.responses.set(1, true); await bg.tick(); bg.responses.set(1, false); await bg.tick();
    assert.equal(bg.sounds(), 0); bg.install('update'); assert.equal(bg.writes.length, 0);
    bg.install('install'); assert.equal(bg.writes[0].playSound, true);
  });
}

function popup(file, apiName, { optional = ['https://perplexity.ai/*', 'https://www.perplexity.ai/*'], granted = false, accept = true } = {}) {
  const nodes = new Map(), requests = [];
  const node = () => {
    const listeners = {};
    return { checked: false, hidden: true, classList: { add() {}, remove() {} },
      addEventListener: (name, fn) => { listeners[name] = fn; }, fire: (name, event) => listeners[name](event) };
  };
  const document = {
    getElementById: id => { if (!nodes.has(id)) nodes.set(id, node()); return nodes.get(id); },
    querySelector: selector => document.getElementById(selector.slice(1)),
  };
  const api = {
    runtime: { getManifest: () => ({ optional_permissions: optional }) },
    storage: { local: { get: async () => ({ playSound: true }), set() {} } },
    permissions: {
      contains: async () => granted,
      request: async value => { requests.push(['request', value.origins]); granted = accept; return accept; },
      remove: async value => { requests.push(['remove', value.origins]); granted = false; return true; },
    },
  };
  vm.runInNewContext(source(file), { [apiName]: api, document, console: { log() {}, error() {} } });
  return { requests, row: () => document.getElementById('perplexityRow'), box: () => document.getElementById('perplexityCheckbox') };
}

for (const [prefix, api] of [['', 'browser'], ['edge-build/', 'chrome']]) {
  test(`${api}: a response finishing in a background tab stays announced until viewed`, async () => {
    const bg = background(`${prefix}background.js`, api);
    bg.tab(1, false); await bg.finish(1);
    bg.expire(1000); bg.expire(3000); await flush();
    assert.equal(bg.badges.at(-1), '!');
    assert.deepEqual(bg.titles(1), ['showTitleExclamation']);
    assert.equal(bg.sounds(), 1);
    await bg.activate(1);
    assert.equal(bg.badges.at(-1), '');
    assert.deepEqual(bg.titles(1), ['showTitleExclamation', 'hideTitleExclamation']);
    assert.equal(bg.sounds(), 1);
  });

  test(`${api}: an active tab in an unfocused window is unseen until that window is focused`, async () => {
    const bg = background(`${prefix}background.js`, api);
    bg.tab(1, true, 7); bg.blur(7); await bg.finish(1);
    bg.expire(1000); bg.expire(3000); assert.equal(bg.badges.at(-1), '!');
    await bg.focus(-1); assert.equal(bg.badges.at(-1), '!');
    await bg.focus(7); assert.equal(bg.badges.at(-1), '');
    assert.equal(bg.titles(1).at(-1), 'hideTitleExclamation');
  });

  test(`${api}: a tab activated in an unfocused window has not been seen`, async () => {
    const bg = background(`${prefix}background.js`, api);
    bg.tab(1, false, 7); bg.blur(7); await bg.finish(1);
    await bg.activate(1); assert.equal(bg.badges.at(-1), '!');
    await bg.focus(7); assert.equal(bg.badges.at(-1), '');
  });

  test(`${api}: a reloaded unseen tab gets its title mark back; a seen one does not`, async () => {
    const bg = background(`${prefix}background.js`, api);
    bg.tab(1, false); await bg.finish(1);
    bg.update(1, 'loading'); assert.equal(bg.titles(1).length, 1);
    bg.update(1, 'complete'); assert.deepEqual(bg.titles(1), ['showTitleExclamation', 'showTitleExclamation']);
    await bg.activate(1); const before = bg.titles(1).length;
    bg.update(1, 'complete'); assert.equal(bg.titles(1).length, before);
  });

  test(`${api}: each page load reports its own id`, async () => {
    const id = async page => (await page.receive({ type: 'checkStatus' })).pageId;
    const page = content(`${prefix}content_script.js`, api, 'chatgpt.com');
    assert.equal(await id(page), await id(page));
    assert.notEqual(await id(page), await id(content(`${prefix}content_script.js`, api, 'chatgpt.com')));
  });

  test(`${api}: viewing or closing one unseen tab leaves the others announced`, async () => {
    const bg = background(`${prefix}background.js`, api);
    bg.tab(1, false); bg.tab(2, false); bg.tab(3, false);
    await bg.finish(1); await bg.finish(2); await bg.finish(3);
    await bg.activate(1); assert.equal(bg.badges.at(-1), '!');
    bg.remove(2); assert.equal(bg.badges.at(-1), '!');
    bg.remove(3); assert.equal(bg.badges.at(-1), '');
  });

  test(`${api}: an unseen response outranks generating, which returns once viewed`, async () => {
    const bg = background(`${prefix}background.js`, api);
    bg.tab(1, false); await bg.finish(1);
    bg.start(2); bg.responses.set(2, true); await bg.tick();
    assert.equal(bg.badges.at(-1), '!');
    await bg.activate(1); assert.equal(bg.badges.at(-1), '…');
  });

  test(`${api}: a click that starts nothing after a completed response stops polling`, async () => {
    const bg = background(`${prefix}background.js`, api);
    await bg.finish(1);
    bg.start(1); for (let i = 0; i < 121; i++) await bg.tick();
    assert.equal(bg.intervals.size, 0);
  });

  test(`${api}: a click while generating does not lose the completion`, async () => {
    const bg = background(`${prefix}background.js`, api);
    bg.start(1); bg.responses.set(1, true); await bg.tick();
    bg.start(1); bg.responses.set(1, false); await bg.tick();
    assert.equal(bg.sounds(), 1);
  });

  test(`${api}: the title prefix survives a site rename and restores the new title`, () => {
    const page = content(`${prefix}content_script.js`, api, 'chatgpt.com');
    page.receive({ type: 'showTitleExclamation' });
    page.document.title = 'Named by the site';
    assert.equal(page.document.title, '(!) Named by the site');
    page.receive({ type: 'showTitleExclamation' });
    assert.equal(page.observers.size, 1);
    page.receive({ type: 'hideTitleExclamation' });
    assert.equal(page.document.title, 'Named by the site');
    assert.equal(page.observers.size, 0);
  });

  test(`${api}: an open menu or dialog on Claude is not a response`, () => {
    const claude = content(`${prefix}content_script.js`, api, 'claude.ai');
    claude.elements.set('div[data-state="open"]', {});
    assert.equal(claude.status().isGenerating, false);
  });

  test(`${api}: choosing a menu item such as Retry starts observing`, () => {
    const page = content(`${prefix}content_script.js`, api, 'claude.ai');
    page.events.get('click')({ target: { closest: selector => selector.includes('[role="menuitem"]') ? {} : null } });
    assert.equal(page.sent[0]?.type, 'startObserving');
  });
}

test('Perplexity content script registration follows the optional permission', async () => {
  const bg = background('background.js', 'browser');
  await flush(); assert.equal(bg.registered.length, 0);
  await bg.grant(true); await bg.grant(true);
  assert.equal(bg.registered.length, 1);
  assert.deepEqual([...bg.registered[0].options.matches], ['https://perplexity.ai/*', 'https://www.perplexity.ai/*']);
  assert.equal(bg.registered[0].options.js[0].file, 'content_script.js');
  await bg.grant(false); assert.equal(bg.registered[0].active, false);
  await bg.grant(true); assert.equal(bg.registered.length, 2);

  // Turning it on also covers tabs that are already open; turning it off silences them.
  const live = background('background.js', 'browser');
  live.openTabs.push({ id: 4 }); await flush();
  live.observe(4, 'perplexity'); assert.equal(live.intervals.size, 0);
  await live.grant(true); assert.deepEqual(live.injected, [[4, '/content_script.js']]);
  live.observe(4, 'perplexity'); assert.equal(live.intervals.size, 1);
  live.observe(5, 'chatgpt'); assert.equal(live.intervals.size, 2);

  const restarted = background('background.js', 'browser', true, { granted: true });
  await flush(); assert.equal(restarted.registered.length, 1);
  assert.doesNotThrow(() => background('edge-build/background.js', 'chrome', true, { granted: true, contentScripts: false }));
});

test('popup Perplexity checkbox reflects and changes the real permission', async () => {
  const on = popup('popup.js', 'browser', { granted: true });
  await flush(); assert.equal(on.row().hidden, false); assert.equal(on.box().checked, true);
  on.box().checked = false; on.box().fire('change', { target: on.box() });
  assert.equal(on.requests[0][0], 'remove'); await flush(); assert.equal(on.box().checked, false);

  const declined = popup('popup.js', 'browser', { accept: false });
  await flush(); declined.box().checked = true; declined.box().fire('change', { target: declined.box() });
  assert.equal(declined.requests[0]?.[0], 'request', 'request must happen inside the user gesture');
  assert.deepEqual([...declined.requests[0][1]], ['https://perplexity.ai/*', 'https://www.perplexity.ai/*']);
  await flush(); assert.equal(declined.box().checked, false);

  const legacy = popup('edge-build/popup.js', 'chrome', { optional: [] });
  await flush(); assert.equal(legacy.row().hidden, true);
});

test('the Firefox build requires nothing beyond the 0.1.2 permissions', () => {
  const manifest = JSON.parse(source('manifest.json'));
  const hosts = ['chat.openai.com', 'chatgpt.com', 'chat.com', 'claude.ai', 'gemini.google.com'].map(host => `https://${host}/*`);
  assert.deepEqual([...manifest.permissions].sort(), ['storage', ...hosts].sort());
  assert.deepEqual([...manifest.content_scripts[0].matches].sort(), [...hosts].sort());
  assert.deepEqual(manifest.optional_permissions, ['https://perplexity.ai/*', 'https://www.perplexity.ai/*']);
  for (const prefix of ['', 'edge-build/']) {
    assert.equal(JSON.parse(source(`${prefix}manifest.json`)).background.persistent, true);
  }
});

test('both manifests retain supported sites; publish workflow is wired to main', () => {
  for (const prefix of ['', 'edge-build/']) {
    const manifest = JSON.parse(source(`${prefix}manifest.json`));
    const optIn = prefix ? ['perplexity.ai', 'www.perplexity.ai'] : [];
    for (const host of ['chatgpt.com', 'chat.openai.com', 'chat.com', 'claude.ai', 'gemini.google.com', ...optIn]) {
      assert.ok(manifest.content_scripts[0].matches.includes(`https://${host}/*`));
    }
    assert.ok(manifest.options_ui.page);
  }
  for (const file of ['background.js', 'content_script.js', 'popup.js', 'options.js']) {
    assert.equal(normalizeLines(source(`edge-build/${file}`)), normalizeLines(source(file).replaceAll('browser.', 'chrome.')), file);
  }
  const workflow = source('.github/workflows/publish.yml');
  assert.match(workflow, /workflow_dispatch:/); assert.match(workflow, /push:\s*\n\s*branches:\s*\n\s*- main/);
  assert.doesNotMatch(workflow, /tags:\s*\n\s*- 'v\*'/);
});

for (const [prefix, api] of [['', 'browser'], ['edge-build/', 'chrome']]) {
  test(`${api}: background updates localized toolbar tooltip across generating, ready, and idle states`, async () => {
    const titles = [];
    const catalog = {
      appName: () => 'Notificador IA',
      tooltipGenerating: ([site]) => `${site} está respondiendo…`,
      tooltipResponseReady: () => 'Notificador IA — Respuesta lista',
    };
    let receive;
    const intervals = new Map(), responses = new Map();
    let next = 0;
    const mockApi = {
      i18n: { getMessage: (key, subs) => (catalog[key] ? catalog[key](subs || []) : '') },
      runtime: { onMessage: { addListener: fn => { receive = fn; } }, onInstalled: { addListener() {} } },
      windows: { WINDOW_ID_NONE: -1, onFocusChanged: { addListener() {} }, get: async id => ({ id, focused: false }) },
      permissions: { contains: async () => false, onAdded: { addListener() {} }, onRemoved: { addListener() {} } },
      tabs: {
        onRemoved: { addListener() {} },
        onActivated: { addListener() {} },
        onUpdated: { addListener() {} },
        get: async id => ({ id, active: false, windowId: 1 }),
        query: async () => [],
        sendMessage: id => Promise.resolve({ isGenerating: Boolean(responses.get(id)), site: 'chatgpt' }),
      },
      storage: { local: { get: async () => ({ playSound: false }), set() {} } },
      browserAction: {
        setBadgeText() {},
        setBadgeBackgroundColor() {},
        setTitle: ({ title }) => titles.push(title),
      },
    };
    vm.runInNewContext(source(`${prefix}background.js`), {
      [api]: mockApi,
      console: { log() {}, error() {} },
      setInterval: fn => { intervals.set(++next, fn); return next; },
      clearInterval: id => intervals.delete(id),
      setTimeout: () => ++next,
      clearTimeout() {},
    });
    receive({ type: 'startObserving', site: 'chatgpt' }, { tab: { id: 1 } });
    responses.set(1, true);
    for (const fn of [...intervals.values()]) fn();
    await flush();
    assert.equal(titles.at(-1), 'ChatGPT está respondiendo…');
    responses.set(1, false);
    for (const fn of [...intervals.values()]) fn();
    await flush();
    assert.equal(titles.at(-1), 'Notificador IA — Respuesta lista');
  });

  test(`${api}: popup hydrates RTL direction, data-i18n labels, and feedback responses`, () => {
    const nodes = new Map();
    const makeNode = (i18nKey = '') => {
      const listeners = {};
      return {
        checked: false,
        hidden: true,
        textContent: '',
        classList: { add() {}, remove() {} },
        getAttribute: name => (name === 'data-i18n' ? i18nKey : null),
        addEventListener: (name, fn) => { listeners[name] = fn; },
        fire: name => listeners[name](),
      };
    };
    const soundSpan = makeNode('popupSoundLabel');
    nodes.set('feedbackPrompt', makeNode('popupFeedbackPrompt'));
    nodes.set('btnYes', makeNode('popupFeedbackYes'));
    nodes.set('btnNo', makeNode('popupFeedbackNo'));
    const docEl = { lang: 'en', dir: 'ltr' };
    const document = {
      documentElement: docEl,
      getElementById: id => { if (!nodes.has(id)) nodes.set(id, makeNode()); return nodes.get(id); },
      querySelector: selector => document.getElementById(selector.slice(1)),
      querySelectorAll: () => [soundSpan, nodes.get('feedbackPrompt'), nodes.get('btnYes'), nodes.get('btnNo')],
    };
    const messages = {
      '@@bidi_dir': 'rtl',
      popupSoundLabel: 'صوت التنبيه',
      popupFeedbackPrompt: 'هل تعجبك الإضافة؟',
      popupFeedbackYes: 'نعم',
      popupFeedbackNo: 'لا',
      popupFeedbackThanksPositive: 'يسعدنا سماع ذلك.',
      popupFeedbackThanksNegative: 'نأسف لسماع ذلك.',
    };
    const mockApi = {
      i18n: {
        getUILanguage: () => 'ar',
        getMessage: key => messages[key] || '',
      },
      runtime: { getManifest: () => ({ optional_permissions: [] }) },
      storage: { local: { get: async () => ({ playSound: true }), set() {} } },
      permissions: { contains: async () => false, request: async () => false, remove: async () => true },
    };
    vm.runInNewContext(source(`${prefix}popup.js`), { [api]: mockApi, document, console: { log() {}, error() {} } });
    assert.equal(docEl.lang, 'ar');
    assert.equal(docEl.dir, 'rtl');
    assert.equal(soundSpan.textContent, 'صوت التنبيه');
    assert.equal(nodes.get('feedbackPrompt').textContent, 'هل تعجبك الإضافة؟');
    nodes.get('btnYes').fire('click');
    assert.equal(nodes.get('feedbackPrompt').textContent, 'يسعدنا سماع ذلك.');
    nodes.get('btnNo').fire('click');
    assert.equal(nodes.get('feedbackPrompt').textContent, 'نأسف لسماع ذلك.');
  });
}
