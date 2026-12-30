"""Build portable reports from immutable ingress benchmark samples."""

import csv
import json
import math
import re
import shutil
from statistics import median

from proxies import NAMES, engines


def load(folder):
    plan = json.loads((folder / "plan.json").read_text())
    records = [
        json.loads(line) for line in (folder / "samples.jsonl").read_text().splitlines()
    ]
    hosts = [r for r in records if r["kind"] == "host"]
    rows = [r for r in records if r["kind"] == "sample"]
    four = plan["schema"] == 2
    if four and (
        set(plan.get("controls", {})) != set(NAMES) - {"go"}
        or plan["controls"]["nginx"] != plan["image"]
    ):
        raise ValueError("Missing or inconsistent proxy images")
    expected = {
        (m, e, i + 1)
        for m in plan["cases"]
        for e in (engines(m) if four else ("go", "nginx"))
        for i in range(plan["repeat"])
    }
    if (
        plan["schema"] not in (1, 2)
        or not expected
        or len(hosts) != 1
        or len(rows) != len(expected)
        or expected != {(r["mode"], r["engine"], r["trial"]) for r in rows}
    ):
        raise ValueError(f"Incomplete or incompatible run in {folder}")
    for row in rows:
        if (
            row["clients"] != plan["cases"][row["mode"]]
            or not math.isfinite(row["elapsed"])
            or row["elapsed"] <= 0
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


def record_path(root, name):
    if not re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9_-]*", name):
        raise ValueError(
            "Use a record name with letters, digits, underscores or hyphens"
        )
    dest = root / name
    if dest.exists():
        raise ValueError(f"Record already exists at {dest}")
    return dest


def record(folder, root, name, baseline=None):
    dest = record_path(root, name)
    dest.mkdir(parents=True)
    try:
        for file in ("plan.json", "samples.jsonl"):
            shutil.copyfile(folder / file, dest / file)
        if not render(dest):
            raise ValueError("Cannot promote a failed run to a baseline")
        if baseline:
            render(dest, baseline)
            started = json.loads((baseline / "plan.json").read_text())["started"]
            (dest / "baseline.txt").write_text(started + "\n")
    except BaseException:
        shutil.rmtree(dest)
        raise
    return dest


def check_plan(plan, prev):
    if plan.get("controls") != prev.get("controls"):
        raise ValueError(
            "Use matching trials and pinned proxies. Record a new baseline for this lineup."
        )
    if prev["workload"] != plan["workload"]:
        raise ValueError(
            "The driver or workload configuration changed. Use --report to replay "
            "the saved run, or record a fresh baseline without --compare."
        )
    if any(prev[k] != plan[k] for k in ("seconds", "repeat", "image", "cases")) or list(
        prev["cases"]
    ) != list(plan["cases"]):
        raise ValueError("Use matching trials, workloads, duration and image")


def measurement(items, field):
    """Keep table labels and chart lengths in the same units before rounding."""
    if field == "rate":
        key = "verified" if items[0]["mode"].startswith("hold") else "rate"
        return median(r[key] for r in items)
    if field == "peak_bytes":
        return max(r[field] for r in items) / 1048576
    if field == "cpu_seconds":
        return median(r[field] * 1e6 / r["verified"] for r in items)
    return median(r[field] for r in items) / 1000


def cell(items, field):
    if not items:
        return "N/A"
    if field == "errors":
        return f"{sum(r['errors'] for r in items):,}"
    if not all(map(passed, items)):
        return "FAIL"
    digits = 0 if field == "rate" else 2
    return f"{measurement(items, field):,.{digits}f}"


def tables(plan, rows):
    groups = group(rows)
    for title, field in (
        ("Verified operations per second", "rate"),
        ("Total errors", "errors"),
        ("p99 latency in milliseconds", "p99_us"),
        ("Peak memory in MiB", "peak_bytes"),
        ("CPU microseconds per verified operation", "cpu_seconds"),
    ):
        table = [["Workload", *NAMES.values()]]
        for mode in plan["cases"]:
            table.append(
                [mode, *(cell(groups.get((mode, engine)), field) for engine in NAMES)]
            )
        yield title, table


def matrix(plan, rows):
    if plan.get("runtime") == "go":
        variant = "default image"
    elif plan["native"]:
        variant = "pooled" if plan["pooled"] else "standard"
    else:
        variant = "standalone lab"
    notes = [f"GoForj build: **{variant}**."]
    if "http" in plan["cases"]:
        notes.append(
            "HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others)."
            if plan["native"]
            else "HTTP verifies cleartext forwarding."
        )
    if any(m.startswith("hold") for m in plan["cases"]):
        notes.append("Idle rows show verified connections after the wait.")
    if any("caddy" not in engines(mode) for mode in plan["cases"]):
        notes.append("N/A marks raw TCP and UDP workloads unavailable in stock Caddy.")
    if not all(map(passed, rows)):
        notes.append(
            "**FAIL** marks failed verification. See the trial medians for counts and observed rates."
        )
    lines = [" ".join(notes), ""]
    for title, table in tables(plan, rows):
        lines += [
            "## " + title,
            "",
            "| " + " | ".join(table[0]) + " |",
            "|---|---:|---:|---:|---:|",
        ]
        lines.extend("| " + " | ".join(row) + " |" for row in table[1:])
        lines.append("")
    lines += ["## Proxy images", ""]
    if plan["native"]:
        lines.append(f"- GoForj: `{plan['native_image']}`")
    for key, image in plan["controls"].items():
        lines.append(f"- {NAMES[key]}: `{image}`")
    return lines + ["", "## Trial medians", ""]


def print_tables(plan, rows):
    if any(m.startswith("hold") for m in plan["cases"]):
        print("Idle rows show verified connections after the wait.")
    for title, table in tables(plan, rows):
        print("\n" + title)
        widths = [max(map(len, col)) for col in zip(*table, strict=True)]
        for row in table:
            print(
                "  ".join(
                    value.rjust(width) if i else value.ljust(width)
                    for i, (value, width) in enumerate(zip(row, widths, strict=True))
                )
            )
    print()


def summary(rows):
    lines = [
        "## Go compared with NGINX",
        "",
        "Rates count verified operations per second. Idle tests show connections verified after the wait. A positive rate difference favors Go.",
        "",
        "| Workload | Go | NGINX | Rate difference | Go p99 ms | NGINX p99 ms | Go peak MiB | NGINX peak MiB |",
        "|---|---:|---:|---:|---:|---:|---:|---:|",
    ]
    groups = group(rows)
    for mode in dict.fromkeys(r["mode"] for r in rows):
        go, nginx = (groups[mode, engine] for engine in ("go", "nginx"))
        idle = mode.startswith("hold")
        field = "verified" if idle else "rate"
        a, b = [median(r[field] for r in items) for items in (go, nginx)]
        delta = f"{a / b - 1:+.1%}" if b and not idle else ""
        if not all(map(passed, go + nginx)):
            delta = "FAIL"
        p, q = [median(r["p99_us"] for r in items) / 1000 for items in (go, nginx)]
        x, y = [max(r["peak_bytes"] for r in items) / 1048576 for items in (go, nginx)]
        lines.append(
            f"| {mode} | {a:,.0f} | {b:,.0f} | {delta} | {p:.2f} | {q:.2f} | {x:.1f} | {y:.1f} |"
        )
    return lines + ["", "## Trial medians", ""]


def detail(key, items, prior):
    mode, engine = key

    def mid(field):
        return median(r[field] for r in items)

    good = all(map(passed, items))
    change = ""
    if prior:

        def delta(field, fn=median):
            old = fn(r[field] for r in prior[key])
            new = fn(r[field] for r in items)
            return f"{new / old - 1:+.1%}" if good and old else ""

        speed = "" if mode.startswith("hold") else delta("rate")
        change = f" {speed} | {delta('p99_us')} | {delta('peak_bytes', max)} |"
    rate = f"{mid('rate'):,.0f}" if not mode.startswith("hold") else "idle"
    event = f"{mid('first_p99_us') / 1000:.2f}" if mode == "events" else ""
    errors = sum(r["errors"] for r in items)
    peak = max(r["peak_bytes"] for r in items) / 1048576
    status = "" if good else " FAIL"
    return f"| {mode} | {engine} | {items[0]['clients']} | {rate} | {mid('p50_us') / 1000:.2f} | {mid('p99_us') / 1000:.2f} | {event} | {peak:.1f} | {errors}{status} |{change}"


def cpu_breakdown(rows):
    if not all(
        "user_cpu_seconds" in row and "system_cpu_seconds" in row for row in rows
    ):
        return []
    lines = [
        "",
        "## Proxy CPU per verified operation",
        "",
        "Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.",
        "",
        "| Workload | Proxy | User µs | Kernel µs |",
        "|---|---|---:|---:|",
    ]
    for (mode, engine), items in group(rows).items():
        if not all(map(passed, items)):
            lines.append(f"| {mode} | {engine} | FAIL | FAIL |")
            continue
        user, system = (
            median(row[field] * 1e6 / row["verified"] for row in items)
            for field in ("user_cpu_seconds", "system_cpu_seconds")
        )
        lines.append(f"| {mode} | {engine} | {user:.2f} | {system:.2f} |")
    return lines


def profiles(rows, baseline=None):
    lines = [
        "",
        "## Go proxy profiles",
        "",
        (
            "Counters cover the timed interval after warmup, including profiling overhead. "
            "Linux syscr and syscw count read and write calls and omit some socket operations. "
            "Only Go runs with CPU sampling, so use an unprofiled run for throughput comparisons."
        ),
        "",
        ("| Run " if baseline else "")
        + "| Case | Trial | Allocs/op | B/op | GC cycles | GC CPU ms | Pause ms | syscr/op | syscw/op |",
        ("|---" if baseline else "") + "|---|---:|---:|---:|---:|---:|---:|---:|---:|",
    ]
    runs = (
        [("| Baseline ", baseline), ("| Current ", rows)] if baseline else [("", rows)]
    )
    for prefix, samples in runs:
        for row in samples:
            if row["engine"] != "go":
                continue
            count = row["verified"]
            if not count:
                lines.append(
                    f"{prefix}| {row['mode']} | {row['trial']} | FAIL | | | | | | |"
                )
                continue
            lines.append(
                f"{prefix}| {row['mode']} | {row['trial']} | {row['proxy_allocs'] / count:.5f} | "
                f"{row['proxy_bytes'] / count:.2f} | {row['gc_cycles']} | "
                f"{row['gc_cpu_seconds'] * 1000:.2f} | {row['pause_ns'] / 1e6:.3f} | "
                f"{row['syscr'] / count:.2f} | {row['syscw'] / count:.2f} |"
            )
    if any("heap_alloc" in row for row in rows):
        lines += [
            "",
            "### Go memory snapshot",
            "",
            "The probe forces a GC about 250 ms into the run. Values are MiB and include profiling overhead. Heap spans include live objects. The runtime total includes heap spans, stacks and other Go memory (Sys minus HeapReleased). These numbers overlap and differ from container peak memory.",
            "",
            ("| Run " if baseline else "")
            + "| Case | Trial | Live heap | Heap spans | Stacks | Runtime total |",
            ("|---" if baseline else "") + "|---|---:|---:|---:|---:|---:|",
        ]
        for prefix, samples in runs:
            for row in samples:
                if row["engine"] == "go":
                    values = " | ".join(
                        f"{row[k] / 2**20:.2f}"
                        for k in (
                            "heap_alloc",
                            "heap_inuse",
                            "stack_inuse",
                            "runtime_bytes",
                        )
                    )
                    lines.append(
                        f"{prefix}| {row['mode']} | {row['trial']} | {values} |"
                    )
    return lines


def render(folder, baseline=None, *, display=False):
    plan, host, rows = load(folder)
    prior = {}
    if baseline:
        prev, machine, data = load(baseline)
        check_plan(plan, prev)
        if machine != host:
            raise ValueError("Use matching host metadata")
        if not all(map(passed, data)):
            raise ValueError("Baseline contains failed samples")
        prior = group(data)
    fields = list(dict.fromkeys(key for row in rows for key in row if key != "kind"))
    with (folder / "results.csv").open("w") as f:
        writer = csv.DictWriter(f, fields, extrasaction="ignore", lineterminator="\n")
        writer.writeheader()
        writer.writerows(rows)
    lines = [
        "# Ingress benchmark",
        "",
        f"Run {plan['started']} at `{plan['commit']}`"
        + (" with local changes." if plan["dirty"] else "."),
        f"{host['arch']}, {host['cpus']} host CPUs, Docker {host['docker']}. Each proxy uses two CPUs.",
        f"Trials per proxy: {plan['repeat']}. Timed workloads run for {plan['seconds']} s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.",
        "",
    ]
    if plan["schema"] == 2:
        lines += matrix(plan, rows)
        if display:
            print_tables(plan, rows)
    elif plan.get("native"):
        lines += [
            f"Native Go image ({'pooled' if plan.get('pooled') else 'standard'}) `{plan['native_image']}` against the pinned NGINX lab configuration. HTTP measures verified redirects to HTTPS.",
            "",
        ]
    if plan["schema"] == 1:
        lines += summary(rows)
    if prior:
        lines += [
            f"Changes compare each proxy to its own results from {prev['started']}. Lower p99 and peak memory are better.",
            "",
        ]
    lines += [
        "| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors |"
        + (" Rate change | p99 change | Peak change |" if prior else ""),
        "|---|---|---:|---:|---:|---:|---:|---:|---:|"
        + ("---:|---:|---:|" if prior else ""),
    ]
    for key, items in group(rows).items():
        lines.append(detail(key, items, prior))
    lines += cpu_breakdown(rows)
    if plan.get("profile"):
        lines += profiles(rows, data if prior else None)
    (folder / ("comparison.md" if prior else "report.md")).write_text(
        "\n".join(lines) + "\n"
    )
    return all(map(passed, rows))
