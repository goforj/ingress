"""Build the README tables and SVG charts from the same four-proxy reports."""

from pathlib import Path

import charts
import report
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


def details(cases, heading):
    """Keep each table in a single unit so narrow screens never split a result."""
    lines = [
        "<details>",
        "<summary>Rates, latency, CPU and peak memory</summary>",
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
            f"The mixed API test used {api} clients cycling through two GETs, a 4 KiB POST and a request for a missing resource. The HTTPS test used {tls} clients fetching 1 KiB responses over persistent TLS 1.3 connections. Both used HTTP/1.1. The [two {plan['seconds']}-second trials](bench/records/tls-api-stable/report.md) ran in opposite proxy orders.",
            "![Requests per second for mixed API and persistent HTTPS. The fastest rate in each row is bold.](docs/images/requests.svg)",
            f"With {api} API clients, GoForj served the most requests per second and used the least CPU time per request. NGINX had the lowest p99 latency and peak memory.",
            """<picture>
  <source media="(max-width: 600px)" srcset="docs/images/mixed-api-compact.svg">
  <img src="docs/images/mixed-api.svg" alt="Mixed API latency, CPU time and memory for pooled GoForj, Traefik, Caddy and NGINX. The tables below give all the values.">
</picture>""",
            details(workloads, "Requests/s"),
            "### HTTP redirects with the pooled listener",
            f"NGINX led at {few}. GoForj served the most redirects per second at {normal} and {busy}.",
            "![Redirects per second with 4, 64 and 512 persistent clients. The fastest rate in each row is bold.](docs/images/redirects.svg)",
            "The [shared worker comparisons](bench/README.md#shared-redirect-workers) used two four-second trials at four clients and four eight-second trials at each higher count. The client checked the HTTPS destination and status code for every GET. Traefik returned 301 and the other proxies returned 308.",
            details(redirects, "Redirects/s"),
            "### Complete workload sweep",
            f"The [pooled build at `{source[:7]}`](https://github.com/goforj/ingress/commit/{source}) passed {verified} of {len(labels)} workloads. This [separate run](bench/{SWEEP}/report.md) used {full['repeat']} trials per proxy, alternating proxy order. Rates are medians. The last row counts connections that still responded after the idle interval.",
            "![Verified operations per second and idle connection counts across all ten workloads.](docs/images/workloads.svg)",
            f"Stock Caddy has no raw TCP or UDP listener. **FAIL** means at least one trial failed verification. [TCP and UDP by client count](bench/README.md#tcp-and-udp-by-client-count) · [Error counts](bench/{SWEEP}/report.md#total-errors) · [Samples](bench/{SWEEP}/samples.jsonl) · [CSV](bench/{SWEEP}/results.csv)",
            "<details>\n<summary>Workload sizes and all values</summary>\n\n"
            + table("Operations/s", cases)
            + "\n\n</details>",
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
            f"The [Go preview at `{pooled['commit'][:7]}`](https://github.com/goforj/ingress/commit/{pooled['commit']}) ran once per build. In each run, all four proxies served the same PEM certificate. The measurements exclude certificate issuance and renewal.",
            table("Median rate", cases),
            f"Each proxy ran {pooled['repeat']} trials per workload. The HTTPS test reused {pooled['cases']['tls']} connections for {pooled['seconds']} seconds. The second test opened 15,000 fresh TLS connections with {pooled['cases']['churn']} clients. All trials finished without errors.",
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
            (
                "Standard Go Ingress completed all **2,711,000 requests with no retries**. "
                "We updated one app, rejected an unhealthy release and rolled back while the second app kept serving."
            ),
            (
                "**Missed requests** include requests the client could not send. "
                "The ramp reached 20,000 requests/sec. The slow app held about 1,600 requests open."
            ),
            "\n".join(lines),
            (
                "Traefik reached the 256 MiB memory limit in the slow test. N/A means the proxy had static routes during the comparison. "
                "NGINX used the v0.1.0 release."
            ),
            (
                "In [follow-up tests](bench/observations/forj-deploy-856b4f73/report.md), "
                "the new Go default verified all 1,055,000 requests during deployment. "
                "The updated pooled build verified all 681,000 requests in the slow-app test. "
                "The table above preserves the original five-image comparison."
            ),
            (
                f"[See latency and memory](bench/{DEPLOY}/report.md) · "
                "[Run the test](bench/deploy/README.md)"
            ),
        ]
    )


def artifacts():
    plan, groups, redirects = confirmations()
    section, tables = snapshot(plan, groups, redirects)
    section = "\n\n".join([supplied_tls(), section, deployment_section()])
    return {
        README: replace_section(README.read_text(), "benchmarks", section),
        GUIDE: guide_tables(),
        **figures(plan, groups, redirects),
        **tables,
    }


if __name__ == "__main__":
    for path, content in artifacts().items():
        path.write_text(content)
