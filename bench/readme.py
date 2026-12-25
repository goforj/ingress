"""Build the README tables and SVG charts from the same four-proxy reports."""

from pathlib import Path

import charts
import report
from proxies import NAMES

ROOT = Path(__file__).resolve().parent
README = ROOT.parent / "README.md"
IMAGES = ROOT.parent / "docs" / "images"
START = "<!-- benchmarks:start -->"
END = "<!-- benchmarks:end -->"


def row(label, cells):
    return "| " + " | ".join([label, *cells]) + " |"


def table(heading, cases, field="rate"):
    lines = [row(heading, NAMES.values()), "|---|---:|---:|---:|---:|"]
    for label, groups, mode in cases:
        values = [report.cell(groups.get((mode, key)), field) for key in NAMES]
        lines.append(row(label, values))
    return "\n".join(lines)


def details(cases):
    """Keep each table in a single unit so narrow screens never split a result."""
    lines = ["<details>", "<summary>Latency, CPU time and peak memory</summary>", ""]
    for field, label in (
        ("p99_us", "p99 latency (ms)"),
        ("cpu_seconds", "CPU per request (µs)"),
        ("peak_bytes", "Peak memory (MiB)"),
    ):
        lines += [table(label, cases, field), ""]
    return "\n".join([*lines, "</details>"])


def confirmations():
    """Keep the headline runs on one clean build, workload and proxy lineup."""
    base, host, samples = report.load(ROOT / "records/tls-api-stable")
    if not base["pooled"] or base["dirty"] or not all(map(report.passed, samples)):
        raise ValueError("Use a clean, verified pooled run for the README")
    redirects = []
    for clients in (4, 64, 512):
        record = f"records/redirect-{clients}-stable"
        plan, machine, rows = report.load(ROOT / record)
        if (
            machine != host
            or plan["dirty"]
            or plan["cases"] != {"http": clients}
            or not all(map(report.passed, rows))
            or any(
                plan[key] != base[key]
                for key in ("controls", "pooled", "native_image", "workload")
            )
        ):
            raise ValueError(f"Inconsistent redirect comparison in {record}")
        label = f"[{clients} clients](bench/{record}/comparison.md)"
        redirects.append((label, report.group(rows), "http"))
    return base, report.group(samples), redirects


def figures(plan, groups, redirects):
    api, tls = plan["cases"]["api"], plan["cases"]["tls"]
    comparisons = {
        "throughput": (
            "Verified requests per second with two CPUs per proxy",
            "Requests/s",
            "Higher is better",
            [
                charts.column(
                    "HTTP redirects", "512 clients", redirects[-1][1], "http", "rate"
                ),
                charts.column("Mixed API", f"{api} clients", groups, "api", "rate"),
                charts.column("HTTPS · 1 KiB", f"{tls} clients", groups, "tls", "rate"),
            ],
        ),
        "mixed-api": (
            f"Mixed API latency and resource use with {api} clients",
            "Mixed API",
            "Lower is better",
            [
                charts.column("p99 latency", "Milliseconds", groups, "api", "p99_us"),
                charts.column(
                    "CPU / request", "Microseconds", groups, "api", "cpu_seconds"
                ),
                charts.column("Peak memory", "MiB", groups, "api", "peak_bytes"),
            ],
        ),
    }
    return {
        IMAGES / f"{name}{suffix}.svg": charts.chart(*spec, compact=bool(suffix))
        for name, spec in comparisons.items()
        for suffix in ("", "-compact")
    }


def snapshot(plan, groups, redirects):
    api, tls = plan["cases"]["api"], plan["cases"]["tls"]
    workloads = [
        (f"Mixed API, {api} clients", groups, "api"),
        (f"HTTPS, {tls} clients", groups, "tls"),
    ]
    _, _, samples = report.load(ROOT / "observations/runtime-sweep")
    sweep = report.group(samples)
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
        "hold": "Idle connections (count)",
    }
    errors = report.cell(sweep["udp", "traefik"], "errors")
    return "\n\n".join(
        [
            "### Mixed API and persistent HTTPS",
            f"The mixed API test cycled through two GETs, a 4 KiB POST and a request for a missing resource. The HTTPS test fetched 1 KiB responses over persistent TLS 1.3 connections. Both used HTTP/1.1. The [two {plan['seconds']}-second trials](bench/records/tls-api-stable/report.md) ran in opposite proxy orders.",
            table("Requests/s", workloads),
            f"With {api} API clients, GoForj served the most requests per second and used the least CPU time per request. NGINX had the lowest p99 latency and peak memory.",
            """<picture>
  <source media="(max-width: 600px)" srcset="docs/images/mixed-api-compact.svg">
  <img src="docs/images/mixed-api.svg" alt="Mixed API latency, CPU time and memory for pooled GoForj, Traefik, Caddy and NGINX. The tables below give all the values.">
</picture>""",
            details(workloads),
            "### HTTP redirects with the pooled listener",
            "NGINX led at four clients. GoForj led at 64 and 512. The client checked the HTTPS destination and response code for every GET. Traefik returned 301 and the other proxies returned 308.",
            table("Redirects/s", redirects),
            "Select a client count to compare [shared workers](bench/README.md#shared-redirect-workers) with the earlier implementation. The four-client run used two four-second trials. The other runs used four eight-second trials each.",
            details(redirects),
            "### Complete workload sweep",
            "This [separate run](bench/observations/runtime-sweep/report.md) used an earlier working tree with local changes. GoForj passed all ten workloads. Rates are medians of two trials. The last row counts connections that still responded after the idle interval.",
            table(
                "Operations/s", [(label, sweep, mode) for mode, label in labels.items()]
            ),
            f"Stock Caddy has no raw TCP or UDP listener. Traefik had {errors} UDP verification errors, so its rate is marked **FAIL**. [Raw samples](bench/observations/runtime-sweep/samples.jsonl) · [CSV](bench/observations/runtime-sweep/results.csv)",
        ]
    )


def artifacts():
    plan, groups, redirects = confirmations()
    before, rest = README.read_text().split(START)
    _, after = rest.split(END)
    section = snapshot(plan, groups, redirects)
    return {
        README: before + START + "\n\n" + section + "\n\n" + END + after,
        **figures(plan, groups, redirects),
    }


if __name__ == "__main__":
    for path, content in artifacts().items():
        path.write_text(content)
