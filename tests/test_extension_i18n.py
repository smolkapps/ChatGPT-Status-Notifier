#!/usr/bin/env python3
"""Deterministic WebExtension i18n and store-listing verification test suite."""

import json
from pathlib import Path
import re
import unittest

REPO_ROOT = Path(__file__).resolve().parent.parent

REQUIRED_LOCALES = {
    "en", "en_GB", "es", "es_419", "pt_BR", "pt_PT", "fr", "de", "it", "nl",
    "sv", "da", "no", "fi", "pl", "cs", "sk", "hu", "ro", "hr", "sl", "ca",
    "el", "tr", "ru", "uk", "ar", "he", "hi", "mr", "bn", "gu", "kn", "ml",
    "ta", "te", "th", "vi", "id", "ms", "ja", "ko", "zh_CN", "zh_TW", "my",
}

# Firefox names Norwegian Bokmål nb-NO and never falls back to Chrome's "no",
# so nb mirrors no. Nynorsk (nn / nn-NO) ships its own independent translation.
FIREFOX_LOCALE_ALIASES = {"nb": "no"}

EXPECTED_SCRIPT_REGEX = {
    "am": re.compile(r"[\u1200-\u137F]"),
    "ar": re.compile(r"[\u0600-\u06FF]"),
    "bg": re.compile(r"[\u0400-\u04FF]"),
    "bn": re.compile(r"[\u0980-\u09FF]"),
    "el": re.compile(r"[\u0370-\u03FF]"),
    "fa": re.compile(r"[\u0600-\u06FF]"),
    "gu": re.compile(r"[\u0A80-\u0AFF]"),
    "he": re.compile(r"[\u0590-\u05FF]"),
    "hi": re.compile(r"[\u0900-\u097F]"),
    "ja": re.compile(r"[\u3040-\u30FF\u4E00-\u9FFF]"),
    "kn": re.compile(r"[\u0C80-\u0CFF]"),
    "ko": re.compile(r"[\uAC00-\uD7AF]"),
    "ml": re.compile(r"[\u0D00-\u0D7F]"),
    "mr": re.compile(r"[\u0900-\u097F]"),
    "my": re.compile(r"[\u1000-\u109F]"),
    "ru": re.compile(r"[\u0400-\u04FF]"),
    "sr": re.compile(r"[\u0400-\u04FF]"),
    "ta": re.compile(r"[\u0B80-\u0BFF]"),
    "te": re.compile(r"[\u0C00-\u0C7F]"),
    "th": re.compile(r"[\u0E00-\u0E7F]"),
    "uk": re.compile(r"[\u0400-\u04FF]"),
    "zh_CN": re.compile(r"[\u4E00-\u9FFF]"),
    "zh_TW": re.compile(r"[\u4E00-\u9FFF]"),
}

PLACEHOLDER_TOKEN_RE = re.compile(r"\$([A-Za-z0-9_@]+)\$")
MANIFEST_MSG_RE = re.compile(r"__MSG_([A-Za-z0-9_@]+)__")
DATA_I18N_RE = re.compile(r'data-i18n="([A-Za-z0-9_@]+)"')
GET_MESSAGE_RE = re.compile(r"""(?:getMessage|getLocalizedMessage)\(\s*['"]([A-Za-z0-9_@]+)['"]""")
DECORATIVE_EMOJI_RE = re.compile(r"[\U0001F300-\U0001FAFF\u2728]")
BANNED_EN_WORDS_RE = re.compile(
    r"\b(delve|supercharge|unleash|elevate|realm|seamless|game-changer|cutting-edge|empower)\b",
    re.IGNORECASE,
)


def load_json_strict(path: Path) -> dict:
    """Parse UTF-8 JSON while rejecting duplicate object keys."""
    raw = path.read_text(encoding="utf-8")

    def reject_duplicates(pairs):
        obj = {}
        for key, value in pairs:
            if key in obj:
                raise ValueError(f"Duplicate JSON key {key!r} in {path}")
            obj[key] = value
        return obj

    data = json.loads(raw, object_pairs_hook=reject_duplicates)
    if not isinstance(data, dict):
        raise ValueError(f"Expected top-level JSON object in {path}")
    return data


class ExtensionI18nTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls) -> None:
        cls.locales_dir = REPO_ROOT / "_locales"
        cls.edge_locales_dir = REPO_ROOT / "edge-build" / "_locales"
        cls.store_dir = REPO_ROOT / "store-listings"
        cls.en_messages = load_json_strict(cls.locales_dir / "en" / "messages.json")

    def test_manifests_configure_default_locale_and_msg_keys(self) -> None:
        for rel in ["manifest.json", "edge-build/manifest.json"]:
            path = REPO_ROOT / rel
            manifest = load_json_strict(path)
            self.assertEqual(manifest.get("default_locale"), "en", f"{rel} must set default_locale='en'")
            self.assertEqual(manifest.get("name"), "__MSG_appName__", f"{rel} name must use __MSG_appName__")
            self.assertEqual(
                manifest.get("description"), "__MSG_appDesc__", f"{rel} description must use __MSG_appDesc__"
            )
            self.assertEqual(
                manifest.get("browser_action", {}).get("default_title"),
                "__MSG_appName__",
                f"{rel} default_title must use __MSG_appName__",
            )
            raw = path.read_text(encoding="utf-8")
            referenced = set(MANIFEST_MSG_RE.findall(raw))
            self.assertTrue(referenced, f"{rel} must reference __MSG_*__ tokens")
            for key in referenced:
                self.assertIn(key, self.en_messages, f"{rel} references missing message key {key!r}")

    def test_all_required_locales_exist_and_mirror_edge_build(self) -> None:
        self.assertTrue(self.locales_dir.is_dir(), "_locales/ directory must exist")
        self.assertTrue(self.edge_locales_dir.is_dir(), "edge-build/_locales/ directory must exist")

        shipped = {p.name for p in self.locales_dir.iterdir() if p.is_dir()}
        edge_shipped = {p.name for p in self.edge_locales_dir.iterdir() if p.is_dir()}

        missing = REQUIRED_LOCALES - shipped
        self.assertFalse(missing, f"Missing required locales in _locales/: {sorted(missing)}")
        self.assertEqual(shipped, edge_shipped, "_locales/ and edge-build/_locales/ locale sets must match")

        for locale in sorted(shipped):
            root_msg = self.locales_dir / locale / "messages.json"
            edge_msg = self.edge_locales_dir / locale / "messages.json"
            self.assertTrue(root_msg.is_file(), f"Missing {root_msg}")
            self.assertTrue(edge_msg.is_file(), f"Missing {edge_msg}")
            self.assertEqual(
                root_msg.read_bytes(),
                edge_msg.read_bytes(),
                f"edge-build/_locales/{locale}/messages.json drifted from _locales/{locale}/messages.json",
            )

    def test_firefox_locale_aliases_match_their_source(self) -> None:
        for alias, source in FIREFOX_LOCALE_ALIASES.items():
            alias_msg = self.locales_dir / alias / "messages.json"
            self.assertTrue(alias_msg.is_file(), f"Missing _locales/{alias}/ (Firefox does not read _locales/{source}/)")
            self.assertEqual(
                alias_msg.read_bytes(),
                (self.locales_dir / source / "messages.json").read_bytes(),
                f"_locales/{alias}/ drifted from _locales/{source}/",
            )
        # Verify Norwegian Nynorsk (nn) is a genuine independent translation, not a Bokmål copy.
        nn_msg = load_json_strict(self.locales_dir / "nn" / "messages.json")
        no_msg = load_json_strict(self.locales_dir / "no" / "messages.json")
        self.assertNotEqual(
            nn_msg["appName"]["message"],
            no_msg["appName"]["message"],
            "_locales/nn/ should contain independent Nynorsk copy, not a Bokmål copy of _locales/no/",
        )

    def test_key_parity_placeholders_and_character_limits(self) -> None:
        en_keys = set(self.en_messages.keys())
        self.assertIn("appName", en_keys)
        self.assertIn("appDesc", en_keys)

        for loc_dir in sorted(p for p in self.locales_dir.iterdir() if p.is_dir()):
            locale = loc_dir.name
            data = load_json_strict(loc_dir / "messages.json")
            self.assertEqual(
                set(data.keys()),
                en_keys,
                f"{locale}: key set mismatch (missing={en_keys - set(data)}, extra={set(data) - en_keys})",
            )

            app_name = data["appName"].get("message", "")
            app_desc = data["appDesc"].get("message", "")
            self.assertGreaterEqual(len(app_name), 1, f"{locale}: appName is empty")
            self.assertLessEqual(
                len(app_name),
                45,
                f"{locale}: len(appName)={len(app_name)} exceeds Chrome Web Store 45-char limit ({app_name!r})",
            )
            self.assertGreaterEqual(len(app_desc), 1, f"{locale}: appDesc is empty")
            self.assertLessEqual(
                len(app_desc),
                132,
                f"{locale}: len(appDesc)={len(app_desc)} exceeds Chrome Web Store 132-char limit ({app_desc!r})",
            )

            for key, en_entry in self.en_messages.items():
                entry = data[key]
                self.assertIsInstance(entry, dict, f"{locale}.{key} must be an object")
                msg = entry.get("message")
                self.assertIsInstance(msg, str, f"{locale}.{key}.message must be a string")
                self.assertTrue(msg.strip(), f"{locale}.{key}.message must not be blank")
                self.assertEqual(msg, msg.strip(), f"{locale}.{key}.message has leading/trailing whitespace")
                self.assertNotIn("__MSG_", msg, f"{locale}.{key}.message contains unexpanded __MSG_ token")
                self.assertNotIn("{popup", msg, f"{locale}.{key}.message contains unformatted template brace")
                self.assertIsNone(
                    DECORATIVE_EMOJI_RE.search(msg),
                    f"{locale}.{key}.message contains decorative emoji: {msg!r}",
                )

                en_tokens = {tok.lower() for tok in PLACEHOLDER_TOKEN_RE.findall(en_entry["message"])}
                loc_tokens = {tok.lower() for tok in PLACEHOLDER_TOKEN_RE.findall(msg)}
                self.assertEqual(
                    loc_tokens,
                    en_tokens,
                    f"{locale}.{key}: placeholder token mismatch ({loc_tokens} != {en_tokens})",
                )

                en_ph = en_entry.get("placeholders")
                loc_ph = entry.get("placeholders")
                if en_ph is None:
                    self.assertIsNone(loc_ph, f"{locale}.{key} unexpectedly defines placeholders")
                else:
                    self.assertIsInstance(loc_ph, dict, f"{locale}.{key} missing placeholders definition")
                    en_ph_norm = {k.lower(): v.get("content") for k, v in en_ph.items()}
                    loc_ph_norm = {k.lower(): v.get("content") for k, v in loc_ph.items()}
                    self.assertEqual(
                        loc_ph_norm,
                        en_ph_norm,
                        f"{locale}.{key}: placeholders content map mismatch ({loc_ph_norm} != {en_ph_norm})",
                    )
                    for tok in loc_tokens:
                        self.assertIn(
                            tok,
                            loc_ph_norm,
                            f"{locale}.{key}: token ${tok.upper()}$ missing from placeholders object",
                        )

            if locale in EXPECTED_SCRIPT_REGEX:
                rx = EXPECTED_SCRIPT_REGEX[locale]
                for check_key in ("appDesc", "popupPerplexityLabel", "optionsPlaySound"):
                    self.assertIsNotNone(
                        rx.search(data[check_key]["message"]),
                        f"{locale}.{check_key} lacks expected native script characters: {data[check_key]['message']!r}",
                    )

        for key, entry in self.en_messages.items():
            self.assertIsNone(
                BANNED_EN_WORDS_RE.search(entry["message"]),
                f"en.{key} contains banned marketing word: {entry['message']!r}",
            )

    def test_html_and_js_message_references_match_catalog_and_preserve_dom_selectors(self) -> None:
        referenced = set()
        for rel in ["manifest.json", "edge-build/manifest.json"]:
            referenced.update(MANIFEST_MSG_RE.findall((REPO_ROOT / rel).read_text(encoding="utf-8")))
        for rel in ["popup.html", "options.html", "edge-build/popup.html", "edge-build/options.html"]:
            referenced.update(DATA_I18N_RE.findall((REPO_ROOT / rel).read_text(encoding="utf-8")))
        for rel in [
            "background.js",
            "popup.js",
            "options.js",
            "edge-build/background.js",
            "edge-build/popup.js",
            "edge-build/options.js",
        ]:
            for key in GET_MESSAGE_RE.findall((REPO_ROOT / rel).read_text(encoding="utf-8")):
                if not key.startswith("@@"):
                    referenced.add(key)

        en_keys = set(self.en_messages.keys())
        self.assertEqual(
            referenced,
            en_keys,
            f"Catalog/reference drift: undefined={referenced - en_keys}, unused={en_keys - referenced}",
        )

        # Third-party AI site DOM selectors must remain intact in content scripts.
        required_selectors = [
            "composer-submit-button",
            'data-testid="stop-button"',
            'aria-label="Stop generating"',
            'aria-label="Stop streaming"',
            'aria-label="Stop response"',
            '[data-test-render-type="streaming"]',
            "button.stop",
            'div[class*="streaming"]',
        ]
        for rel in ["content_script.js", "edge-build/content_script.js"]:
            src = (REPO_ROOT / rel).read_text(encoding="utf-8")
            for sel in required_selectors:
                self.assertIn(sel, src, f"{rel} lost third-party DOM selector {sel!r}")

    def test_store_listings_and_policy_revision_parity(self) -> None:
        policy_path = self.store_dir / "policy_revision.json"
        self.assertTrue(policy_path.is_file(), "Missing store-listings/policy_revision.json")
        policy = load_json_strict(policy_path)
        rev = policy.get("policy_revision")
        self.assertTrue(isinstance(rev, str) and rev, "policy_revision must be a non-empty string")

        shipped = sorted(
            p.name
            for p in self.locales_dir.iterdir()
            if p.is_dir() and p.name not in FIREFOX_LOCALE_ALIASES
        )
        self.assertEqual(policy.get("locales"), shipped)
        synced = policy.get("locales_synced", {})
        self.assertEqual(set(synced.keys()), set(shipped))
        for locale, loc_rev in synced.items():
            self.assertEqual(loc_rev, rev, f"{locale} policy_revision trails en")

        for locale in shipped:
            data = load_json_strict(self.locales_dir / locale / "messages.json")
            loc_store = self.store_dir / locale
            self.assertTrue(loc_store.is_dir(), f"Missing store-listings/{locale}/")

            name_txt = (loc_store / "name.txt").read_text(encoding="utf-8").strip()
            summary_txt = (loc_store / "summary.txt").read_text(encoding="utf-8").strip()
            cws_desc = (loc_store / "cws-description.txt").read_text(encoding="utf-8").strip()
            amo_desc = (loc_store / "amo-description.md").read_text(encoding="utf-8").strip()

            self.assertEqual(name_txt, data["appName"]["message"], f"{locale}: name.txt != appName")
            self.assertEqual(summary_txt, data["appDesc"]["message"], f"{locale}: summary.txt != appDesc")
            self.assertLessEqual(len(name_txt), 45)
            self.assertLessEqual(len(summary_txt), 132)
            self.assertGreaterEqual(len(cws_desc), 80)
            self.assertLessEqual(len(cws_desc), 16000)
            self.assertGreaterEqual(len(amo_desc), 80)

            self.assertNotIn("**", cws_desc, f"{locale}: cws-description.txt must be plain text without '**'")
            self.assertIsNone(
                re.search(r"^#", cws_desc, re.MULTILINE),
                f"{locale}: cws-description.txt must not contain Markdown '#' headings",
            )
            self.assertIsNone(
                re.search(r"^#", amo_desc, re.MULTILINE),
                f"{locale}: amo-description.md must not contain '#' headings (stripped by AMO)",
            )

            # UI-to-Store terminology parity: store copy must cite the exact localized popup labels.
            for ui_key in ("popupSoundLabel", "popupPerplexityLabel"):
                label = data[ui_key]["message"]
                self.assertIn(
                    label,
                    cws_desc,
                    f"{locale}: cws-description.txt does not cite localized {ui_key} ({label!r})",
                )
                self.assertIn(
                    label,
                    amo_desc,
                    f"{locale}: amo-description.md does not cite localized {ui_key} ({label!r})",
                )

            if locale in EXPECTED_SCRIPT_REGEX:
                rx = EXPECTED_SCRIPT_REGEX[locale]
                self.assertIsNotNone(rx.search(cws_desc), f"{locale}: cws-description.txt lacks native script")
                self.assertIsNotNone(rx.search(amo_desc), f"{locale}: amo-description.md lacks native script")


if __name__ == "__main__":
    unittest.main(verbosity=2)
