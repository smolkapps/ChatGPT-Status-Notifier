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

// When the popup page is loaded, populate the checkbox with the current setting
browser.storage.local.get('playSound').then((result) => {
  document.querySelector('#soundCheckbox').checked = result.playSound;
});

// Save the setting whenever the checkbox is toggled
document.querySelector('#soundCheckbox').addEventListener('change', (event) => {
  browser.storage.local.set({ playSound: event.target.checked });
});

// Perplexity is an optional permission. The legacy Edge manifest requires the
// hosts instead, so the checkbox stays hidden there.
const PERPLEXITY = { origins: ['https://perplexity.ai/*', 'https://www.perplexity.ai/*'] };

if ((browser.runtime.getManifest().optional_permissions || []).includes(PERPLEXITY.origins[0])) {
  const checkbox = document.querySelector('#perplexityCheckbox');
  const showPermission = () => browser.permissions.contains(PERPLEXITY).then((granted) => {
    checkbox.checked = granted;
  });
  document.querySelector('#perplexityRow').hidden = false;
  showPermission();
  checkbox.addEventListener('change', () => {
    // Firefox only allows request() directly inside the user gesture.
    const change = checkbox.checked
      ? browser.permissions.request(PERPLEXITY)
      : browser.permissions.remove(PERPLEXITY);
    change.then(showPermission, showPermission);
  });
}

// Feedback Logic
const btnYes = document.getElementById('btnYes');
const btnNo = document.getElementById('btnNo');
const feedbackPrompt = document.getElementById('feedbackPrompt');
const feedbackButtons = document.getElementById('feedbackButtons');
const linkRate = document.getElementById('linkRate');
const linkEmail = document.getElementById('linkEmail');

btnYes.addEventListener('click', () => {
  feedbackPrompt.textContent = getMessage('popupFeedbackThanksPositive') || 'Glad to hear it.';
  feedbackButtons.classList.add('hidden');
  linkRate.classList.remove('hidden');
});

btnNo.addEventListener('click', () => {
  feedbackPrompt.textContent = getMessage('popupFeedbackThanksNegative') || 'Sorry to hear that.';
  feedbackButtons.classList.add('hidden');
  linkEmail.classList.remove('hidden');
});
