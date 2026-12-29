"""Exercise the release checks without a registry, GitHub token, or Docker daemon."""

import contextlib
import hashlib
import io
import json
import sys
import tarfile
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import verify_release


class ReleaseCheck(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.folder = Path(tmp.name)
        for build in ("native", "pooled"):
            for arch in ("amd64", "arm64"):
                self.archive(build, arch)
        self.checksums()

    def archive(self, build, arch, *, tag=None, labels=None, **platform):
        suffix = "-pooled" if build == "pooled" else ""
        image = tag or f"ghcr.io/goforj/ingress:v0.2.0{suffix}"
        expected = {
            "dev.goforj.ingress": "go-v1",
            "dev.goforj.ingress.build": build,
            "org.opencontainers.image.version": "v0.2.0",
            "org.opencontainers.image.revision": "abc123",
        }
        config = {
            "os": "linux",
            "architecture": arch,
            "config": {"Labels": expected | (labels or {})},
            **platform,
        }
        files = {
            "manifest.json": [{"RepoTags": [image], "Config": "config.json"}],
            "config.json": config,
        }
        path = self.folder / f"ingress{suffix}-{arch}.tar.gz"
        with tarfile.open(path, "w:gz") as archive:
            for name, value in files.items():
                data = json.dumps(value).encode()
                entry = tarfile.TarInfo(name)
                entry.size = len(data)
                archive.addfile(entry, io.BytesIO(data))

    def checksums(self):
        lines = [
            f"{hashlib.sha256(path.read_bytes()).hexdigest()}  {path.name}\n"
            for path in self.folder.glob("*.tar.gz")
        ]
        (self.folder / "SHA256SUMS").write_text("".join(lines))

    def test_checks_all_archives_against_the_git_tag(self):
        out = io.StringIO()
        with (
            patch.object(sys, "argv", ["verify_release.py", "v0.2.0", str(self.folder)]),
            patch.object(verify_release.subprocess, "check_output", return_value="abc123\n") as resolve,
            contextlib.redirect_stdout(out),
        ):
            verify_release.main()
        self.assertIn("refs/tags/v0.2.0^{commit}", resolve.call_args.args[0])
        self.assertEqual(out.getvalue().count("abc123"), 4)

    def test_requires_a_local_release_tag(self):
        for tag, message in (("main", "expected a vMAJOR"), ("v0.2.0", "missing tag")):
            out = io.StringIO()
            with (
                self.subTest(tag=tag),
                patch.object(sys, "argv", ["verify_release.py", tag, str(self.folder)]),
                patch.object(verify_release.subprocess, "check_output", side_effect=OSError("missing tag")),
                contextlib.redirect_stderr(out),
                self.assertRaises(SystemExit),
            ):
                verify_release.main()
            self.assertIn(message, out.getvalue())

    def test_rejects_bad_checksums_and_incomplete_archives(self):
        path = self.folder / "ingress-pooled-arm64.tar.gz"
        path.write_bytes(b"broken")
        with self.assertRaisesRegex(ValueError, "SHA256SUMS"):
            verify_release.verify(self.folder, "v0.2.0", "abc123")
        self.checksums()
        with self.assertRaises(tarfile.ReadError):
            verify_release.verify(self.folder, "v0.2.0", "abc123")
        path.unlink()
        with self.assertRaises(FileNotFoundError):
            verify_release.verify(self.folder, "v0.2.0", "abc123")

    def test_rejects_wrong_builds_even_with_matching_checksums(self):
        for change, message in [
            ({"tag": "other:latest"}, "expected ghcr.io"),
            ({"architecture": "arm64"}, "linux/amd64"),
            ({"os": "windows"}, "linux/amd64"),
            ({"labels": {"dev.goforj.ingress": "nginx"}}, "go-v1"),
            ({"labels": {"dev.goforj.ingress.build": "pooled"}}, "build=native"),
            ({"labels": {"org.opencontainers.image.version": "v0.1.0"}}, "version=v0.2.0"),
            ({"labels": {"org.opencontainers.image.revision": "other"}}, "revision=abc123"),
        ]:
            with self.subTest(change=change), self.assertRaisesRegex(ValueError, message):
                self.archive("native", "amd64", **change)
                self.checksums()
                verify_release.verify(self.folder, "v0.2.0", "abc123")
