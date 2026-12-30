"""Build the benchmark tables and SVG charts from the same four-proxy reports."""

from pathlib import Path

import charts
import report
import soak_report
from proxies import NAMES

ROOT = Path(__file__).resolve().parent
README = ROOT.parent / "README.md"
RESULTS = ROOT.parent / "BENCHMARKS.md"
IMAGES = ROOT.parent / "docs" / "images"
GUIDE = ROOT / "README.md"
FEATURED = "records/unified"
BASELINE = "records/before-unified"
SWEEP = "observations/unified-workloads"
HISTORICAL_TRANSPORTS = "observations/pooled-sweep-486fcca"


def row(label, cells):
    return "| " + " | ".join([label, *cells]) + " |"


def cells(cases, field="rate"):
    """Use the same formatted measurements in the SVG and copyable tables."""
    return [
        [report.cell(groups.get((mode, key)), field) for key in NAMES]
        for _, groups, mode in cases
    ]


def table(heading, cases, field="rate"):
    lines = [row(heading, NAMES.values()), "|---|---:|---:|---:|---:|"]
    for (label, _, _), values in zip(cases, cells(cases, field), strict=True):
        lines.append(row(label, values))
    return "\n".join(lines)


def details(cases, heading, summary, method):
    """Keep each table in a single unit so narrow screens never split a result."""
    lines = [
        "<details>",
        f"<summary>{summary}</summary>",
        "",
        method,
        "",
        table(heading, cases),
        "",
    ]
    for field, label in (
        ("p99_us", "p99 latency (ms)"),
        ("cpu_seconds", "CPU per request (µs)"),
        ("peak_bytes", "Peak memory (MiB)"),
    ):
        lines += [table(label, cases, field), ""]
    return "\n".join([*lines, "</details>"])


def confirmations():
    """Require a matched comparison of two clean, unmodified Docker builds."""
    plan, host, samples = report.load(ROOT / FEATURED)
    previous, machine, before = report.load(ROOT / BASELINE)
    for source, rows in ((plan, samples), (previous, before)):
        if (
            source.get("runtime") != "go"
            or source.get("pooled")
            or source["dirty"]
            or source["profile"]
            or not source.get("native_image")
            or set(source["cases"]) != {"http", "tls", "api"}
            or not rows
            or not all(map(report.passed, rows))
        ):
            raise ValueError("Use a clean, verified release build for the README")
    report.check_plan(plan, previous)
    if machine != host or (ROOT / FEATURED / "baseline.txt").read_text().strip() != previous["started"]:
        raise ValueError("Use the recorded baseline on the same host")
    return plan, report.group(samples)


def figures(plan, groups):
    api, tls = plan["cases"]["api"], plan["cases"]["tls"]
    comparisons = {
        "throughput": (
            "Verified requests per second with two CPUs per proxy",
            "Requests/s",
            "Higher is better",
            [
                charts.column(
                    "HTTP redirects", f"{plan['cases']['http']} clients", groups, "http", "rate"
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


def snapshot(plan, groups):
    """Pair the copyable tables with phone-sized versions of the same cells."""
    api, tls = plan["cases"]["api"], plan["cases"]["tls"]
    workloads = [
        (f"Redirects, {plan['cases']['http']} clients", groups, "http"),
        (f"Mixed API, {api} clients", groups, "api"),
        (f"HTTPS, {tls} clients", groups, "tls"),
    ]
    full, _, samples = report.load(ROOT / SWEEP)
    sweep = report.group(samples)
    labels = {
        "tls": ("HTTPS", "HTTPS, 1 KiB"),
        "api": ("API", "Mixed API"),
        "upload": ("Upload", "Upload, 1 MiB"),
        "download": ("Download", "Download, 1 MiB"),
        "events": ("Events", "Event streams"),
        "churn": ("Fresh TLS", "Fresh TLS connections"),
        "http": ("Redirect", "HTTP redirects"),
        "tcp": ("TCP", "TCP relay"),
        "udp": ("UDP", "UDP echoes"),
        "hold": ("Idle", "Idle connections (count)"),
    }
    if (
        full["schema"] != 2
        or full["dirty"]
        or full.get("runtime") != "go"
        or full.get("pooled")
        or full["profile"]
        or any(full[key] != plan[key] for key in ("controls", "native_image", "workload"))
        or full["cases"].keys() != labels.keys()
    ):
        raise ValueError("Select a clean sweep of the same image and all ten workloads")
    cases = [(label, sweep, mode) for mode, (_, label) in labels.items()]
    verified = sum(all(map(report.passed, sweep[key, "go"])) for key in labels)
    source = full["commit"]
    section = "\n\n".join(
        [
            "### Request latency and resource use",
            f"The mixed API test ran {api} clients. Each client made two GETs, a 4 KiB POST and a request for a missing resource.",
            """<picture>
  <source media="(max-width: 600px)" srcset="docs/images/mixed-api-compact.svg">
  <img src="docs/images/mixed-api.svg" alt="Mixed API latency, CPU per request and peak memory. Exact values follow in the tables.">
</picture>""",
            details(
                workloads,
                "Requests/s",
                "Redirect, API and HTTPS rates, latency, CPU and memory",
                f"The [featured run](bench/{FEATURED}/report.md) used {plan['repeat']} trials of {plan['seconds']} seconds per proxy "
                f"and alternated their order. The HTTPS test used {tls} persistent HTTP/1.1 clients fetching 1 KiB replies over TLS 1.3. "
                "The redirect client verified the destination and status code (301 for Traefik, 308 for the others). "
                f"[Compact rate table](docs/images/requests.svg) · [Before and after](bench/{FEATURED}/comparison.md)",
            ),
            "### Complete workload sweep",
            f"The [Ingress build](https://github.com/goforj/ingress/commit/{source}) passed {verified} of {len(labels)} workloads "
            f"in a [separate run](bench/{SWEEP}/report.md) with {full['repeat']} trials per proxy. "
            "Bold marks the highest rate in each row. The last row counts connections that still responded after the idle interval.",
            """<picture>
  <source media="(max-width: 600px)" srcset="docs/images/workloads-compact.svg">
  <img src="docs/images/workloads.svg" alt="Verified operations per second and idle connections for GoForj, Traefik, Caddy and NGINX across ten workloads.">
</picture>""",
            "N/A means stock Caddy lacks a TCP or UDP listener. FAIL means at least one trial failed verification.",
            "<details>\n<summary>Workload sizes, results and raw samples</summary>\n\n"
            + table("Operations/s", cases)
            + f"\n\n[TCP and UDP by client count](bench/README.md#tcp-and-udp-by-client-count) · "
            f"[Error counts](bench/{SWEEP}/report.md#total-errors) · [Samples](bench/{SWEEP}/samples.jsonl) · "
            f"[CSV](bench/{SWEEP}/results.csv)\n\n</details>",
        ]
    )
    return section, {
        IMAGES / "requests.svg": charts.rate_table(
            "Requests per second", "Req/s", ["Redirect", "API", "HTTPS"], cells(workloads)
        ),
        IMAGES / "workloads.svg": charts.rate_table(
            "Operations per second and idle connection counts",
            "Operations/s",
            [label for label, _, _ in cases],
            cells(cases),
            clients=[full["cases"][mode] for _, _, mode in cases],
        ),
        IMAGES / "workloads-compact.svg": charts.rate_table(
            "Operations per second and idle connection counts",
            "Ops/s",
            [short for short, _ in labels.values()],
            cells(cases),
        ),
    }


def replace_section(text, name, body):
    start, end = f"<!-- {name}:start -->", f"<!-- {name}:end -->"
    before, rest = text.split(start)
    _, after = rest.split(end)
    return before + start + "\n\n" + body + "\n\n" + end + after


def guide_tables():
    """Use the same failure rules for the guide, comparison and individual reports."""
    transports = []
    for mode in ("tcp", "udp"):
        for source in (f"records/pooled-{mode}-4", f"records/pooled-{mode}-64", HISTORICAL_TRANSPORTS):
            plan, _, rows = report.load(ROOT / source)
            count = plan["cases"][mode]
            label = f"[{mode.upper()}, {count:,}]({source}/report.md)"
            transports.append((label, report.group(rows), mode))
    return replace_section(GUIDE.read_text(), "transports", table("Clients", transports))


def artifacts():
    plan, groups = confirmations()
    section, tables = snapshot(plan, groups)
    soak, passed = soak_report.artifacts(ROOT / "soaks/validated-22h")
    if not passed:
        raise ValueError("Use a passing soak for the memory charts")
    return {
        RESULTS: replace_section(RESULTS.read_text(), "benchmarks", section),
        GUIDE: guide_tables(),
        **figures(plan, groups),
        **tables,
        **{IMAGES / name: data for name, data in soak.items() if name.endswith(".svg")},
    }


if __name__ == "__main__":
    for path, content in artifacts().items():
        path.write_text(content)
