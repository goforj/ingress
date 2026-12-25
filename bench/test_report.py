"""Exercise replay and comparison with no Docker dependency."""

import json
import subprocess
import tempfile
import unittest
from pathlib import Path

import report


class Reports(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)

    def sample(self, label="run", host="amd64", **changes):
        folder = self.root / label
        folder.mkdir()
        plan = {
            "schema": 1,
            "started": label,
            "cases": {"events": 2},
            "repeat": 1,
            "seconds": 2,
            "image": "fixture",
            "workload": "first",
            "commit": "123",
            "dirty": False,
        }
        (folder / "plan.json").write_text(json.dumps(plan))
        records = [{"kind": "host", "arch": host, "cpus": 2, "docker": "26"}]
        for engine in ["go", "nginx"]:
            row = {
                "kind": "sample",
                "mode": "events",
                "clients": 2,
                "trial": 1,
                "engine": engine,
                "elapsed": 2,
                "verified": 40,
                "rate": 20,
                "errors": 0,
                "peak_bytes": 4096,
                "p50_us": 1,
                "p99_us": 2,
                "first_p99_us": 10,
            }
            row.update(changes)
            records.append(row)
        (folder / "samples.jsonl").write_text(
            "".join(json.dumps(r) + "\n" for r in records)
        )
        return folder

    def test_replay(self):
        folder = self.sample()
        self.assertTrue(report.render(folder))
        before = (folder / "report.md").read_bytes()
        self.assertTrue(report.render(folder))
        self.assertEqual(before, (folder / "report.md").read_bytes())
        self.assertTrue(
            report.render(folder, self.sample("baseline", rate=10, verified=20))
        )
        self.assertIn("+100.0%", (folder / "comparison.md").read_text())

    def test_invalid_comparison(self):
        with self.assertRaises(ValueError):
            report.render(self.sample(), self.sample("other", host="arm64"))

    def test_incomplete(self):
        folder = self.sample()
        p = folder / "samples.jsonl"
        p.write_text(p.read_text().splitlines()[0])
        with self.assertRaises(ValueError):
            report.load(folder)

    def test_inconsistent(self):
        for i, change in enumerate(
            [{"rate": 2}, {"clients": 1}, {"p50_us": 3}, {"elapsed": 1}]
        ):
            with self.assertRaises(ValueError):
                report.load(self.sample(str(i), **change))

    def test_failures_are_visible(self):
        for i, change in enumerate(
            [{"errors": 1}, {"first_p99_us": 100000}, {"verified": 0, "rate": 0}]
        ):
            folder = self.sample(str(i), **change)
            self.assertFalse(report.render(folder))
            self.assertIn("FAIL", (folder / "report.md").read_text())
        for mode in ("hold", "churn"):
            self.assertFalse(
                report.passed({"mode": mode, "errors": 0, "verified": 1, "clients": 10})
            )

    def test_record(self):
        source = self.sample()
        dest = report.record(source, self.root, "first-1")
        for name in ("plan.json", "samples.jsonl"):
            self.assertEqual((source / name).read_bytes(), (dest / name).read_bytes())
        self.assertTrue((dest / "report.md").exists())
        self.assertTrue((dest / "results.csv").exists())
        for name in ("first-1", "../escape", "a/b", ""):
            with self.assertRaises(ValueError):
                report.record(source, self.root, name)
        bad = self.sample("bad", errors=1)
        with self.assertRaises(ValueError):
            report.record(bad, self.root, "failed")
        self.assertFalse((self.root / "failed").exists())
        with self.assertRaises(ValueError):
            report.render(source, bad)

    def test_record_comparison(self):
        source = self.sample()
        baseline = self.sample("control", rate=10, verified=20)
        dest = report.record(source, self.root, "candidate", baseline)
        self.assertIn("+100.0%", (dest / "comparison.md").read_text())
        with self.assertRaises(ValueError):
            report.record(
                source, self.root, "mismatch", self.sample("other", host="arm64")
            )
        self.assertFalse((self.root / "mismatch").exists())

    def test_mismatched_workloads(self):
        plan = report.load(self.sample())[0]
        for key in ("repeat", "seconds", "image", "cases", "workload"):
            with self.assertRaises(ValueError):
                report.check_plan(plan, dict(plan, **{key: None}))
        with self.assertRaises(ValueError):
            report.check_plan(
                dict(plan, cases={"api": 1, "tls": 2}),
                dict(plan, cases={"tls": 2, "api": 1}),
            )

    def test_hold(self):
        source = self.sample(verified=2, rate=1)
        for filename in ("plan.json", "samples.jsonl"):
            path = source / filename
            path.write_text(path.read_text().replace('"events"', '"hold"'))
        self.assertTrue(report.render(source, source))
        self.assertIn("| hold | 2 | 2 |  |", (source / "comparison.md").read_text())

    def test_cli_offline_replay(self):
        source = self.sample()
        runner = Path(__file__).with_name("run").resolve()
        cmd = [runner, "--report", source, "--compare", self.sample("base")]
        subprocess.run(cmd, cwd=self.root, capture_output=True, check=True)
        for name in ("report.md", "comparison.md", "results.csv"):
            self.assertTrue((source / name).exists())
        cmd = [runner, "--host", "unused", "--compare", source, "--repeat", "2"]
        result = subprocess.run(
            cmd, cwd=self.root, capture_output=True, text=True, check=False
        )
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("matching trials", result.stderr)

    def test_cli_rejects_conflicting_settings(self):
        runner = Path(__file__).with_name("run").resolve()
        for args in (
            ["--report", "run", "--host", "lab"],
            ["--cases", "api", "api"],
            ["--repeat", "0"],
            ["--seconds", "301"],
        ):
            result = subprocess.run(
                [runner, *args], cwd=self.root, capture_output=True, check=False
            )
            self.assertEqual(result.returncode, 2)
