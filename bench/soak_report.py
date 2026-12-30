"""Replay a paced ingress soak from the saved plan and per-minute samples."""

import argparse
import gzip
import json
import shutil
import sys
import time
from datetime import datetime
from pathlib import Path
from statistics import median

import charts
from report import record_path

ARCHIVE = Path(__file__).resolve().parent / "soaks"
GO = ("native", "pooled", "go")
ENGINES = ("native", "pooled", "traefik", "caddy", "nginx")
CURRENT_ENGINES = ("go", "traefik", "caddy", "nginx")
LABELS = ("GoForj native", "GoForj pooled", "Traefik", "Caddy", "NGINX")
INTERVAL = 5


def engines(plan):
    """Select the saved image layout so historical five-image runs still replay."""
    return CURRENT_ENGINES if "go" in plan["images"] else ENGINES


def labels(names):
    """Keep historical runtime names while naming the current image GoForj."""
    return tuple({"go": "GoForj", **dict(zip(ENGINES, LABELS))}[name] for name in names)


def samples(folder):
    source = folder / "samples.jsonl"
    if source.exists():
        return source.read_bytes()
    return gzip.decompress((folder / "samples.jsonl.gz").read_bytes())


def load(folder, progress=False):
    """Only an explicit live preview may omit trailing minutes."""
    plan = json.loads((folder / "plan.json").read_text())
    minutes = plan["minutes"]
    names = engines(plan)
    if (
        not 1 <= minutes <= 1440
        or set(plan["image_ids"]) != set(names)
        or len(set(plan["image_ids"].values())) != len(names)
        or set(plan["images"]) != set(names)
    ):
        raise ValueError("Expected distinct proxy images and 1 to 1440 minutes")
    data = samples(folder)
    if progress:
        data = data[: data.rfind(b"\n") + 1]
    lines = data.splitlines()
    n = len(names)
    if progress and len(lines) < (minutes + 1) * n:
        lines = lines[: len(lines) // n * n]
    if (
        len(lines) < 2 * n
        or len(lines) > (minutes + 1) * n
        or (not progress and len(lines) != (minutes + 1) * n)
    ):
        raise ValueError(
            f"Expected startup plus {minutes} complete minutes for all proxies"
        )
    series = {e: [] for e in names}
    for i, line in enumerate(lines):
        row = json.loads(line)
        minute, position = divmod(i, n)
        engine = names[position]
        offset = row["time"] - (plan["start"] + minute * 60)
        if (
            row["engine"] != engine
            or row["minute"] != minute
            or not 0 <= offset < 60
            or (minute and row["cpu_us"] < series[engine][-1]["cpu_us"])
            or bool(row.get("traffic")) != bool(minute)
        ):
            raise ValueError(
                f"Missing or inconsistent {engine} sample at minute {minute}"
            )
        series[engine].append(row)
    return plan, series


def schedule(engine, minute):
    """Match the steady, burst and route-observation schedule in soak.go."""
    modes = {
        "api": 2400,
        "fresh": 30,
        "events": 30,
        "redirect301" if engine == "traefik" else "redirect": 300,
    }
    if engine != "caddy":
        modes.update(tcp=300, udp=300)
    cycle, offset = divmod(minute - 1, INTERVAL)
    if offset == 0:
        modes["burst"] = 3200
    if engine in GO:
        old, new = ("h2_green", "h2_blue") if cycle % 2 else ("h2_blue", "h2_green")
        if offset == 0:
            modes[old] = 25
            modes[new] = 35
        else:
            modes[new] = 60
    return modes


def memory_window(minutes):
    """Use separate opening and closing samples for short runs when possible."""
    return min(60, max(1, minutes // 2))


def memory_values(values, window):
    """Keep the mobile summary and full report on the same minute samples."""
    stats = median(values[:window]), median(values[-window:]), max(values)
    return tuple(f"{v:.2f}" for v in stats)


def summarize(engine, rows):
    """Reject missing workloads, silent route failures and expired certificates."""
    errors = checks = switches = renewals = verified = scheduled = 0
    previous = 0
    problems = []
    for row in rows:
        minute = row["minute"]
        if engine in GO:
            if row.get("certificate_error") or not row.get("expires"):
                checks += 1
            else:
                expires = datetime.strptime(
                    row["expires"], "%Y-%m-%dT%H:%M:%S%z"
                ).timestamp()
                if expires <= row["time"] or expires < previous:
                    checks += 1
                if previous and expires > previous:
                    renewals += 1
                previous = expires
        if not minute:
            continue
        traffic = row["traffic"]
        observed = set()
        for mode, entry in traffic.items():
            if (
                entry["verified"] < 0
                or entry["errors"] < 0
                or not 0 <= entry["p99_us"] <= entry["max_us"]
            ):
                raise ValueError(f"Invalid {engine} {mode} counters at minute {minute}")
            errors += entry["errors"]
            verified += entry["verified"]
            if entry["verified"]:
                observed.add(mode)
        target = schedule(engine, minute)
        scheduled += sum(target.values())
        if target.keys() != observed:
            problems.append(minute)
        if (minute - 1) % INTERVAL == 0 and {"h2_blue", "h2_green"} <= observed:
            switches += 1
    samples = rows[1:]
    minutes = len(samples)
    window = memory_window(minutes)
    first, last = rows[0], rows[-1]
    avg_cpu = (
        (last["cpu_us"] - first["cpu_us"]) / (last["time"] - first["time"]) / 10000
    )
    opening, closing, peak = memory_values(
        [r["anon_bytes"] / 1048576 for r in samples], window
    )
    p99 = [
        r["traffic"]["api"]["p99_us"] / 1000
        for r in samples
        if r["traffic"].get("api", {}).get("verified")
    ]
    kills = max(r["oom_kills"] for r in rows)
    metrics = {
        "Verified exchanges": f"{verified:,}",
        "Verified share of schedule (%)": f"{100 * verified / scheduled:.3f}",
        "Traffic errors": f"{errors:,}",
        "Minutes with unexpected traffic": f"{len(problems):,}",
        "Failed certificate checks": f"{checks:,}" if engine in GO else "N/A",
        "Switches with both backends observed": f"{switches:,}"
        if engine in GO
        else "N/A",
        "Certificate expiry advances": f"{renewals:,}" if engine in GO else "N/A",
        "Out-of-memory kills": str(kills),
        "API p99, median minute (ms)": f"{median(p99):.2f}" if p99 else "N/A",
        "API p99, worst minute (ms)": f"{max(p99):.2f}" if p99 else "N/A",
        "CPU use (% of one core)": f"{avg_cpu:.2f}",
        f"Anonymous memory, first {window} min (MiB)": opening,
        f"Anonymous memory, last {window} min (MiB)": closing,
        "Highest anonymous memory sample (MiB)": peak,
        "Highest total memory sample (MiB)": f"{max(r['memory_bytes'] for r in samples) / 1048576:.2f}",
        "Most open TCP connections": str(
            max(
                (r["tcp_sockets"] for r in samples if "tcp_sockets" in r), default="N/A"
            )
        ),
        "Most UDP sockets": str(
            max(
                (r["udp_sockets"] for r in samples if "udp_sockets" in r), default="N/A"
            )
        ),
    }
    notes = []
    if problems:
        notes.append(
            f"{engine} first missed a workload or served the wrong backend in minute {problems[0]}."
        )
    if engine in GO and minutes >= 15 and not renewals:
        notes.append(f"{engine} never served a renewed certificate.")
    return metrics, notes, not (errors or checks or notes or kills)


def table(data, names=ENGINES):
    lines = [
        "| Metric | " + " | ".join(labels(names)) + " |",
        "|---|" + "---:|" * len(names),
    ]
    for field in data[0]:
        lines.append(f"| {field} | " + " | ".join(col[field] for col in data) + " |")
    return "\n".join(lines)


def traffic_errors(series):
    """Locate affected minutes without copying raw socket addresses into the report."""
    rows = []
    for engine, label in zip(series, labels(series), strict=True):
        failures = {}
        for row in series[engine][1:]:
            for mode, entry in row["traffic"].items():
                if entry["errors"]:
                    failures.setdefault(mode, []).append(
                        (row["minute"], entry["errors"])
                    )
        for mode, counts in sorted(failures.items()):
            total = sum(count for _, count in counts)
            rows.append(
                f"| {label} | `{mode}` | {total:,} | {counts[0][0]} | {counts[-1][0]} |"
            )
    if not rows:
        return []
    return [
        "## Traffic errors",
        "The load client recorded these errors. Check `first_error` in the minute samples before attributing a failure to a proxy.",
        "| Target | Workload | Errors | First minute | Last minute |\n"
        "|---|---|---:|---:|---:|\n" + "\n".join(rows),
    ]


def report(plan, series):
    names = engines(plan)
    minutes = len(series[names[0]]) - 1
    live = minutes != plan["minutes"]
    numbers = []
    notes = []
    passed = True
    for engine in names:
        stats, issues, ok = summarize(engine, series[engine])
        numbers.append(stats)
        notes.extend(issues)
        passed &= ok
    state = "In progress" if live else "Completed with all checks passing"
    if not passed:
        state = "Issues detected"
    start = time.strftime("%Y-%m-%d %H:%M", time.gmtime(plan["start"]))
    duration = (
        "1 minute"
        if plan["minutes"] == 1
        else f"{minutes:,} of {plan['minutes']:,} minutes"
    )
    current = names == CURRENT_ENGINES
    count = "four" if current else "five"
    live_proxy = "GoForj" if current else "the Go images"
    switch_target = "GoForj" if current else "both Go images"
    text = [
        "# Ingress soak test",
        f"**{state}.** {duration} from {start} UTC on Linux {plan['arch']}, Docker {plan['docker']}.",
        f"These clients sent traffic at fixed rates. All {count} proxies ran concurrently, each with one CPU and 256 MiB. Stock Caddy skipped the raw TCP and UDP checks. Only {live_proxy} exercised HTTP/2 route switches and short-lived ACME certificates. Totals reflect those differences.",
        table(numbers, names),
        *notes,
        f"Each five-minute cycle included a ten-second burst and an upstream switch on {switch_target}. A switch window must include both backend names. Each later minute must show only the selected name. A certificate renewal counts when the live certificate has a later expiry.",
        "Memory and socket figures are minute samples. The opening and closing memory figures are medians. CPU includes management requests. API latency is the p99 of successful requests in each minute. The driver skips missed ticks when a reply runs late.",
        *traffic_errors(series),
    ]
    return "\n\n".join(text) + "\n", passed and not live


def artifacts(folder):
    """Recreate the report and both memory views from complete minute samples."""
    plan, series = load(folder)
    text, passed = report(plan, series)
    memory = {
        label: [row["anon_bytes"] / 1048576 for row in series[engine][1:]]
        for engine, label in zip(series, labels(series))
    }
    window = memory_window(plan["minutes"])
    summary = {name: memory_values(values, window) for name, values in memory.items()}
    raw = "samples.jsonl" if (folder / "samples.jsonl").exists() else "samples.jsonl.gz"
    text += (
        "\n## Memory over time\n\n"
        "<picture>\n"
        '  <source media="(max-width: 600px)" srcset="memory-compact.svg">\n'
        f'  <img src="memory.svg" alt="Anonymous memory in MiB for all {"four" if "go" in series else "five"} proxies, sampled once per minute.">\n'
        "</picture>\n\n"
        f"[Full timeline](memory.svg) · [Images and driver](plan.json) · [Minute samples]({raw})\n"
    )
    return {
        "report.md": text,
        "memory.svg": charts.memory_chart(memory),
        "memory-compact.svg": charts.memory_table(summary, window),
    }, passed


def save(folder):
    files, passed = artifacts(folder)
    for name, content in files.items():
        (folder / name).write_text(content)
    return files["report.md"], passed


def record(folder, name, *, failed=False):
    """Archive only the inputs needed for offline replay and their derived files."""
    root = ARCHIVE.with_name("observations") if failed else ARCHIVE
    dest = record_path(root, name)
    dest.mkdir(parents=True)
    try:
        shutil.copyfile(folder / "plan.json", dest / "plan.json")
        data = gzip.compress(samples(folder), mtime=0)
        (dest / "samples.jsonl.gz").write_bytes(data)
        text, passed = save(dest)
        if not passed and not failed:
            raise ValueError("Cannot record a failed soak")
        if passed and failed:
            raise ValueError("Use --record for a passing soak")
    except BaseException:
        shutil.rmtree(dest)
        raise
    return text


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folder", type=Path)
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument(
        "--progress",
        action="store_true",
        help="Show completed minutes from an ongoing run",
    )
    modes.add_argument(
        "--record", metavar="NAME", help="Save a passing run under bench/soaks/NAME"
    )
    modes.add_argument(
        "--save-failed",
        metavar="NAME",
        help="Save a complete failed run under bench/observations/NAME and exit 1",
    )
    args = parser.parse_args()
    try:
        if args.record is not None:
            content, passed = record(args.folder, args.record), True
        elif args.save_failed is not None:
            content, passed = record(args.folder, args.save_failed, failed=True), False
        else:
            content, passed = report(*load(args.folder, args.progress))
    except (KeyError, TypeError, ValueError, OSError, EOFError) as exc:
        parser.error(str(exc))
    sys.stdout.write(content)
    return 0 if passed else 1


if __name__ == "__main__":
    sys.exit(main())
