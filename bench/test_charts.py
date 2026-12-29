"""Check the SVG comparisons independently of their saved renderings."""

import unittest
from unittest.mock import patch
from xml.etree import ElementTree

import charts
import readme
import report
from proxies import NAMES


class Charts(unittest.TestCase):
    def test_transport_rows_use_matching_trials_and_verified_rates(self):
        sweep = readme.ROOT / readme.SWEEP
        base, host, _ = report.load(sweep)
        guide = readme.GUIDE.read_text()
        for mode in ("tcp", "udp"):
            for clients in (4, 64, base["cases"][mode]):
                with self.subTest(mode=mode, clients=clients):
                    source = sweep
                    if clients != base["cases"][mode]:
                        source = readme.ROOT / f"records/pooled-{mode}-{clients}"
                    plan, machine, _ = report.load(source)
                    self.assertEqual(machine, host)
                    self.assertFalse(plan["dirty"])
                    self.assertEqual(plan["cases"][mode], clients)
                    for key in ("controls", "native_image", "workload", "repeat", "seconds"):
                        self.assertEqual(plan[key], base[key])
                    path = source / "report.md"
                    rates = path.read_text().split("## Total errors")[0]
                    row = next(s for s in rates.splitlines() if s.startswith(f"| {mode} |"))
                    label = f"[{mode.upper()}, {clients:,}]({path.relative_to(readme.ROOT)})"
                    self.assertEqual(guide.count(row.replace(mode, label, 1)), 1)

    def test_headline_uses_the_same_build_as_the_chart(self):
        _, groups, redirects = readme.confirmations()
        summary = readme.README.read_text().partition("## Benchmarks")[2]
        self.assertIn("(docs/docker.md#pooled-http11)", summary)
        self.assertIn('href="BENCHMARKS.md"', summary)
        peak = report.cell(redirects[-1][1]["http", "go"], "rate")
        self.assertIn(f"{peak} HTTP redirects per second", summary)
        go = report.measurement(groups["tls", "go"], "rate")
        nginx = report.measurement(groups["tls", "nginx"], "rate")
        self.assertLess(abs(go / nginx - 1), 0.004)

    def test_values_and_lengths(self):
        plan, api, redirects = readme.confirmations()
        sources = {
            "throughput.svg": [
                (redirects[-1][1], "http", "rate"),
                (api, "api", "rate"),
                (api, "tls", "rate"),
            ],
            "mixed-api.svg": [
                (api, "api", field) for field in ("p99_us", "cpu_seconds", "peak_bytes")
            ],
        }
        for path, svg in readme.figures(plan, api, redirects).items():
            with self.subTest(path=path):
                reference = f'docs/images/{path.name}"'
                self.assertIn(reference, readme.RESULTS.read_text())
                if path.stem.startswith("throughput"):
                    self.assertIn(reference, readme.README.read_text())
                root = ElementTree.fromstring(svg)
                self.assertEqual(root.attrib["role"], "img")
                self.assertTrue(root.findtext("{*}title"))
                desc = root.findtext("{*}desc")
                rows = root.findall("{*}g")
                self.assertEqual([r.attrib["class"] for r in rows], list(NAMES))
                for engine, row in zip(NAMES, rows):
                    self.assertIn(NAMES[engine], desc)
                    data = sources[path.name.replace("-compact", "")]
                    for i, (source, mode, field) in enumerate(data):
                        column = i + 1
                        label = row.findall("{*}text[@class='value']")[i].text
                        self.assertEqual(
                            label, report.cell(source[mode, engine], field)
                        )
                        self.assertIn(f"{NAMES[engine]} {label}", desc)
                        bar = row.findall("{*}rect[@class='bar']")[i]
                        rail = row.findall("{*}rect[@class='rail']")[i]
                        self.assertEqual(bar.attrib["x"], rail.attrib["x"])
                        values = {
                            k: report.measurement(source[mode, k], field) for k in NAMES
                        }
                        self.assertAlmostEqual(
                            float(bar.attrib["width"]) / float(rail.attrib["width"]),
                            values[engine] / max(values.values()),
                            delta=0.00003,
                            msg=f"{engine} column {column}",
                        )

    def test_compact_charts_keep_every_label(self):
        figures = readme.figures(*readme.confirmations())
        self.assertEqual(len(figures), 4)
        for stem in ("throughput", "mixed-api"):
            wide = ElementTree.fromstring(figures[readme.IMAGES / f"{stem}.svg"])
            small = ElementTree.fromstring(
                figures[readme.IMAGES / f"{stem}-compact.svg"]
            )
            self.assertEqual(wide.findtext("{*}desc"), small.findtext("{*}desc"))
            self.assertLess(int(small.attrib["width"]), int(wide.attrib["width"]))
            for proxy in small.findall("{*}g"):
                labels = proxy.findall("{*}text[@class='key']")
                self.assertEqual(len(labels), 3)
                self.assertEqual(len({t.attrib["y"] for t in labels}), 3)

    def test_sweep_counts_workloads_only_when_every_trial_passes(self):
        args = readme.confirmations()
        plan, host, rows = report.load(readme.ROOT / readme.SWEEP)
        for sample in rows:
            if sample["engine"] == "go" and sample["mode"] == "tls":
                sample["errors"] = 1
                break
        with patch.object(report, "load", return_value=(plan, host, rows)):
            section, _ = readme.snapshot(*args)
        self.assertIn("passed 9 of 10 workloads", section)
        self.assertIn("| HTTPS, 1 KiB | FAIL |", section)
        self.assertIn(plan["commit"], section)
        self.assertIn(f"{plan['repeat']} trials per proxy", section)

    def test_sweep_requires_a_clean_pooled_run_with_all_controls_and_workloads(self):
        args = readme.confirmations()
        plan, host, rows = report.load(readme.ROOT / readme.SWEEP)
        for change in ({"dirty": True}, {"pooled": False}, {"schema": 1}, {"cases": {}}):
            with self.subTest(change=change), patch.object(
                report, "load", return_value=(plan | change, host, rows)
            ):
                with self.assertRaisesRegex(ValueError, "clean pooled sweep"):
                    readme.snapshot(*args)

    def test_rate_tables_match_the_copyable_values(self):
        section, tables = readme.snapshot(*readme.confirmations())
        for name, heading, count in (
            ("requests", "Requests/s", 2),
            ("redirects", "Redirects/s", 3),
            ("workloads", "Operations/s", 10),
            ("workloads-compact", "Operations/s", 10),
        ):
            with self.subTest(table=name):
                if name.startswith("workloads"):
                    attribute = "srcset" if name.endswith("-compact") else "src"
                    self.assertIn(f'{attribute}="docs/images/{name}.svg"', section)
                else:
                    self.assertIn(f"(docs/images/{name}.svg)", section)
                data = section.split(f"| {heading} |", 1)[1].splitlines()[2 : 2 + count]
                svg = ElementTree.fromstring(tables[readme.IMAGES / f"{name}.svg"])
                self.assertEqual(svg.attrib["role"], "img")
                groups = svg.findall("{*}g")
                self.assertEqual(len(groups), (count + 1) * len(NAMES))
                self.assertEqual(
                    [item.findtext("{*}text") for item in groups[:4]],
                    list(NAMES.values()),
                )
                for i, line in enumerate(data, 1):
                    values = [s.strip() for s in line.split("|")[2:-1]]
                    row = groups[4 * i : 4 * i + 4]
                    self.assertEqual(
                        [item.attrib["class"] for item in row], list(NAMES)
                    )
                    self.assertEqual([item.findtext("{*}text") for item in row], values)
                    for key, value in zip(NAMES.values(), values, strict=True):
                        self.assertIn(f"{key} {value}", svg.findtext("{*}desc"))

    def test_client_counts_follow_the_workload_order(self):
        _, tables = readme.snapshot(*readme.confirmations())
        plan, _, _ = report.load(readme.ROOT / readme.SWEEP)
        modes = ("tls", "api", "upload", "download", "events", "churn", "http", "tcp", "udp", "hold")
        counts = [f"{plan['cases'][mode]:,}" for mode in modes]
        wide = ElementTree.fromstring(tables[readme.IMAGES / "workloads.svg"])
        phone = ElementTree.fromstring(tables[readme.IMAGES / "workloads-compact.svg"])
        selector = "{*}text[@class='clients']"
        self.assertEqual([t.text for t in wide.findall(selector)], ["Clients", *counts])
        self.assertFalse(phone.findall(selector))
        for count in counts:
            self.assertIn(f"({count} clients)", wide.findtext("{*}desc"))
        with self.assertRaises(ValueError):
            charts.rate_table("Rates", "Ops/s", ["API"], [["1"] * 4], clients=[])

    def test_rate_table_highlights_ties_and_preserves_failed_cells(self):
        svg = charts.rate_table(
            "A & B",
            "Ops/s",
            ["API", "UDP", "TCP"],
            [
                ["999", "1,000", "1,000", "FAIL"],
                ["FAIL", "N/A", "0", "1"],
                ["N/A", "FAIL", "N/A", "FAIL"],
            ],
        )
        root = ElementTree.fromstring(svg)
        self.assertEqual(root.findtext("{*}title"), "A & B")
        best = root.findall(".//{*}text[@class='best']")
        self.assertEqual([v.text for v in best], ["1,000", "1,000", "1"])
        for labels, rows in ((["A", "B"], [["1"] * 4]), (["A"], [["1"] * 3])):
            with self.subTest(labels=labels), self.assertRaises(ValueError):
                charts.rate_table("Rates", "Ops/s", labels, rows)

    def test_missing_failed_and_zero_samples(self):
        _, groups, _ = readme.confirmations()
        with self.assertRaisesRegex(ValueError, "Unverified"):
            charts.column("", "", {}, "api", "rate")
        groups["api", "go"][0]["errors"] = 1
        with self.assertRaisesRegex(ValueError, "Unverified"):
            charts.column("", "", groups, "api", "rate")
        for key in NAMES:
            for sample in groups["tls", key]:
                sample["cpu_seconds"] = 0
        _, _, values = charts.column("", "", groups, "tls", "cpu_seconds")
        self.assertEqual(values, [("0.00", 0.0)] * len(NAMES))

    def test_supplied_tls_requires_both_images_and_verified_samples(self):
        base = report.load(readme.ROOT / "records/certmagic-native")
        plan, host, rows = report.load(readme.ROOT / "records/certmagic-pooled")
        section = readme.supplied_tls()
        self.assertIn(section, readme.RESULTS.read_text())
        for changes in ({"pooled": False}, {"commit": "other"}, {"dirty": True}, {}):
            samples = rows if changes else [dict(rows[0], errors=1)]
            with (
                self.subTest(changes=changes),
                patch.object(report, "load", side_effect=[base, (plan | changes, host, samples)]),
                self.assertRaisesRegex(ValueError, "verified standard and pooled"),
            ):
                readme.supplied_tls()

    def test_require_clean_pooled_source(self):
        base, host, samples = report.load(readme.ROOT / "records/tls-api-stable")
        for changes in ({"pooled": False}, {"dirty": True}, {}):
            rows = samples if changes else [dict(samples[0], errors=1)]
            with (
                self.subTest(changes=changes),
                patch.object(report, "load", return_value=(base | changes, host, rows)),
                self.assertRaisesRegex(ValueError, "clean, verified"),
            ):
                readme.confirmations()

    def test_reject_incompatible_comparisons(self):
        base = report.load(readme.ROOT / "records/tls-api-stable")
        plan, host, rows = report.load(readme.ROOT / "records/redirect-4-stable")
        variants = [
            (plan, {}, rows),
            (plan, host, [dict(rows[0], errors=1)]),
            (plan | {"dirty": True}, host, rows),
            (plan | {"cases": {"http": 8}}, host, rows),
            *(
                (plan | {key: None}, host, rows)
                for key in ("controls", "pooled", "native_image", "workload")
            ),
        ]
        for i, variant in enumerate(variants):
            with (
                self.subTest(variant=i),
                patch.object(report, "load", side_effect=[base, variant]),
                self.assertRaisesRegex(ValueError, "Inconsistent redirect"),
            ):
                readme.confirmations()

    def test_banner_layout_is_independent_of_the_github_theme(self):
        header = readme.README.read_text().split("</h1>", 1)[0]
        # GitHub rewrites theme queries on <source>, dropping any width condition.
        self.assertNotIn("prefers-color-scheme", header)
        self.assertIn('media="(max-width: 600px)"', header)
        for filename in ("ingress.svg", "ingress-compact.svg"):
            with self.subTest(filename=filename):
                self.assertIn(f'"docs/images/{filename}"', header)
                banner = ElementTree.parse(readme.IMAGES / filename)
                self.assertIn("prefers-color-scheme: dark", banner.findtext("{*}style"))

    def test_banners_use_the_standalone_gateway_outlines(self):
        logo = ElementTree.parse(readme.IMAGES / "logo.svg")
        # The transit map uses the front face and arrow without the logo's depth.
        outlines = [
            logo.find(f".//{{*}}path[@fill='url(#{face})']").attrib["d"]
            for face in ("front", "tip")
        ]
        for filename in ("ingress.svg", "ingress-compact.svg"):
            with self.subTest(filename=filename):
                banner = ElementTree.parse(readme.IMAGES / filename)
                gateway = banner.findall(".//*[@id='ingress']/{*}path")
                self.assertEqual([path.attrib["d"] for path in gateway], outlines)
                for protocol in ("HTTPS", "TCP", "UDP"):
                    self.assertIsNotNone(banner.find(f".//*[@aria-label='{protocol}']"))

    def test_readme_rejects_failed_memory_runs(self):
        with (
            patch.object(readme.soak_report, "artifacts", return_value=({}, False)),
            self.assertRaisesRegex(ValueError, "passing soak"),
        ):
            readme.artifacts()

    def test_memory_chart_uses_the_full_duration_and_a_shared_scale(self):
        raw = {"Native": [0] * 1380, "Pooled": [40] * 1380, "Control": [10] * 1380}
        chart = ElementTree.fromstring(charts.memory_chart(raw))
        self.assertIn("23 h", chart.findtext("{*}title"))
        labels = [
            t.text for t in chart.findall("{*}text") if t.text.endswith(" h")
        ]
        self.assertEqual(labels, ["0 h", "4 h", "8 h", "12 h", "16 h", "20 h", "23 h"])
        for line, expected in zip(
            chart.findall(".//{*}polyline"), [292, 96, 243], strict=True
        ):
            points = line.attrib["points"].split()
            self.assertEqual(len(points), 1380)
            self.assertEqual({float(p.split(",")[1]) for p in points}, {expected})
