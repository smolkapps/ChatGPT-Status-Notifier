// Author: Michael Smolkin
// Date: 2023-05-08, Updated: 2025-04-06
// License: MIT

// Listen for messages from content scripts

/**
 * @param {Object} message
 * @param {Object} sender
 * @param {Function} sendResponse
 * @returns {Promise<void>}
 * 
 * Badge the app icon with "typing…" when AI (ChatGPT or Claude) is generating a response.
 * Also play a sound when the response is ready.
 */
let badgeClearTimeout = null;
let tabStates = {}; // Map of tabId -> { isChecking: boolean, isGenerating: boolean, site: string, hasStarted: boolean, checks: number, intervalId: number }
const unseenTabs = new Set(); // Tabs with a finished response the user has not looked at

const SITE_LABELS = {
    chatgpt: "ChatGPT",
    claude: "Claude",
    gemini: "Gemini",
    perplexity: "Perplexity"
};

function getLocalizedMessage(key, substitutions) {
    if (browser.i18n && typeof browser.i18n.getMessage === "function") {
        return browser.i18n.getMessage(key, substitutions) || "";
    }
    return "";
}

function setActionTitle(title) {
    if (title && browser.browserAction && typeof browser.browserAction.setTitle === "function") {
        browser.browserAction.setTitle({ title });
    }
}

// Evaluates all tracked tabs and updates the extension badge accordingly
function evaluateGlobalState(lastActiveSite) {
    if (unseenTabs.size > 0 || badgeClearTimeout !== null) {
        browser.browserAction.setBadgeText({ text: "!" });
        setActionTitle(getLocalizedMessage("tooltipResponseReady"));
        return;
    }
    let anyGenerating = false;
    let activeSite = lastActiveSite || "unknown";
    
    // Check if any tab is currently generating
    for (const id in tabStates) {
        if (tabStates[id] && tabStates[id].isGenerating) {
            anyGenerating = true;
            activeSite = tabStates[id].site;
            break; 
        }
    }
    
    if (anyGenerating) {
        browser.browserAction.setBadgeText({ text: "…" });
        const badgeColor = activeSite === 'claude' ? "#7F5AF0" : "#00FF00"; // Purple for Claude, Green for ChatGPT
        browser.browserAction.setBadgeBackgroundColor({ color: badgeColor });
        const siteLabel = SITE_LABELS[activeSite] || "AI";
        setActionTitle(getLocalizedMessage("tooltipGenerating", [siteLabel]));
    } else {
        browser.browserAction.setBadgeText({ text: "" });
        setActionTitle(getLocalizedMessage("appName"));
    }
}

function setTitleMark(tabId, visible) {
    const type = visible ? "showTitleExclamation" : "hideTitleExclamation";
    browser.tabs.sendMessage(tabId, { type }).catch((e) => console.log(e));
}

// The user is looking at a tab when it is active in the focused window.
function isViewing(tabId) {
    return browser.tabs.get(tabId)
        .then((tab) => tab.active && browser.windows.get(tab.windowId).then((win) => win.focused))
        .catch(() => false);
}

// Badge "!" and mark the tab title. Both stay until the user views the tab,
// or clear after a moment if they are already looking at it.
function announceCompletion(site, tabId) {
    unseenTabs.add(tabId);
    setTitleMark(tabId, true);
    evaluateGlobalState(site);
    isViewing(tabId).then((viewing) => {
        // Already gone from the set means it was viewed or closed meanwhile.
        if (!viewing || !unseenTabs.delete(tabId)) return;
        if (badgeClearTimeout !== null) clearTimeout(badgeClearTimeout);
        badgeClearTimeout = setTimeout(() => {
            badgeClearTimeout = null;
            evaluateGlobalState(site);
        }, 3000);
        setTimeout(() => setTitleMark(tabId, false), 1000);
        evaluateGlobalState(site);
    });
}

function markSeen(tabId) {
    if (!unseenTabs.delete(tabId)) return;
    setTitleMark(tabId, false);
    evaluateGlobalState();
}

function playNotificationSound(site) {
    console.log(`${site} response ready!`);
    browser.storage.local.get("playSound").then((result) => {
        if (result.playSound) {
            try {
                let audioBase64 = ding;
                var audio = new Audio(audioBase64);
                let playPromise = audio.play();
                
                // Handle the play promise to catch any errors
                if (playPromise !== undefined) {
                    playPromise.then(() => {
                        // Audio is playing
                        console.log("Sound played successfully");
                    }).catch(error => {
                        console.error("Error playing sound:", error);
                    });
                }
            } catch (error) {
                console.error(`Error playing sound: ${error}`);
            }
        }
    }).catch((error) => {
        console.error(`Error: ${error}`);
    });
}

function stopCheckingTab(tabId) {
    const state = tabStates[tabId];
    if (state) {
        state.isChecking = false;
        state.isGenerating = false;
        if (state.intervalId !== null) {
            clearInterval(state.intervalId);
            state.intervalId = null;
        }
    }
}

// A reload or navigation ends the watched page, not the response. Go back to
// waiting for one to start, without announcing anything.
function restartWatch(state) {
    state.isGenerating = false;
    state.hasStarted = false;
    state.checks = 0;
}

function startBackgroundPolling(tabId) {
    const state = tabStates[tabId];
    if (!state || state.intervalId !== null) return;
    
    // Give each tab its own dedicated polling interval instead of a global loop
    // to prevent asynchronous message clashing and dropped state transitions
    state.intervalId = setInterval(() => {
        if (!state.isChecking) {
            stopCheckingTab(tabId);
            return;
        }

        // One pending status request per tab avoids out-of-order completions.
        if (state.inFlight) return;
        state.inFlight = true;
        browser.tabs.sendMessage(tabId, { type: "checkStatus" }).then((response) => {
            if (!state.isChecking || tabStates[tabId] !== state || !response) return;
            
            if (state.pageId !== undefined && state.pageId !== response.pageId) restartWatch(state);
            state.pageId = response.pageId;

            const isGenerating = response.isGenerating;
            const site = response.site || state.site;
            const prevState = state.isGenerating;
            if (isGenerating && !prevState && badgeClearTimeout !== null) {
                clearTimeout(badgeClearTimeout);
                badgeClearTimeout = null;
            }

            state.isGenerating = isGenerating;
            state.site = site;
            state.checks++;
            
            if (isGenerating && !state.hasStarted) {
                state.hasStarted = true;
            }
            
            if (!isGenerating && prevState && state.hasStarted) {
                // Finished generating!
                announceCompletion(site, tabId);
                playNotificationSound(site);
                stopCheckingTab(tabId);
            } else if (!isGenerating && !state.hasStarted && state.checks > 120) {
                // Never started generating after 60 seconds (120 checks). Abort polling to save resources.
                stopCheckingTab(tabId);
            }
            
            evaluateGlobalState(site);
            
        }).catch((err) => {
            // No page is listening: the tab is reloading, or left the site
            if (tabStates[tabId] !== state || !state.isChecking) return;
            if (state.isGenerating) restartWatch(state);
            if (++state.checks > 120) stopCheckingTab(tabId);
            evaluateGlobalState(state.site);
        }).finally(() => {
            state.inFlight = false;
        });
        
    }, 500);
}

browser.runtime.onMessage.addListener((message, sender) => {
    if (message.type === "startObserving" && sender.tab) {
        const tabId = sender.tab.id;
        const site = message.site || "unknown"; 
        // An open tab keeps its content script after Perplexity is turned off
        if (site === "perplexity" && browser.contentScripts && !perplexityScript) return;
        
        // If already polling, reset the check counter
        if (tabStates[tabId]) {
            tabStates[tabId].checks = 0;
            tabStates[tabId].isChecking = true;
            // A finished response must not keep this new check polling forever.
            if (!tabStates[tabId].isGenerating) tabStates[tabId].hasStarted = false;
        } else {
            tabStates[tabId] = { isChecking: true, isGenerating: false, site: site, hasStarted: false, checks: 0, intervalId: null };
        }
        
        startBackgroundPolling(tabId);
    }
});

// Clean up tabs when they are closed so they don't break the state tracker
browser.tabs.onRemoved.addListener((tabId) => {
    if (tabStates[tabId]) {
        stopCheckingTab(tabId);
        delete tabStates[tabId];
    }
    unseenTabs.delete(tabId);
    evaluateGlobalState();
});

// Closing a tab can activate its neighbour in a window nobody is looking at
browser.tabs.onActivated.addListener(({ tabId }) => {
    isViewing(tabId).then((viewing) => { if (viewing) markSeen(tabId); });
});

// A reload replaces the marked title
browser.tabs.onUpdated.addListener((tabId, changeInfo) => {
    if (changeInfo.status === "complete" && unseenTabs.has(tabId)) setTitleMark(tabId, true);
});

browser.windows.onFocusChanged.addListener((windowId) => {
    if (windowId === browser.windows.WINDOW_ID_NONE) return;
    browser.tabs.query({ active: true, windowId }).then((tabs) => {
        if (tabs[0]) markSeen(tabs[0].id);
    });
});

// Perplexity is opt-in (popup checkbox), so its content script is registered at
// run time. The legacy Edge build lists it in the manifest and has no contentScripts.
const PERPLEXITY_ORIGINS = ["https://perplexity.ai/*", "https://www.perplexity.ai/*"];
let perplexityScript = null;

function syncPerplexityScript() {
    browser.permissions.contains({ origins: PERPLEXITY_ORIGINS }).then((granted) => {
        if (granted && !perplexityScript) {
            perplexityScript = browser.contentScripts.register({
                matches: PERPLEXITY_ORIGINS,
                js: [{ file: "content_script.js" }]
            });
        } else if (!granted && perplexityScript) {
            perplexityScript.then((script) => script.unregister());
            perplexityScript = null;
        }
    });
}

// Registration only covers later page loads, so start in open tabs too. A tab that
// already has the script rejects the second copy, which redeclares its constants.
function startInOpenPerplexityTabs() {
    browser.tabs.query({ url: PERPLEXITY_ORIGINS }).then((tabs) => {
        for (const tab of tabs) {
            browser.tabs.executeScript(tab.id, { file: "/content_script.js" }).catch((e) => console.log(e));
        }
    });
}

if (browser.contentScripts) {
    browser.permissions.onAdded.addListener(() => {
        syncPerplexityScript();
        startInOpenPerplexityTabs();
    });
    browser.permissions.onRemoved.addListener(syncPerplexityScript);
    syncPerplexityScript();
}


browser.runtime.onInstalled.addListener(details => {
    if (details.reason === 'install') {
        browser.storage.local.set({ playSound: true });
    }
});

// Sounds
let ding = 'data:audio/wav;base64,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' // https://www.reddit.com/r/shortcuts/comments/9kpqdy/play_the_very_satisfying_app_store_touch_id/ -> https://theinspiringdad.com/wp-content/uploads/2017/11/AppStore-Touch-ID-Authentication-Sound-Play-and-Download-Here.mp3