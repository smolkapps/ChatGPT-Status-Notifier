function getMessage(key, substitutions) {
  if (browser.i18n && typeof browser.i18n.getMessage === 'function') {
    return browser.i18n.getMessage(key, substitutions) || '';
  }
  return '';
}

function applyLocalization() {
  if (document.documentElement) {
    const uiLang = browser.i18n && typeof browser.i18n.getUILanguage === 'function'
      ? browser.i18n.getUILanguage()
      : '';
    if (uiLang) {
      document.documentElement.lang = uiLang;
    }
    const bidiDir = getMessage('@@bidi_dir') || (/^(ar|fa|he|iw|ur)\b/i.test(uiLang) ? 'rtl' : '');
    if (bidiDir) {
      document.documentElement.dir = bidiDir;
    }
  }
  if (typeof document.querySelectorAll === 'function') {
    for (const el of document.querySelectorAll('[data-i18n]')) {
      const msg = getMessage(el.getAttribute('data-i18n'));
      if (msg) {
        el.textContent = msg;
      }
    }
  }
}

applyLocalization();

// When the options page is loaded, populate the checkbox with the current setting
browser.storage.local.get('playSound').then((result) => {
  document.querySelector('#playSoundCheckbox').checked = result.playSound;
});

// Save the setting whenever the checkbox is toggled
document.querySelector('#playSoundCheckbox').addEventListener('change', (event) => {
  browser.storage.local.set({ playSound: event.target.checked });
});
