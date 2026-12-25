# AI Chat Status Notifier

This repository hosts the code for the Firefox Addon, "AI Chat Status Notifier". The addon notifies users when ChatGPT, Claude, Gemini, or Perplexity has finished typing in the chat. It is ideal for those who use AI chat interfaces regularly and want real-time updates on the typing status constraint-free.

🌐 **[Visit the Marketing Page](https://www.smolkin.org/addons/ChatGPT-Status-Notifier.html)**

![Addon Screenshot while GPT is typing](<images/screenshot typing.png>)
![Addon Screenshot when GPT isn't typing](<images/screenshot idle.png>)

## Features

- Real-time notification when ChatGPT, Claude, Gemini, or Perplexity finishes typing (Perplexity is off by default; turn it on from the toolbar button)
- Support for concurrent tabs (Note: Works best when the AI chatting is the actively-focused tab within its respective window, as complex web apps may suspend DOM rendering while entirely hidden)
- Easy to use and lightweight
- Maintains your privacy - no data is stored or transmitted

## Origin Story

This project is a derivative of the [ChatGPT Search](https://github.com/msmolkin/ChatGPT-Search) project. While developing that project, a simpler idea for an addon took shape. Initially, the entire code was incorporated into the ChatGPT Search project, but it quickly became evident that my projects were becoming too multifaceted, always incorporating numerous features.

I decided to split this functionality out into its own project, resulting in the ChatGPT Status Notifier. Despite having fewer moving parts, this status notifier is likely to be more relevant to a wider audience and gain more traction. It's also easier to understand and modify. I hope you enjoy it!

**Side Note:** You might have noticed that the code for this project is, dare I say, flawless. Yes, I take pride in the quality of my work. My code is always this perfect — well-commented, well-structured, and well... just well. But don't let that intimidate you. I believe that great code should inspire, not dishearten. So feel free to dive in, learn, and contribute to this perfection. I welcome it. Many people are good at pointing out flaws, but few are good at providing good solutions. So, please, don't hesitate to submit a pull request or open an issue if you find a flaw or have a suggestion.

## Installation

To install the AI Chat Status Notifier Firefox Addon:

1. Visit the [Mozilla Addon Page](https://addons.mozilla.org/en-US/firefox/addon/ai-status-notifier/) for ChatGPT Status Notifier.
2. Click on the "Add to Firefox" button and follow the prompts.

## Building from Source

The source has no compilation step. Use [web-ext](https://extensionworkshop.com/documentation/develop/getting-started-with-web-ext/) to validate and package the Firefox add-on:

```sh
web-ext lint --source-dir=. --self-hosted
node --test tests/*.test.cjs
python3 tests/test_extension_i18n.py
web-ext build --source-dir=. --overwrite-dest
```

The generated ZIP is in `web-ext-artifacts/`. Load the root `manifest.json` using Firefox's `about:debugging#/runtime/this-firefox` → **Load Temporary Add-on** in a disposable profile to test the current source. See [INSTALLATION.md](INSTALLATION.md) for the separate legacy Edge source and compatibility limits.

## Publishing via GitHub Actions

The CI workflow runs lint, tests and packaging on every push and pull request. The publish workflow runs on every push to `main` and on manual dispatch. It submits to AMO only when the manifest version has no release tag yet. See [Releasing](#releasing).

## Releasing

Pushing to `main` releases the add-on when its manifest version is new. `.github/workflows/publish.yml` does the following:

1. Reads `version` from `manifest.json`. If the tag `v<version>` already exists on `origin`, the run succeeds and does nothing.
2. Runs the tests and `web-ext lint`.
3. Builds the AMO release notes from the `CHANGELOG.md` section headed `## [<version>]`. A missing or empty section fails the run.
4. Signs and submits the listed add-on to addons.mozilla.org without waiting for Mozilla's review. A rejected upload fails the run.
5. Pushes the tag `v<version>` at the submitted commit.

To release a version:

1. Set `version` to the new number in `manifest.json` and in `edge-build/manifest.json`.
2. Add a `## [<version>] - <date>` section at the top of `CHANGELOG.md`.
3. Push to `main`.

A push that does not change the version does nothing. Tags record what was released, so do not move or delete a tag to re-release. Use a new version number instead. The run needs the repository secrets `AMO_JWT_ISSUER` and `AMO_JWT_SECRET`.

If the upload fails with a 403 asking you to accept the Firefox Add-on Distribution Agreement, the add-on's owner has to accept it at <https://addons.mozilla.org/en-US/developers/addon/api/key/>. Then run the workflow again.

## Usage

After successfully installing the ChatGPT Status Notifier, follow these steps to pin it to your Firefox toolbar and start using it:

1. Click the "Extensions" button (puzzle piece icon) in the upper-right corner of the Firefox window.

2. In the dropdown menu that appears, you should see the "ChatGPT Status Notifier" listed.

3. Right-click on the icon for the "ChatGPT Status Notifier," or click on the little gear next to it.

4. In the context menu that appears, select "Pin to Toolbar".

The icon for the AI Chat Status Notifier should now appear in your toolbar, allowing you to see when an AI is typing.

Once pinned, navigate to [ChatGPT](https://chatgpt.com/), [Claude](https://claude.ai/), or [Gemini](https://gemini.google.com/). To use [Perplexity](https://www.perplexity.ai/), turn it on from the toolbar button first; it is off by default. Whenever the AI finishes typing, you'll see via the addon icon in your toolbar.

Remember to ensure that the addon is enabled in your Firefox Extensions settings for it to function correctly.

> **Note on Languages:** The extension interface and store listings are localized across 54 languages (see `_locales/` and `store-listings/`). If you use supported AI platforms in a non-English interface and a site change prevents typing detection, please open an issue so we can update the selector fallbacks.

## Contributing

Contributions, issues, and feature requests are welcome! Feel free to check the [issues page](https://github.com/msmolkin/ChatGPT-Status-Notifier/issues) or [email me](mailto:github@smolkin.org).

## License

Distributed under the MIT License. See `LICENSE` for more information.

## Contact

Michael - [Twitter](https://twitter.com/MichaelSmolkin) - github@smolkin.org

Project Link: [https://github.com/smolkapps/ChatGPT-Status-Notifier](https://github.com/smolkapps/ChatGPT-Status-Notifier)