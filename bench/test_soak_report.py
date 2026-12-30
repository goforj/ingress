"""Check replay against complete, partial and inconsistent minute samples."""

import contextlib
import gzip
import io
import json
import subprocess
import sys
import tempfile
import time
import unittest
from pathlib import Path
from unittest.mock import patch
from xml.etree import ElementTree

import soak
import soak_report

HERE = Path(__file__).resolve().parent


def traffic(engine, minute):
    return {
        mode: {
            "verified": count,
            "errors": 0,
            "p99_us": minute * 100,
            "max_us": minute * 200,
        }
        for mode, count in soak_report.schedule(engine, minute).items()
    }


class SoakReplay(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        self.samples = self.root / "samples.jsonl"
        self.plan = {
            "start": 1800000000,
            "minutes": 16,
            "arch": "test",
            "docker": "test",
            "images": {e: e for e in soak_report.ENGINES},
            "image_ids": {e: e for e in soak_report.ENGINES},
        }
        self.rows = []
        for minute in range(self.plan["minutes"] + 1):
            for engine in soak_report.ENGINES:
                row = {
                    "time": self.plan["start"] + minute * 60 + 2,
                    "engine": engine,
                    "minute": minute,
                    "oom_kills": 0,
                    "cpu_us": 100 + minute * 600000,
                    "anon_bytes": minute * 1048576,
                    "memory_bytes": (minute + 1) * 1048576,
                }
                if minute:
                    row["traffic"] = traffic(engine, minute)
                if engine in soak_report.GO:
                    expiry = self.plan["start"] + 900 + (minute // 10) * 600
                    row["expires"] = time.strftime(
                        "%Y-%m-%dT%H:%M:%SZ", time.gmtime(expiry)
                    )
                self.rows.append(row)
        self.write()

    def write(self):
        (self.root / "plan.json").write_text(json.dumps(self.plan))
        self.samples.write_text("".join(json.dumps(r) + "\n" for r in self.rows))

    def test_schedule(self):
        self.assertEqual(sum(soak_report.schedule("native", 1).values()), 6620)
        self.assertEqual(sum(soak_report.schedule("pooled", 2).values()), 3420)
        self.assertEqual(sum(soak_report.schedule("nginx", 1).values()), 6560)
        self.assertEqual(sum(soak_report.schedule("caddy", 1).values()), 5960)
        self.assertEqual(soak_report.schedule("traefik", 1)["redirect301"], 300)
        self.assertEqual(soak_report.schedule("pooled", 5)["h2_green"], 60)
        self.assertEqual(soak_report.schedule("pooled", 6)["h2_green"], 25)
        self.assertEqual(soak_report.schedule("native", 10)["h2_blue"], 60)

    def test_complete_run_and_compressed_archive_match(self):
        text, ok = soak_report.report(*soak_report.load(self.root))
        self.assertTrue(ok)
        self.assertIn(
            "| Switches with both backends observed | 4 | 4 | N/A | N/A | N/A |", text
        )
        self.assertIn("| Certificate expiry advances | 1 | 1 |", text)
        self.assertIn("| Verified share of schedule (%) | 100.000 | 100.000 |", text)
        self.assertIn("| CPU use (% of one core) | 1.00 |", text)
        self.assertIn("| Anonymous memory, first 8 min (MiB) | 4.50 |", text)
        self.assertIn("| Anonymous memory, last 8 min (MiB) | 12.50 |", text)
        self.assertIn("| API p99, median minute (ms) | 0.85 |", text)
        self.assertIn("| Most UDP sockets | N/A |", text)
        self.samples.with_suffix(".jsonl.gz").write_bytes(
            gzip.compress(self.samples.read_bytes(), mtime=0)
        )
        self.samples.unlink()
        replay = self.run_report()
        self.assertEqual(replay.returncode, 0)
        self.assertEqual(replay.stdout, text)

    def test_current_four_proxy_run(self):
        self.plan["images"] = {e: e for e in soak_report.CURRENT_ENGINES}
        self.plan["image_ids"] = dict(self.plan["images"])
        self.rows = [row for row in self.rows if row["engine"] != "pooled"]
        for row in self.rows:
            if row["engine"] == "native":
                row["engine"] = "go"
        self.write()
        files, passed = soak_report.artifacts(self.root)
        self.assertTrue(passed)
        text = files["report.md"]
        self.assertIn("| Metric | GoForj | Traefik | Caddy | NGINX |", text)
        self.assertIn("All four proxies", text)
        self.assertNotIn("GoForj native", text)
        self.assertNotIn("GoForj pooled", text)
        self.assertIn("all four proxies, sampled", text)
        self.assertIn("GoForj", files["memory.svg"])
        self.rows[4]["traffic"]["api"]["errors"] = 1
        self.write()
        text, passed = soak_report.report(*soak_report.load(self.root))
        self.assertFalse(passed)
        self.assertIn("| GoForj | `api` | 1 | 1 | 1 |", text)
        self.plan["images"]["extra"] = "invalid"
        self.write()
        with self.assertRaisesRegex(ValueError, "distinct proxy images"):
            soak_report.load(self.root)

    def test_driver_writes_report_and_exits_nonzero_on_failure(self):
        with contextlib.redirect_stdout(io.StringIO()):
            soak.finish(self.root)
        report = self.root / "report.md"
        self.assertIn("checks passing", report.read_text())
        self.rows[5]["traffic"]["api"]["errors"] = 1
        self.write()
        with (
            contextlib.redirect_stdout(io.StringIO()),
            self.assertRaises(SystemExit) as caught,
        ):
            soak.finish(self.root)
        self.assertEqual(caught.exception.code, 1)
        self.assertIn("Issues detected", report.read_text())

    def test_save_and_replay_archive(self):
        root = self.root / "archive"
        dest = root / "pilot"
        with (
            patch.object(soak_report, "ARCHIVE", root),
            patch.object(
                sys, "argv", ["soak_report.py", str(self.root), "--record", "pilot"]
            ),
            contextlib.redirect_stdout(io.StringIO()),
        ):
            self.assertEqual(soak_report.main(), 0)
            for name in ("pilot", "../other"):
                with self.subTest(name=name), self.assertRaises(ValueError):
                    soak_report.record(self.root, name)
        self.assertEqual(
            sorted(p.name for p in dest.iterdir()),
            [
                "memory-compact.svg",
                "memory.svg",
                "plan.json",
                "report.md",
                "samples.jsonl.gz",
            ],
        )
        self.assertEqual(soak_report.samples(dest), self.samples.read_bytes())
        self.assertEqual(
            (dest / "plan.json").read_bytes(), (self.root / "plan.json").read_bytes()
        )
        files, passed = soak_report.artifacts(dest)
        self.assertTrue(passed)
        for name, content in files.items():
            self.assertEqual((dest / name).read_text(), content)
        self.assertIn("(samples.jsonl.gz)", files["report.md"])
        self.assertIn('srcset="memory-compact.svg"', files["report.md"])
        self.assertIn("[Full timeline](memory.svg)", files["report.md"])
        chart = ElementTree.fromstring(files["memory.svg"])
        lines = chart.findall(".//{*}polyline")
        self.assertEqual(len(lines), 5)
        for line in lines:
            points = line.attrib["points"].split()
            self.assertEqual(len(points), 16)
            self.assertEqual(points[0], "112.8,282.2")
            self.assertEqual(points[-1], "934.0,135.2")

    def test_compact_memory_matches_the_report_for_each_proxy(self):
        for i, row in enumerate(self.rows):
            row["anon_bytes"] += (i % 5 if row["minute"] else 200) * 1048576
        self.write()
        files, passed = soak_report.artifacts(self.root)
        self.assertTrue(passed)
        chart = ElementTree.fromstring(files["memory-compact.svg"])
        self.assertEqual(chart.attrib["role"], "img")
        self.assertIn("MiB", chart.findtext("{*}title"))
        desc = chart.findtext("{*}desc")
        self.assertIn("8-minute medians", desc)
        labels = [t.text for t in chart.findall("{*}text")]
        self.assertEqual(labels[1:5], ["Proxy", "First", "Last", "Peak"])
        for i, name in enumerate(soak_report.LABELS):
            values = [f"{v + i:.2f}" for v in (4.5, 12.5, 16)]
            self.assertIn(f"{name}. First {values[0]}", desc)
            self.assertEqual(labels[5 + 4 * i : 9 + 4 * i], [name, *values])

    def test_memory_windows_cover_a_single_sample_and_stop_at_one_hour(self):
        for minutes, expected in ((1, 1), (5, 2), (120, 60), (1320, 60)):
            with self.subTest(minutes=minutes):
                values = list(range(1, minutes + 1))
                window = soak_report.memory_window(minutes)
                self.assertEqual(window, expected)
                self.assertEqual(
                    soak_report.memory_values(values, window),
                    (
                        f"{(1 + expected) / 2:.2f}",
                        f"{minutes - (expected - 1) / 2:.2f}",
                        f"{minutes:.2f}",
                    ),
                )

    def test_record_rejects_incomplete_or_failed_input(self):
        root = self.root / "archive"
        self.rows[6]["traffic"]["api"]["errors"] = 2
        self.write()
        with (
            patch.object(soak_report, "ARCHIVE", root),
            self.assertRaisesRegex(ValueError, "failed soak"),
        ):
            soak_report.record(self.root, "failed")
        self.assertFalse((root / "failed").exists())
        self.samples.write_bytes(b"")
        with (
            patch.object(soak_report, "ARCHIVE", root),
            self.assertRaisesRegex(ValueError, "complete minutes"),
        ):
            soak_report.record(self.root, "missing")
        self.assertFalse((root / "missing").exists())

    def test_save_failed_keeps_the_original_verdict_and_error_windows(self):
        root = self.root / "soaks"
        dest = self.root / "observations" / "original"
        with patch.object(soak_report, "ARCHIVE", root):
            with self.assertRaisesRegex(ValueError, "--record for a passing"):
                soak_report.record(self.root, "original", failed=True)
            self.assertFalse(dest.exists())
            self.rows[9]["traffic"]["api"].update(
                errors=2, first_error="socket address"
            )
            self.rows[14]["traffic"]["api"].update(errors=4)
            self.rows[14]["traffic"]["events"].update(errors=1)
            self.rows[15]["traffic"]["api"].update(errors=1)
            self.write()
            out = io.StringIO()
            with (
                patch.object(
                    sys,
                    "argv",
                    ["soak_report.py", str(self.root), "--save-failed", "original"],
                ),
                contextlib.redirect_stdout(out),
            ):
                self.assertEqual(soak_report.main(), 1)
            self.assertEqual(soak_report.samples(dest), self.samples.read_bytes())
            self.assertEqual((dest / "report.md").read_text(), out.getvalue())
            self.assertNotIn("socket address", out.getvalue())
            self.assertIn("| NGINX | `api` | 6 | 1 | 2 |", out.getvalue())
            self.assertIn("| NGINX | `events` | 1 | 2 | 2 |", out.getvalue())
            self.assertIn("| GoForj native | `api` | 1 | 3 | 3 |", out.getvalue())
            self.assertFalse(root.exists())
            with self.assertRaisesRegex(ValueError, "already exists"):
                soak_report.record(self.root, "original", failed=True)
            with self.assertRaisesRegex(ValueError, "Cannot record a failed"):
                soak_report.record(dest, "passing")
            self.samples.write_bytes(b"")
            with self.assertRaisesRegex(ValueError, "complete minutes"):
                soak_report.record(self.root, "missing", failed=True)
            self.assertFalse((dest.parent / "missing").exists())

    def test_archived_soaks(self):
        for root, expected in (
            (soak_report.ARCHIVE, True),
            (HERE / "observations", False),
        ):
            for folder in root.glob("*/"):
                if not expected and not (folder / "samples.jsonl.gz").is_file():
                    continue  # Short trials have their own reader in test_report.py.
                with self.subTest(folder=folder.name):
                    self.assertFalse((folder / "samples.jsonl").exists())
                    files, passed = soak_report.artifacts(folder)
                    self.assertEqual(passed, expected)
                    for name, data in files.items():
                        self.assertEqual((folder / name).read_text(), data)

    def run_report(self, *args):
        return subprocess.run(
            [sys.executable, "-B", HERE / "soak_report.py", self.root, *args],
            check=False,
            capture_output=True,
            text=True,
            timeout=10,
        )

    def test_incomplete_run_never_passes(self):
        self.rows = self.rows[:-3]
        self.write()
        with self.samples.open("a") as f:
            f.write('{"engine":')
        full = self.run_report()
        self.assertEqual(full.returncode, 2)
        self.assertIn("complete minutes", full.stderr)
        preview = self.run_report("--progress")
        self.assertEqual(preview.returncode, 1)
        self.assertIn("In progress.** 15 of 16 minutes", preview.stdout)
        self.rows = self.rows[:9]
        self.write()
        with self.assertRaisesRegex(ValueError, "complete minutes"):
            soak_report.load(self.root, progress=True)

    def test_invalid_plans(self):
        for changes in (
            {"minutes": 0},
            {"minutes": 1441},
            {"images": {}},
            {"image_ids": {}},
            {"image_ids": dict.fromkeys(soak_report.ENGINES, "same")},
        ):
            with (
                self.subTest(changes=changes),
                self.assertRaisesRegex(ValueError, "distinct"),
            ):
                (self.root / "plan.json").write_text(json.dumps(self.plan | changes))
                soak_report.load(self.root)

    def test_missing_or_inconsistent_minutes(self):
        original = self.rows[10]
        for changes in (
            {"engine": "nginx"},
            {"minute": 1},
            {"time": self.plan["start"] + 180},
            {"time": self.plan["start"] + 119},
            {"cpu_us": 0},
            {"traffic": {}},
        ):
            with (
                self.subTest(changes=changes),
                self.assertRaisesRegex(ValueError, "inconsistent"),
            ):
                self.rows[10] = original | changes
                self.write()
                soak_report.load(self.root)
        self.rows.append(original)
        self.write()
        with self.assertRaisesRegex(ValueError, "complete minutes"):
            soak_report.load(self.root, progress=True)

    def test_counter_sanity(self):
        for changes in (
            {"errors": -1},
            {"verified": -1},
            {"p99_us": -1},
            {"p99_us": 9999},
        ):
            plan, series = soak_report.load(self.root)
            series["native"][1]["traffic"]["api"].update(changes)
            with (
                self.subTest(changes=changes),
                self.assertRaisesRegex(ValueError, "counters"),
            ):
                soak_report.report(plan, series)

    def test_traffic_certificates_and_out_of_memory(self):
        for name, change in [
            ("no burst", lambda r: r[1]["traffic"].pop("burst")),
            ("empty", lambda r: r[1]["traffic"]["api"].update(verified=0)),
            ("reset", lambda r: r[1]["traffic"]["api"].update(errors=1)),
            ("no handover", lambda r: r[1]["traffic"].pop("h2_green")),
            (
                "stale backend",
                lambda r: r[4]["traffic"].update(
                    h2_blue=r[4]["traffic"].pop("h2_green")
                ),
            ),
            ("oom", lambda r: r[1].update(oom_kills=1)),
            ("no expiry", lambda r: r[2].pop("expires")),
            ("certificate error", lambda r: r[2].update(certificate_error=True)),
            ("expired", lambda r: r[1].update(expires="2020-01-01T00:00:00Z")),
            ("backwards", lambda r: r[3].update(expires="2027-01-15T08:05:00Z")),
            (
                "no renewal",
                lambda r: [s.update(expires="2027-01-16T08:05:00Z") for s in r],
            ),
        ]:
            with self.subTest(case=name):
                plan, series = soak_report.load(self.root)
                change(series["pooled"])
                text, passed = soak_report.report(plan, series)
                self.assertFalse(passed)
                self.assertIn("Issues detected", text)
