#!/usr/bin/env python3
"""Reconcile deployment evidence and print the side-by-side tables."""

import argparse
import contextlib
import io
import json
from pathlib import Path

if __package__:
    from . import lab
else:
    import lab

CURRENT_COLUMNS = {"go": "GoForj", "traefik": "Traefik", "caddy": "Caddy", "nginx": "NGINX"}
COLUMNS = {
    "native": "Go native",
    "pooled": "Go pooled",
    "traefik": "Traefik",
    "caddy": "Caddy",
    "release": "NGINX",
}


def read_case(directory, case):
    path = directory / case
    run = json.loads((path / "run.json").read_text())
    lab.check(run["plan"] == lab.PLANS[case] and run["http2"] == 25, f"unexpected workload in {path}")
    with contextlib.redirect_stdout(io.StringIO()):
        lab.summarize(path, allow_oom=directory.name in lab.CONTROLS)
    rows = [json.loads(line) for line in (path / "samples.jsonl").read_text().splitlines()]
    return [row for row in rows if row["second"] == -1], "137 true" in run["states"][0]


def misses(row):
    versions = ("ledger-v1",) if row["stream"] == "ledger" else ("shop-v1",)
    if row["phase"] == "deploy" and row["stream"] != "ledger":
        versions = ("shop-v1", "shop-v2")
    return row["offered"] - sum(row["counts"].get(v, 0) for v in versions)


def peak(path):
    samples = json.loads((path / "resources.json").read_text())["proxy"]
    units = {"KiB": 1 / 1024, "MiB": 1, "GiB": 1024}
    cpu = max(float(percent.removesuffix("%")) for percent, _ in samples)
    memory = max(float(size[:-3]) * units[size[-3:]] for _, size in samples if size != "0B")
    return f"{cpu:.0f}%", f"{memory:.1f}"


def metrics(root):
    name = root.name
    data = {}
    for case in ("ramp", "switch", "pressure"):
        if case == "switch" and name in lab.CONTROLS:
            continue
        rows, oom = read_case(root, case)
        data[case, "result"] = "OOM" if oom else "Misses" if any(map(misses, rows)) else "Pass"
        data[case, "skips"] = f"{sum(row['counts'].get('skipped', 0) for row in rows):,}"
        data[case, "misses"] = f"{sum(map(misses, rows)):,}"
        data[case, "retries"] = f"{sum(row['retries'] for row in rows):,}"
        data[case, "cpu"], data[case, "memory"] = peak(root / case)
        for row in rows:
            phase, stream = row["phase"], row["stream"]
            data[phase, stream, "misses"] = f"{misses(row):,}"
            if not oom and row["us"]:
                data[phase, stream, "p99"] = f"{row['us'][2] / 1000:,.2f}"
    return data


def load_runs(directories):
    """A comparison needs one run per image, with static controls in any one of them."""
    runs = {}
    baseline = None
    for path in directories:
        meta = json.loads((path / "environment.json").read_text())
        shared = {k: meta[k] for k in ("docker", "cli", "go", "source", "dirty", "driver")}
        if baseline is None:
            baseline = shared
        lab.check(shared == baseline, f"mismatched run environment in {path}")
        variant = meta["variant"]
        lab.check(variant in (*COLUMNS, "go") and variant not in lab.CONTROLS, f"invalid variant in {path}")
        for engine in (variant, *(lab.CONTROLS if variant == "go" else ("traefik", "caddy"))):
            if engine in lab.CONTROLS and not (path / engine).is_dir():
                continue
            lab.check(engine not in runs, f"duplicate run for {engine}")
            runs[engine] = path / engine
    columns = CURRENT_COLUMNS if "go" in runs else COLUMNS
    lab.check(runs.keys() == columns.keys(), "need " + ", ".join(columns))
    return runs


def tables(directories):
    runs = load_runs(directories)
    columns = CURRENT_COLUMNS if "go" in runs else COLUMNS
    data = [metrics(runs[name]) for name in columns]
    for title, case, details in [
        (
            "Fast routes",
            "ramp",
            [
                ("Shop p99 at 5k/s", "r5", "shop", "p99"),
                ("Shop p99 at 10k/s", "r10", "shop", "p99"),
                ("Shop p99 at 20k/s", "r20", "shop", "p99"),
                ("Ledger p99 at 20k/s", "r20", "ledger", "p99"),
            ],
        ),
        (
            "Upgrade, rejected startup and rollback",
            "switch",
            [
                ("Shop p99", "deploy", "shop", "p99"),
                ("Ledger p99", "deploy", "ledger", "p99"),
                ("Shop slow p99", "deploy", "slow", "p99"),
            ],
        ),
        (
            "Slow requests on Shop",
            "pressure",
            [
                ("Shop fast misses", "pressure", "shop", "misses"),
                ("Shop slow misses", "pressure", "slow", "misses"),
                ("Ledger misses", "pressure", "ledger", "misses"),
                ("Shop fast p99", "pressure", "shop", "p99"),
                ("Ledger p99", "pressure", "ledger", "p99"),
                ("Ledger recovery p99", "recovery", "ledger", "p99"),
            ],
        ),
    ]:
        yield "### " + title
        yield ""
        yield "| Metric | " + " | ".join(columns.values()) + " |"
        yield "| --- |" + " ---: |" * len(columns)
        for label, *key in [
            ("Result", case, "result"),
            *details,
            ("All misses", case, "misses"),
            ("Of which skipped", case, "skips"),
            ("Client retries", case, "retries"),
            ("Peak CPU", case, "cpu"),
            ("Peak MiB", case, "memory"),
        ]:
            yield f"| {label} | " + " | ".join(col.get(tuple(key), "N/A") for col in data) + " |"
        yield ""


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("runs", type=Path, nargs="+", help="output directories from lab.py")
    print("\n".join(tables(parser.parse_args().runs)))
