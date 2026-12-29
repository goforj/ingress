#!/usr/bin/env python3
"""Check both Linux image variants against a local Git tag without loading Docker."""

import argparse
import hashlib
import json
import re
import subprocess
import tarfile
from pathlib import Path


def verify(folder, version, revision):
    """Check a fixed file set before reading any Docker metadata from the archives."""
    images = {}
    for build, suffix in (("native", ""), ("pooled", "-pooled")):
        for arch in ("amd64", "arm64"):
            images[f"ingress{suffix}-{arch}.tar.gz"] = (build, arch, suffix)

    checksums = []
    for name in images:
        digest = hashlib.sha256()
        with (folder / name).open("rb") as stream:
            for chunk in iter(lambda: stream.read(1024 * 1024), b""):
                digest.update(chunk)
        checksums.append(f"{digest.hexdigest()}  {name}")
    if sorted((folder / "SHA256SUMS").read_text().splitlines()) != sorted(checksums):
        raise ValueError("SHA256SUMS must match all four release archives")

    results = []
    for name, (build, arch, suffix) in images.items():
        image = f"ghcr.io/goforj/ingress:{version}{suffix}"
        with tarfile.open(folder / name, "r:gz") as archive:
            (manifest,) = json.load(archive.extractfile("manifest.json"))
            if manifest["RepoTags"] != [image]:
                raise ValueError(f"{name}: expected {image}")
            config = json.load(archive.extractfile(manifest["Config"]))
        if (config["os"], config["architecture"]) != ("linux", arch):
            raise ValueError(f"{name}: expected linux/{arch}")
        labels = config["config"]["Labels"]
        expected = {
            "dev.goforj.ingress": "go-v1",
            "dev.goforj.ingress.build": build,
            "org.opencontainers.image.version": version,
            "org.opencontainers.image.revision": revision,
        }
        for key, value in expected.items():
            if labels.get(key) != value:
                raise ValueError(f"{name}: expected {key}={value}")
        results.append(f"{name}  linux/{arch}  {image}  {revision[:12]}")
    return results


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("version", help="Local release tag, for example v0.2.0")
    parser.add_argument("folder", type=Path, help="Directory with the archives and SHA256SUMS")
    args = parser.parse_args()
    if not re.fullmatch(r"v[0-9]+\.[0-9]+\.[0-9]+", args.version):
        parser.error("expected a vMAJOR.MINOR.PATCH tag")
    try:
        revision = subprocess.check_output(
            ["git", "rev-parse", "--verify", f"refs/tags/{args.version}^{{commit}}"],
            text=True,
        ).strip()
        for result in verify(args.folder, args.version, revision):
            print(result)
    except (
        OSError, subprocess.CalledProcessError, tarfile.TarError, KeyError,
        ValueError, TypeError, EOFError,
    ) as exc:
        parser.error(str(exc))


if __name__ == "__main__":
    main()
