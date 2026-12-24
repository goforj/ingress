"""Build portable reports from immutable ingress benchmark samples."""

import csv
import json
import math
from statistics import median


def load(folder):
    plan = json.loads((folder / "plan.json").read_text())
    records = [
        json.loads(line) for line in (folder / "samples.jsonl").read_text().splitlines()
    ]
    hosts = [r for r in records if r["kind"] == "host"]
    rows = [r for r in records if r["kind"] == "sample"]
    expected = {
        (m, e, i + 1)
        for m in plan["cases"]
        for e in ("go", "nginx")
        for i in range(plan["repeat"])
    }
    if (
        plan["schema"] != 1
        or len(hosts) != 1
        or len(rows) != len(expected)
        or expected != {(r["mode"], r["engine"], r["trial"]) for r in rows}
    ):
        raise ValueError(f"Incomplete or incompatible run in {folder}")
    for row in rows:
        if (
            row["clients"] != plan["cases"][row["mode"]]
            or (row["mode"] != "churn" and row["elapsed"] < plan["seconds"])
            or not math.isclose(row["rate"], row["verified"] / row["elapsed"])
            or row["p99_us"] < row["p50_us"]
            or (row["mode"] == "events" and "first_p99_us" not in row)
        ):
            raise ValueError(f"Inconsistent sample in {folder}")
    return plan, hosts[0], rows


def group(rows):
    groups = {}
    for r in rows:
        groups.setdefault((r["mode"], r["engine"]), []).append(r)
    return groups


def passed(row):
    return (
        row["verified"] > 0
        and not row["errors"]
        and (not row["mode"].startswith("hold") or row["verified"] == row["clients"])
        and (row["mode"] != "churn" or row["verified"] == 15000)
        and row.get("first_p99_us", 0) < 100000
    )


def render(folder, baseline=None):
    plan, host, rows = load(folder)
    prior = {}
    if baseline:
        prev, machine, data = load(baseline)
        if (
            any(
                prev[k] != plan[k]
                for k in ("seconds", "repeat", "image", "cases", "workload")
            )
            or machine != host
        ):
            raise ValueError(
                "Use matching trials, workloads, duration, image and host metadata"
            )
        prior = group(data)
    fields = list(dict.fromkeys(key for row in rows for key in row if key != "kind"))
    with (folder / "results.csv").open("w") as f:
        writer = csv.DictWriter(f, fields, extrasaction="ignore")
        writer.writeheader()
        writer.writerows(rows)
    lines = [
        "# Ingress benchmark",
        "",
        f"Run {plan['started']} at `{plan['commit']}`"
        + (" with local changes." if plan["dirty"] else "."),
        f"{host['arch']}, {host['cpus']} host CPUs, Docker {host['docker']}. Each proxy uses two CPUs.",
        f"{plan['repeat']} trial(s) of {plan['seconds']} seconds per proxy. Values are medians across trials, with total errors and maximum sampled memory.",
        "",
    ]
    if prior:
        lines += [f"Rate changes use {prev['started']} as the baseline.", ""]
    lines += [
        "| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Change |",
        "|---|---|---:|---:|---:|---:|---:|---:|---:|---:|",
    ]
    for key, items in group(rows).items():
        mode, engine = key

        def mid(field):
            return median(r[field] for r in items)

        good = all(map(passed, items))
        change = ""
        if (
            not mode.startswith("hold")
            and prior
            and good
            and all(map(passed, prior[key]))
        ):
            change = f"{mid('rate') / median(r['rate'] for r in prior[key]) - 1:+.1%}"
        rate = f"{mid('rate'):,.0f}" if not mode.startswith("hold") else "idle"
        event = f"{mid('first_p99_us') / 1000:.2f}" if mode == "events" else ""
        errors = sum(r["errors"] for r in items)
        peak = max(r["peak_bytes"] for r in items) / 1048576
        status = "" if good else " FAIL"
        lines.append(
            f"| {mode} | {engine} | {items[0]['clients']} | {rate} | {mid('p50_us') / 1000:.2f} | {mid('p99_us') / 1000:.2f} | {event} | {peak:.1f} | {errors}{status} | {change} |"
        )
    (folder / ("comparison.md" if prior else "report.md")).write_text(
        "\n".join(lines) + "\n"
    )
    return all(map(passed, rows))
