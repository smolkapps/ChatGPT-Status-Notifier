#!/usr/bin/env python3
"""Run extension syntax, unit tests, web-ext lint, and web-ext build inside an ephemeral Novita Sandbox.

Reads NOVITA_API_KEY from environment (never CLI args), creates a short-lived sandbox,
uploads the extension source + tests, runs all verification steps, unconditionally kills
the sandbox in `finally`, and verifies the sandbox is no longer running.
"""

from __future__ import annotations

import io
import json
import os
import pathlib
import sys
import tarfile
import time
import urllib.request
from novita_sandbox import CommandExitException, Sandbox

UPLOAD_FILES = [
    "manifest.json",
    "background.js",
    "content_script.js",
    "popup.html",
    "popup.js",
    "options.html",
    "options.js",
    "web-ext-config.mjs",
    "test-button-logic.js",
    "CHANGELOG.md",
    "tools/release-notes.mjs",
    ".github/workflows/ci.yml",
    ".github/workflows/publish.yml",
]
UPLOAD_DIRS = [
    "icons",
    "_locales",
    "store-listings",
    "edge-build",
    "tests",
]


def collect_repo_files(repo_dir: pathlib.Path) -> list[tuple[str, bytes]]:
    files: list[tuple[str, bytes]] = []
    for rel in UPLOAD_FILES:
        p = repo_dir / rel
        if p.is_file():
            files.append((rel, p.read_bytes()))
    for d in UPLOAD_DIRS:
        base = repo_dir / d
        if not base.is_dir():
            continue
        for p in sorted(base.rglob("*")):
            if not p.is_file():
                continue
            if p.name == ".DS_Store":
                continue
            rel = p.relative_to(repo_dir).as_posix()
            files.append((rel, p.read_bytes()))
    return files


def build_upload_tarball(files: list[tuple[str, bytes]]) -> bytes:
    buf = io.BytesIO()
    with tarfile.open(fileobj=buf, mode="w:gz") as tf:
        for rel, data in files:
            info = tarfile.TarInfo(name=rel)
            info.size = len(data)
            info.mode = 0o644
            tf.addfile(info, io.BytesIO(data))
    return buf.getvalue()


def run_step(sbx: Sandbox, name: str, command: str, timeout: int = 180) -> dict:
    t0 = time.monotonic()
    try:
        res = sbx.commands.run(command, timeout=timeout)
        code = res.exit_code
        out = (res.stdout or "") + ("\n" + res.stderr if getattr(res, "stderr", "") else "")
    except CommandExitException as exc:
        code = exc.exit_code
        out = (exc.stdout or "") + ("\n" + exc.stderr if getattr(exc, "stderr", "") else "")
    except Exception as exc:
        code = -1
        out = f"{type(exc).__name__}"
    elapsed_ms = int((time.monotonic() - t0) * 1000)
    clean_out = out.strip()
    if len(clean_out) > 2000:
        clean_out = clean_out[-2000:]
    return {
        "name": name,
        "status": "PASS" if code == 0 else "ERROR",
        "duration_ms": elapsed_ms,
        "output": clean_out,
    }


def verify_sandbox_gone(api_key: str, sandbox_id: str) -> bool:
    req = urllib.request.Request(
        "https://api.us-phx-1.sandbox.novita.ai/v2/sandboxes",
        headers={"X-API-KEY": api_key},
    )
    try:
        with urllib.request.urlopen(req, timeout=15) as r:
            items = json.loads(r.read().decode("utf-8"))
        if not isinstance(items, list):
            return True
        return all(item.get("sandboxID") != sandbox_id and item.get("id") != sandbox_id for item in items)
    except Exception:
        return False


def main() -> int:
    if len(sys.argv) < 2:
        print(json.dumps({"error": "usage: novita_verify.py <repo_dir>"}))
        return 2
    repo_dir = pathlib.Path(sys.argv[1]).resolve()
    api_key = os.environ.get("NOVITA_API_KEY", "").strip()
    if not api_key:
        print(json.dumps({"error": "NOVITA_API_KEY not set"}))
        return 2

    files = collect_repo_files(repo_dir)
    tarball = build_upload_tarball(files)
    sbx = Sandbox.create(timeout=300, api_key=api_key)
    sandbox_id = getattr(sbx, "sandbox_id", "") or ""
    steps: list[dict] = []
    try:
        t0 = time.monotonic()
        sbx.files.write("/tmp/ext.tgz", tarball)
        sbx.commands.run("mkdir -p /tmp/ext && tar -xzf /tmp/ext.tgz -C /tmp/ext && rm -f /tmp/ext.tgz", timeout=60)
        steps.append({
            "name": "novita-upload",
            "status": "PASS",
            "duration_ms": int((time.monotonic() - t0) * 1000),
            "output": f"uploaded {len(files)} files ({len(tarball)} bytes tar.gz)",
        })

        steps.append(run_step(
            sbx,
            "novita-js-syntax",
            "set -e; cd /tmp/ext && for f in background.js content_script.js popup.js options.js edge-build/*.js; do node --check \"$f\"; done && echo OK",
            timeout=60,
        ))
        steps.append(run_step(
            sbx,
            "novita-node-tests",
            "cd /tmp/ext && node --test tests/*.test.cjs",
            timeout=90,
        ))
        steps.append(run_step(
            sbx,
            "novita-web-ext-lint-build",
            "cd /tmp/ext && npm install -g web-ext >/dev/null 2>&1 && web-ext lint --source-dir=. --self-hosted && web-ext build --source-dir=. --overwrite-dest && ls -la web-ext-artifacts/",
            timeout=180,
        ))
    finally:
        sbx.kill()

    gone = verify_sandbox_gone(api_key, sandbox_id) if sandbox_id else True
    result = {
        "sandbox_id": sandbox_id,
        "sandbox_deleted_verified": gone,
        "steps": steps,
    }
    print(json.dumps(result))
    return 0 if all(s["status"] == "PASS" for s in steps) else 1


if __name__ == "__main__":
    raise SystemExit(main())
