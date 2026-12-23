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
    feedbackPrompt.innerText = "Awesome!";
    feedbackButtons.classList.add('hidden');
    linkRate.classList.remove('hidden');
});

btnNo.addEventListener('click', () => {
    feedbackPrompt.innerText = "We're sorry to hear that!";
    feedbackButtons.classList.add('hidden');
    linkEmail.classList.remove('hidden');
});
