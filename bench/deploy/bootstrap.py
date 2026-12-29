#!/usr/bin/env python3
"""Isolate the first managed proxy launch without choosing its engine or image for the CLI."""

import json
import os
import re
import shutil
import subprocess
import sys
from pathlib import Path


def environment(root, host, options, variant):
    """Install this adapter only on the first forj deploy subprocess's PATH."""
    folder = root / "bootstrap"
    folder.mkdir()
    adapter = folder / "docker"
    shutil.copyfile(__file__, adapter)
    adapter.chmod(0o700)
    return dict(
        os.environ,
        PATH=str(folder) + os.pathsep + os.environ["PATH"],
        LAB_DOCKER=shutil.which("docker"),
        LAB_HOST="ssh://" + host,
        LAB_OPTIONS=json.dumps(options),
        LAB_VARIANT=variant,
    )


def launch(args, folder, env):
    """Reject any unexpected port, volume, target or engine before starting the proxy."""
    docker = env["LAB_DOCKER"]
    if "run" not in args or not any(
        "forj-ingress" in arg or arg.startswith(("-p", "--publish")) for arg in args
    ):
        os.execv(docker, [docker, *args])
    target = ["--host", env["LAB_HOST"]]
    variant = ["--label", "dev.goforj.ingress.variant=pooled"] if env["LAB_VARIANT"] == "pooled" else []
    expected = [
        "run", "-d", "--pull=never", "--name", "forj-ingress",
        "--label", "dev.goforj.proxy=go-v1", "--restart", "unless-stopped",
        "-p", "80:80", "-p", "443:443", "-v", "forj-ingress-data:/data",
        "--stop-timeout", "35", *variant,
    ]
    if args[:-1] != target + expected or not re.fullmatch(r"sha256:[0-9a-f]{64}", args[-1]):
        raise RuntimeError("unexpected managed proxy launch, check the CLI and lab adapter")
    (folder / "launch.json").write_text(json.dumps(args[len(target):], indent=2) + "\n")

    def run(*command):
        return subprocess.check_output([docker, *target, *command], text=True).strip()

    edge = run(
        "create", "--pull=never", "--name", "forj-ingress", "--label", "dev.goforj.proxy=go-v1",
        "--stop-timeout", "35", *variant, "-v", "/data", *json.loads(env["LAB_OPTIONS"]), args[-1],
    )
    (folder / "edge.id").write_text(edge)
    run("cp", folder.parent / "ingress", edge + ":/etc/")
    run("start", edge)
    print(edge)


if __name__ == "__main__":
    launch(sys.argv[1:], Path(__file__).parent, os.environ)
