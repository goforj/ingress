"""Refresh the README snapshot from the same samples as the four-proxy report."""

from pathlib import Path

import report
from proxies import NAMES

ROOT = Path(__file__).resolve().parent
README = ROOT.parent / "README.md"
START = "<!-- benchmarks:start -->"
END = "<!-- benchmarks:end -->"


def row(label, cells):
    return "| " + " | ".join([label, *cells]) + " |"


def recorded_rates(record, mode, label):
    _, _, samples = report.load(ROOT / "records" / record)
    groups = report.group(samples)
    return row(label, [report.cell(groups[mode, key], "rate") for key in NAMES])


def metrics(groups, mode, label, rate_unit):
    for field, unit in (
        ("rate", rate_unit),
        ("p99_us", "p99 (ms)"),
        ("peak_bytes", "peak memory (MiB)"),
    ):
        yield row(
            f"{label}, {unit}", [report.cell(groups[mode, key], field) for key in NAMES]
        )


def snapshot():
    plan, _, samples = report.load(ROOT / "observations/four-proxy")
    groups = report.group(samples)
    labels = {
        "tls": "HTTPS, 1 KiB",
        "api": "Mixed API",
        "upload": "Upload, 1 MiB",
        "download": "Download, 1 MiB",
        "events": "Event streams",
        "churn": "Fresh TLS connections",
        "http": "HTTP redirects",
        "tcp": "TCP relay",
        "udp": "UDP echoes",
    }
    divider = "|---|---:|---:|---:|---:|"
    latest_plan, _, latest = report.load(ROOT / "records/tls-api-stable")
    lines = [
        "### Mixed API and persistent HTTPS",
        "",
        "GoForj hands the buffered response body to the client writer without copying it. Large downloads and event streams use a separate streaming path. The [buffer comparison](bench/records/response-swap/comparison.md) includes all four workloads. These [confirmation results](bench/records/tls-api-stable/comparison.md) use committed source with a clean working tree.",
        "",
        f"Each proxy served {latest_plan['cases']['api']} mixed API clients and {latest_plan['cases']['tls']} HTTPS clients in separate workloads. The two {latest_plan['seconds']}-second trials ran in opposite proxy orders. Rates and p99 latencies are medians. Memory is the highest sample across both trials.",
        "",
        row("Metric", NAMES.values()),
        divider,
    ]
    current = report.group(latest)
    for mode, name in (("api", "Mixed API"), ("tls", "HTTPS, 1 KiB")):
        lines.extend(metrics(current, mode, name, "requests/s"))
    lines += [
        "",
        "NGINX retained lower p99 latency and peak memory in both workloads. Persistent HTTPS throughput was nearly equal.",
    ]
    capacity, _, samples_2k = report.load(ROOT / "records/tls2k-wait")
    _, _, busy = report.load(ROOT / "observations/tls2k-busy")
    lines += [
        "",
        "### 2,000 active HTTPS clients",
        "",
        f"Each client requested another 1 KiB response as soon as the previous request finished. The [two {capacity['seconds']}-second trials](bench/records/tls2k-wait/report.md) used persistent TLS 1.3 connections.",
        "",
        "GoForj rejected requests in the [first run](bench/observations/tls2k-busy/report.md) when all 1,024 upstream connections were busy. The pooled proxy now waits up to 250 ms for a free connection. Errors are totals across both trials. The table excludes rates from the failed run because clients stopped after their first error.",
        "",
        row("Metric", NAMES.values()),
        divider,
    ]
    for label, trial in (("Errors before", busy), ("Errors after", samples_2k)):
        grouped = report.group(trial)
        lines.append(
            row(label, [report.cell(grouped["tls2k", key], "errors") for key in NAMES])
        )
    lines.extend(metrics(report.group(samples_2k), "tls2k", "After", "requests/s"))
    lines += [
        "",
        "NGINX retained lower p99 latency and peak memory at 2,000 clients.",
        "",
        "### Original comparison in operations per second",
        "",
        "This run predates the header, redirect and buffer changes. The table shows medians from two trials in opposite proxy orders. Timed workloads ran for three seconds per trial. The fresh TLS test opened 15,000 connections per trial.",
        "",
        row("Workload", NAMES.values()),
        divider,
    ]
    for mode, label in labels.items():
        values = []
        for engine in NAMES:
            items = groups.get((mode, engine))
            value = report.cell(items, "rate")
            if value == "FAIL":
                value = f"FAIL ({report.cell(items, 'errors')} errors)"
            values.append(value)
        lines.append(row(label, values))
    lines += [
        "",
        "Stock Caddy has no raw TCP or UDP listener. The UDP test uses 256 clients and a 250 ms deadline. FAIL marks a workload that failed verification in at least one trial.",
        "",
        "### Persistent HTTPS",
        "",
        f"The client used {plan['cases']['tls']} persistent TLS 1.3 connections to fetch 1 KiB responses over HTTP/1.1. Lower values are better.",
        "",
        row("Metric", NAMES.values()),
        divider,
    ]
    for label, field in (
        ("p99 latency (ms)", "p99_us"),
        ("Peak memory (MiB)", "peak_bytes"),
        ("CPU per request (µs)", "cpu_seconds"),
    ):
        lines.append(
            row(label, [report.cell(groups["tls", key], field) for key in NAMES])
        )
    lines += [
        "",
        "[Original report and image digests](bench/observations/four-proxy/report.md) · [Raw samples](bench/observations/four-proxy/samples.jsonl) · [Download CSV](bench/observations/four-proxy/results.csv)",
        "",
        "### HTTP redirects with the pooled listener",
        "",
        "On Linux, GoForj uses the full fasthttp server for up to two open connections per Go processor. Additional connections share a parser and response buffers per worker for complete GET redirects to registered hosts. Split requests, pipelining, bodies and certificate challenges use the full server. Both paths check current routes and retain the configured header limit.",
        "",
        "Each cell shows **redirects/s, p99 latency (ms) and peak memory (MiB)**. The client checked the status and HTTPS destination for `GET /`. Each proxy had two CPUs. The 64-client and 512-client runs used clean baselines and four eight-second trials. The four-client check used two four-second trials. All runs alternated proxy order.",
        "",
        row("Persistent clients", NAMES.values()),
        divider,
    ]
    for clients in (4, 64, 512):
        baseline = "recycle" if clients == 4 else "clean"
        for variant, label in ((baseline, "Before"), ("stable", "Shared workers")):
            record = f"redirect-{clients}-{variant}"
            _, _, samples = report.load(ROOT / "records" / record)
            groups = report.group(samples)
            cells = []
            for key in NAMES:
                runs = groups["http", key]
                cells.append(
                    " / ".join(
                        report.cell(runs, field)
                        for field in ("rate", "p99_us", "peak_bytes")
                    )
                )
            document = "report.md" if variant == baseline else "comparison.md"
            lines.append(row(f"[{clients}, {label}](bench/records/{record}/{document})", cells))
    lines += [
        "",
        "The shared-worker confirmations use committed source with a clean working tree. NGINX remained faster at four clients and used less peak memory at every client count.",
        "",
        "[Reproduce the worker comparison](bench/README.md#shared-redirect-workers) · [TLS/API confirmation](bench/records/tls-api-stable/comparison.md) · [TLS/API idle-wait check](bench/records/tls-api-runtime-poller/comparison.md) · [Earlier writer reuse](bench/records/redirect-512-recycle/comparison.md) · [Profile memory under load](bench/README.md#profile-memory-under-load)",
        "",
        "### Complete workload sweep",
        "",
        "The [complete two-trial sweep](bench/observations/runtime-sweep/report.md) verified every GoForj operation, including transfers, event streams, fresh TLS connections, raw relays and 10,000 idle connections. Timed cases ran for five seconds per trial. Each cell shows verified operations per second, except the idle row, which shows verified connections.",
        "",
        "Traefik's UDP control had 541 verification errors. FAIL retains that failure in the table. Stock Caddy has no raw TCP or UDP listener.",
        "",
        row("Workload", NAMES.values()),
        divider,
    ]
    _, _, full_samples = report.load(ROOT / "observations/runtime-sweep")
    full = report.group(full_samples)
    for mode, label in [*labels.items(), ("hold", "10,000 idle connections")]:
        cells = []
        for key in NAMES:
            items = full.get((mode, key))
            value = report.cell(items, "rate")
            if value == "FAIL":
                value = f"FAIL ({report.cell(items, 'errors')} errors)"
            cells.append(value)
        lines.append(row(label, cells))
    lines += [
        "",
        "### Mixed API and HTTPS with a larger upstream buffer",
        "",
        "With an 8 KiB pooled buffer, GoForj sent the 4 KiB test payload and its headers in one upstream write. One in four mixed API requests sends this POST. The other proxies kept the same settings. The HTTPS workload uses only GET requests.",
        "",
        "Each row shows the median of two five-second trials. See the [latency, CPU and memory comparison](bench/records/forward-8k/comparison.md) and the separate [write counters](bench/records/api-writes-8k/comparison.md).",
        "",
        row("Requests per second", NAMES.values()),
        divider,
    ]
    for mode, workload in (("api", "Mixed API"), ("tls", "HTTPS, 1 KiB")):
        for record, size in (("forward-before", 4), ("forward-8k", 8)):
            lines.append(
                recorded_rates(record, mode, f"{workload} ({size} KiB buffer)")
            )
    return "\n".join(lines)


def refreshed():
    before, rest = README.read_text().split(START)
    _, after = rest.split(END)
    return before + START + "\n\n" + snapshot() + "\n\n" + END + after


if __name__ == "__main__":
    README.write_text(refreshed())
