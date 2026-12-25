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
    lines = [row("Workload", NAMES.values()), divider]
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
        "### HTTP redirects with the pooled listener",
        "",
        "In a separate [before and after comparison](bench/records/redirect-pooled/comparison.md), 64 clients requested `GET /` over persistent connections. Each proxy ran twice for five seconds per trial. The client checked the redirect status and HTTPS destination. Requests with query strings or escaped paths still use the standard redirect handler.",
        "",
        row("Redirects per second", NAMES.values()),
        divider,
    ]
    for label, record in (("Before", "redirect-before"), ("After", "redirect-pooled")):
        _, _, redirects = report.load(ROOT / "records" / record)
        results = report.group(redirects)
        lines.append(
            row(label, [report.cell(results["http", key], "rate") for key in NAMES])
        )
    return "\n".join(lines)


def refreshed():
    before, rest = README.read_text().split(START)
    _, after = rest.split(END)
    return before + START + "\n\n" + snapshot() + "\n\n" + END + after


if __name__ == "__main__":
    README.write_text(refreshed())
