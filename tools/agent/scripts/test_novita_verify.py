#!/usr/bin/env python3
"""Regression tests for novita_verify.py's sandbox upload manifest."""

from __future__ import annotations

import importlib.util
import pathlib
import subprocess
import sys
import tempfile
import types
import unittest

SCRIPT_PATH = pathlib.Path(__file__).resolve().parent / "novita_verify.py"
REPO_ROOT = SCRIPT_PATH.parents[3]


def _load_novita_verify():
    stub = types.ModuleType("novita_sandbox")
    stub.CommandExitException = RuntimeError
    stub.Sandbox = object
    prev = sys.modules.get("novita_sandbox")
    sys.modules["novita_sandbox"] = stub
    try:
        spec = importlib.util.spec_from_file_location("novita_verify_under_test", SCRIPT_PATH)
        assert spec and spec.loader
        mod = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(mod)
        return mod
    finally:
        if prev is None:
            sys.modules.pop("novita_sandbox", None)
        else:
            sys.modules["novita_sandbox"] = prev


class NovitaVerifyUploadManifestTest(unittest.TestCase):
    def test_collected_files_include_locales_and_pass_node_tests(self) -> None:
        mod = _load_novita_verify()
        files = mod.collect_repo_files(REPO_ROOT)
        names = {rel for rel, _ in files}

        self.assertIn("_locales/en/messages.json", names)
        self.assertIn("CHANGELOG.md", names)
        self.assertIn("tools/release-notes.mjs", names)
        self.assertIn(".github/workflows/ci.yml", names)
        self.assertIn(".github/workflows/publish.yml", names)

        tarball = mod.build_upload_tarball(files)
        with tempfile.TemporaryDirectory() as td:
            root = pathlib.Path(td)
            tar_path = root / "ext.tgz"
            tar_path.write_bytes(tarball)
            extract_dir = root / "ext"
            extract_dir.mkdir()
            untar = subprocess.run(
                ["tar", "-xzf", str(tar_path), "-C", str(extract_dir)],
                capture_output=True,
                text=True,
                check=False,
            )
            self.assertEqual(untar.returncode, 0, msg=untar.stderr)

            proc = subprocess.run(
                ["node", "--test", "tests/icons.test.cjs", "tests/notification.test.cjs", "tests/release.test.cjs"],
                cwd=extract_dir,
                capture_output=True,
                text=True,
                check=False,
            )
            self.assertEqual(
                proc.returncode,
                0,
                msg=f"node tests failed in collected upload tree:\nSTDOUT:\n{proc.stdout}\nSTDERR:\n{proc.stderr}",
            )


if __name__ == "__main__":
    unittest.main()
