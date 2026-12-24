"""Exercise replay and comparison with no Docker dependency."""

import json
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
        plan = dict(
            schema=1,
            started=label,
            cases={"events": 2},
            repeat=1,
            seconds=2,
            image="fixture",
            workload="first",
            commit="123",
            dirty=False,
        )
        (folder / "plan.json").write_text(json.dumps(plan))
        records = [dict(kind="host", arch=host, cpus=2, docker="26")]
        for engine in ["go", "nginx"]:
            row = dict(
                kind="sample",
                mode="events",
                clients=2,
                trial=1,
                engine=engine,
                elapsed=2,
                verified=40,
                rate=20,
                errors=0,
                peak_bytes=4096,
                p50_us=1,
                p99_us=2,
                first_p99_us=10,
            )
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
            [dict(rate=2), dict(clients=1), dict(p50_us=3), dict(elapsed=1)]
        ):
            with self.assertRaises(ValueError):
                report.load(self.sample(str(i), **change))

    def test_failures_are_visible(self):
        for i, change in enumerate(
            [dict(errors=1), dict(first_p99_us=100000), dict(verified=0, rate=0)]
        ):
            folder = self.sample(str(i), **change)
            self.assertFalse(report.render(folder))
            self.assertIn("FAIL", (folder / "report.md").read_text())
        for mode in ("hold", "churn"):
            self.assertFalse(
                report.passed(dict(mode=mode, errors=0, verified=1, clients=10))
            )
