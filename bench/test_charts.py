"""Check the SVG comparisons independently of their saved renderings."""

import unittest
from unittest.mock import patch
from xml.etree import ElementTree

import charts
import readme
import report
from proxies import NAMES


class Charts(unittest.TestCase):
    def test_headline_uses_the_same_build_as_the_chart(self):
        _, groups, redirects = readme.confirmations()
        summary = readme.README.read_text().split("## Choose an image")[0]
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
                self.assertIn(f'docs/images/{path.name}"', readme.README.read_text())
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

    def test_standalone_gateway_matches_banner(self):
        logo = ElementTree.parse(readme.IMAGES / "logo.svg")
        banner = ElementTree.parse(readme.IMAGES / "ingress.svg")
        for key in ("ingress", "wall", "front", "tip"):
            path = f".//*[@id='{key}']"
            with self.subTest(key=key):
                self.assertEqual(
                    ElementTree.tostring(logo.find(path)).strip(),
                    ElementTree.tostring(banner.find(path)).strip(),
                )

    def test_memory_chart_uses_the_full_duration_and_a_shared_scale(self):
        raw = {"Native": [0] * 1380, "Pooled": [40] * 1380, "Control": [10] * 1380}
        chart = ElementTree.fromstring(charts.memory_chart(raw))
        self.assertIn("23 h", chart.findtext("{*}title"))
        labels = [
            t.text for t in chart.findall("{*}text") if t.attrib.get("y") == "412"
        ]
        self.assertEqual(labels, ["0 h", "4 h", "8 h", "12 h", "16 h", "20 h", "23 h"])
        for line, expected in zip(
            chart.findall(".//{*}polyline"), [376, 124, 313], strict=True
        ):
            points = line.attrib["points"].split()
            self.assertEqual(len(points), 1380)
            self.assertEqual({float(p.split(",")[1]) for p in points}, {expected})
