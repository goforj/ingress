"""Build the README tables and SVG charts from the same four-proxy reports."""

from pathlib import Path

import charts
import report
import soak_report
from deploy import replay
from proxies import NAMES

ROOT = Path(__file__).resolve().parent
README = ROOT.parent / "README.md"
IMAGES = ROOT.parent / "docs" / "images"
GUIDE = ROOT / "README.md"
CLIENTS = (4, 64, 512)
SWEEP = "observations/pooled-sweep-486fcca"
DEPLOY = "observations/forj-deploy-7cd30aa"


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
    """Keep the headline runs on one clean build, workload and proxy lineup."""
    base, host, samples = report.load(ROOT / "records/tls-api-stable")
    if not base["pooled"] or base["dirty"] or not all(map(report.passed, samples)):
        raise ValueError("Use a clean, verified pooled run for the README")
    redirects = []
    for clients in CLIENTS:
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
    """Pair the copyable tables with phone-sized versions of the same cells."""
    api, tls = plan["cases"]["api"], plan["cases"]["tls"]
    workloads = [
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
        or not full.get("pooled")
        or full["cases"].keys() != labels.keys()
    ):
        raise ValueError("Select a clean pooled sweep with all ten workloads")
    cases = [(label, sweep, mode) for mode, (_, label) in labels.items()]
    verified = sum(all(map(report.passed, sweep[key, "go"])) for key in labels)
    source = full["commit"]
    few, normal, busy = (label for label, _, _ in redirects)
    section = "\n\n".join(
        [
            "### Mixed API and persistent HTTPS",
            f"With {api} API clients, pooled GoForj led on throughput and used the least CPU per request. "
            "NGINX had the lowest p99 latency and peak memory. Their persistent HTTPS rates were within 0.4% of each other.",
            """<picture>
  <source media="(max-width: 600px)" srcset="docs/images/mixed-api-compact.svg">
  <img src="docs/images/mixed-api.svg" alt="Mixed API results for pooled GoForj, Traefik, Caddy and NGINX. Lower values are better. Exact values follow in the tables.">
</picture>""",
            details(
                workloads,
                "Requests/s",
                "API and HTTPS rates, latency, CPU and memory",
                f"Each API client cycled through two GETs, a 4 KiB POST and a missing resource. "
                f"The HTTPS test used {tls} clients fetching 1 KiB responses over persistent TLS 1.3 connections. "
                f"Both used HTTP/1.1. The [two {plan['seconds']}-second trials](bench/records/tls-api-stable/report.md) "
                "reversed the proxy order. [Compact rate table](docs/images/requests.svg)",
            ),
            "### HTTP redirects with the pooled listener",
            f"NGINX led at {few}. GoForj led at {normal} and {busy}.",
            "![Verified HTTP redirects per second for each proxy at 4, 64 and 512 clients. Bold marks the highest rate.](docs/images/redirects.svg)",
            details(
                redirects,
                "Redirects/s",
                "Redirect rates, latency, CPU and memory",
                "The [redirect tests](bench/README.md#shared-redirect-workers) ran two four-second trials at four clients "
                "and four eight-second trials at each higher count. The client checked each destination and status code. "
                "Traefik returned 301 and the others returned 308.",
            ),
            "### Complete workload sweep",
            f"The [pooled build](https://github.com/goforj/ingress/commit/{source}) passed {verified} of {len(labels)} workloads "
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
            "Requests per second", "Req/s", ["API", "HTTPS"], cells(workloads)
        ),
        IMAGES / "redirects.svg": charts.rate_table(
            "HTTP redirects per second by client count",
            "Clients",
            list(map(str, CLIENTS)),
            cells(redirects),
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
    """Use the same failure rules for the guide, root README and individual reports."""
    builds = {
        "standard": report.group(report.load(ROOT / "records/native-idle-128")[2]),
        "pooled": report.group(report.load(ROOT / "records/pooled-vs-native")[2]),
    }
    images = [
        (f"{label}, {build}", groups, mode)
        for mode, label in (("tls", "HTTPS"), ("api", "Mixed API"))
        for build, groups in builds.items()
    ]
    transports = []
    for mode in ("tcp", "udp"):
        for source in (f"records/pooled-{mode}-4", f"records/pooled-{mode}-64", SWEEP):
            plan, _, rows = report.load(ROOT / source)
            count = plan["cases"][mode]
            label = f"[{mode.upper()}, {count:,}]({source}/report.md)"
            transports.append((label, report.group(rows), mode))
    text = replace_section(GUIDE.read_text(), "images", table("Workload", images))
    return replace_section(text, "transports", table("Clients", transports))


def supplied_tls():
    """Compare the same certificate and client workload on both deployable Go builds."""
    standard, machine, first = report.load(ROOT / "records/certmagic-native")
    pooled, host, second = report.load(ROOT / "records/certmagic-pooled")
    report.check_plan(pooled, standard)
    if (
        machine != host
        or standard["commit"] != pooled["commit"]
        or standard["dirty"]
        or pooled["dirty"]
        or not standard["native"]
        or standard["pooled"]
        or not pooled["pooled"]
        or not all(map(report.passed, first + second))
    ):
        raise ValueError("Use verified standard and pooled images from one clean revision")
    builds = {"standard": report.group(first), "pooled": report.group(second)}
    cases = [
        (f"{label}, {build}", groups, mode)
        for mode, label in (("tls", "HTTPS requests/s"), ("churn", "New TLS connections/s"))
        for build, groups in builds.items()
    ]
    return "\n\n".join(
        [
            "<details>\n<summary>Standard and pooled Go with a supplied certificate</summary>",
            f"Both [Go builds](https://github.com/goforj/ingress/commit/{pooled['commit']}), Traefik, Caddy and NGINX served the same PEM certificate. The measurements exclude issuance and renewal.",
            table("Median rate", cases),
            f"The tests reused {pooled['cases']['tls']} connections for {pooled['seconds']} seconds or opened 15,000 new connections with {pooled['cases']['churn']} clients. Each proxy passed {pooled['repeat']} trials per workload.",
            "[Standard results](bench/records/certmagic-native/report.md) · [Pooled results](bench/records/certmagic-pooled/report.md) · [Latency, CPU and memory comparison](bench/records/certmagic-pooled/comparison.md)",
            "</details>",
        ]
    )


def deployment_section():
    """Keep the compact table in sync with the per-second deployment samples."""
    runs = replay.load_runs(sorted((ROOT / DEPLOY).glob("run-*")))
    lines = ["| Image | Deploy | Ramp | Slow app |", "|---|---:|---:|---:|"]
    for name, label in replay.COLUMNS.items():
        data = replay.metrics(runs[name])
        lines.append(
            row(label, [data.get((case, "misses"), "N/A") for case in ("switch", "ramp", "pressure")])
        )
    return "\n\n".join(
        [
            "### Two apps on one host",
            "Standard Go served **2,711,000 requests with no misses or retries** across three tests. "
            "We deployed one app, rejected a release that failed to start and rolled back while a second app kept serving.",
            "<details>\n<summary>Missed requests during deployment, rising traffic and a slow upstream</summary>",
            "The ramp reached 20,000 requests per second. The slow app held about 1,600 requests open. "
            "Misses include requests the client could not send.",
            "\n".join(lines),
            "N/A marks static routes. Traefik reached its 256 MiB memory limit in the slow test. "
            "NGINX used the v0.1.0 release.",
            "In [follow-up tests](bench/observations/forj-deploy-856b4f73/report.md), the CLI selected standard Go "
            "on a fresh host and verified all 1,055,000 requests during deployment. The updated pooled build "
            "verified all 681,000 requests with the slow app. The table shows the original runs.",
            f"[Latency and memory](bench/{DEPLOY}/report.md) · [Run the test](bench/deploy/README.md)",
            "</details>",
        ]
    )


def artifacts():
    plan, groups, redirects = confirmations()
    section, tables = snapshot(plan, groups, redirects)
    section = "\n\n".join([deployment_section(), section, supplied_tls()])
    # The public README includes the charts without the benchmark archives.
    soak, passed = soak_report.artifacts(ROOT / "soaks/validated-22h")
    if not passed:
        raise ValueError("Use a passing soak for the README memory charts")
    return {
        README: replace_section(README.read_text(), "benchmarks", section),
        GUIDE: guide_tables(),
        **figures(plan, groups, redirects),
        **tables,
        **{IMAGES / name: data for name, data in soak.items() if name.endswith(".svg")},
    }


if __name__ == "__main__":
    for path, content in artifacts().items():
        path.write_text(content)
