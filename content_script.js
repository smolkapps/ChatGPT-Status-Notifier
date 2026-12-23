// Author: Michael Smolkin
// Date: 2023-05-08, Updated: 2025-04-06
// License: MIT

/**
 * Determines which supported AI site is open.
 * @returns {string} - 'chatgpt', 'claude', 'gemini', 'perplexity', or 'unknown'
 */
function getSiteType() {
  const hostname = window.location.hostname;
  if (['chat.openai.com', 'chatgpt.com', 'chat.com'].includes(hostname)) {
    return 'chatgpt';
  } else if (hostname === 'claude.ai') {
    return 'claude';
  } else if (hostname === 'gemini.google.com') {
    return 'gemini';
  } else if (hostname === 'perplexity.ai' || hostname === 'www.perplexity.ai') {
    return 'perplexity';
  }
  return 'unknown';
}

/**
 * Checks if ChatGPT is currently typing
 * @returns {boolean} - True if ChatGPT is typing, false otherwise
 */
function checkChatGPTTyping() {
  // Check using the composer-submit-button ID
  let submitButton = document.getElementById('composer-submit-button');
  
  if (submitButton) {
    const aria = submitButton.getAttribute('aria-label');
    const isStopButton = submitButton.getAttribute('data-testid') === 'stop-button' || 
                         aria === 'Stop streaming' ||
                         aria === 'Stop generating';
    if (isStopButton) {
      return true;
    }
    return false;
  }
  
  // Check icon-only Stop buttons (current chatgpt.com UI uses aria-label="Stop generating" without composer-submit-button ID)
  const stopByAria = document.querySelector('button[aria-label="Stop generating"], button[aria-label="Stop streaming"]');
  if (stopByAria) {
    return true;
  }
  
  // Fallback to old UI buttons
  let oldUIButtons = document.querySelectorAll("button.btn-neutral");
  if (!oldUIButtons || oldUIButtons.length === 0) {
    oldUIButtons = document.querySelectorAll("button");
  }
  if (oldUIButtons && oldUIButtons.length > 0) {
    for (let button of oldUIButtons) {
      if ((button.innerText || button.textContent) === 'Stop generating') {
        return true;
      }
    }
  }
  
  // Additional check for the newest UI version - look for the stop icon square
  const stopIcon = document.querySelector('button[data-testid="stop-button"]');
  if (stopIcon) {
    return true;
  }
  
  // If we couldn't find any indicators, assume not typing
  return false;
}

/**
 * Checks if Claude is currently typing
 * @returns {boolean} - True if Claude is typing, false otherwise
 */
function checkClaudeTyping() {
  // Check for the Stop response button which is present when Claude is typing
  const stopButton = document.querySelector('button[aria-label="Stop response"]');
  if (stopButton) {
    // If the stop button exists, Claude is typing
    return true;
  }
  
  const legacyStopButton = document.querySelector('button[aria-label="Stop"]');
  if (legacyStopButton && legacyStopButton.offsetParent !== null) return true;
  return Boolean(document.querySelector('[data-test-render-type="streaming"]'));
}

/**
 * Checks if Gemini is currently typing
 * @returns {boolean} - True if Gemini is typing, false otherwise
 */
function checkGeminiTyping() {
  // Look for the stop button using its class instead of a brittle exact ARIA string
  const stopButtonByClass = document.querySelector('button.stop');
  if (stopButtonByClass) {
    return true;
  }
  
  // Fallback: look for buttons with an aria-label containing "top" and "esponse" (case-insensitive workaround for "Stop Response")
  const stopButtonByAria = document.querySelector('button[aria-label*="top"][aria-label*="esponse"]');
  if (stopButtonByAria) {
    return true;
  }
  
  return false;
}

/**
 * Check if Perplexity is typing
 * @returns {boolean} - true if generating, false otherwise
 */
function checkPerplexityTyping() {
    // Perplexity shows a stop button when generating
    const stopButton = document.querySelector('button[aria-label="Stop generating"]');
    if (stopButton && stopButton.offsetParent !== null) {
        return true;
    }

    // Check for streaming indicator
    const streamingDiv = document.querySelector('div[class*="streaming"]');
    if (streamingDiv) {
        return true;
    }

    return false;
}

/**
 * Notifies the user whether AI is still generating a response.
 */
let responseTimeCounter = 0;
let timerInterval = null;
let isGeneratingState = false;

function checkAITypingStatus() {
  const siteType = getSiteType();
  let isGenerating = false;
  
  if (siteType === 'chatgpt') {
    isGenerating = checkChatGPTTyping();
  } else if (siteType === 'claude') {
    isGenerating = checkClaudeTyping();
  } else if (siteType === 'gemini') {
    isGenerating = checkGeminiTyping();
  } else if (siteType === 'perplexity') {
    isGenerating = checkPerplexityTyping();
  }
  
  // State transitions for local logging
  if (isGenerating !== isGeneratingState) {
    if (isGenerating && !isGeneratingState) {
      responseTimeCounter = 0;
      if (timerInterval) clearInterval(timerInterval);
      timerInterval = setInterval(() => {
        responseTimeCounter++;
      }, 1000);
    }
    
    if (!isGenerating && isGeneratingState) {
      if (timerInterval) {
        clearInterval(timerInterval);
        timerInterval = null;
        console.log(`${siteType} response time: ${responseTimeCounter} seconds`);
      }
    }
    isGeneratingState = isGenerating;
  }
  
  return { isGenerating, site: siteType };
}

// Event-driven logic: tell background script to start checking us
function handleUserAction() {
  browser.runtime.sendMessage({
    type: "startObserving",
    site: getSiteType()
  });
}

// Start observing when user presses Enter (without Shift) or clicks a button
document.addEventListener('keydown', (e) => {
  if (e.key === 'Enter' && !e.shiftKey) {
    handleUserAction();
  }
});

document.addEventListener('click', (e) => {
  const target = e.target.closest('button, [role="button"], [role="menuitem"]');
  if (target) {
    handleUserAction();
  }
});

// The "(!) " title mark. Sites rename their tabs, so keep the mark on whatever
// the current title is until the background says the tab has been seen.
const TITLE_MARK = "(!) ";
const PAGE_ID = Math.random(); // lets the background tell a reload from a finished response
let titleObserver = null;

function addTitleMark() {
  if (!document.title.startsWith(TITLE_MARK)) {
    document.title = TITLE_MARK + document.title;
  }
}

browser.runtime.onMessage.addListener((message, sender, sendResponse) => {
  if (message.type === "checkStatus") {
    return Promise.resolve({ ...checkAITypingStatus(), pageId: PAGE_ID });
  } else if (message.type === "showTitleExclamation") {
    addTitleMark();
    if (!titleObserver) {
      titleObserver = new MutationObserver(addTitleMark);
      titleObserver.observe(document.head || document.documentElement, { childList: true, subtree: true, characterData: true });
    }
  } else if (message.type === "hideTitleExclamation") {
    if (titleObserver) {
      titleObserver.disconnect();
      titleObserver = null;
    }
    if (document.title.startsWith(TITLE_MARK)) {
      document.title = document.title.substring(TITLE_MARK.length);
    }
  }
});
