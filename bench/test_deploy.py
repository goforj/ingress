"""Check the deployment report without a Docker host."""

import contextlib
import io
import json
import tempfile
import unittest
from pathlib import Path

from deploy import lab


class DeploymentTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.path = Path(tmp.name)
        self.run_info = {
            "states": ["running 0 false 0", "exited 0 false 0"],
            "plan": "deploy:4:1:0:0",
            "events": {"verified": "2026-12-26T03:46:30Z"},
        }

    def replay(self, sequence, drop=False, edit=None, allow_oom=False):
        base = {
            "phase": "deploy",
            "stream": "shop",
            "http2": 0,
            "post": 0,
            "retries": 0,
            "us": [100] * 5,
        }
        rows = [
            dict(base, second=i, offered=1, counts={version: 1}) for i, version in enumerate(sequence)
        ]
        totals = {v: sequence.count(v) for v in set(sequence)}
        rows.append(dict(base, second=-1, offered=len(sequence), counts=totals))
        if drop:
            rows.pop(0)
        if edit:
            edit(rows)
        (self.path / "run.json").write_text(json.dumps(self.run_info))
        (self.path / "samples.jsonl").write_text("".join(json.dumps(row) + "\n" for row in rows))
        with contextlib.redirect_stdout(io.StringIO()):
            return lab.summarize(self.path, allow_oom=allow_oom)

    def test_live_switch(self):
        self.assertTrue(self.replay(["shop-v1", "shop-v2", "shop-v2", "shop-v1"]))
        for bad in (["shop-v1"] * 4, ["shop-v1", "shop-v2", "shop-v2", "shop-v2"]):
            with self.assertRaisesRegex(RuntimeError, "release order"):
                self.replay(bad)
        self.run_info["events"] = {}
        with self.assertRaisesRegex(RuntimeError, "incomplete rollback"):
            self.replay(["shop-v1", "shop-v2", "shop-v2", "shop-v1"])

    def test_no_hidden_drops_or_misroutes(self):
        self.run_info["plan"] = "normal:4:1:0:0"

        def normal(rows):
            for row in rows:
                row["phase"] = "normal"

        for failure in ("skipped", "ledger-v1", "shop-v2", "http_502", "connection", "timeout"):
            self.assertFalse(self.replay(["shop-v1"] * 3 + [failure], edit=normal))

    def test_require_complete_samples(self):
        seq = ["shop-v1", "shop-v2", "shop-v2", "shop-v1"]
        with self.assertRaisesRegex(RuntimeError, "missing sample"):
            self.replay(seq, drop=True)
        with self.assertRaisesRegex(RuntimeError, "duplicate"):
            self.replay(seq, edit=lambda rows: rows.append(rows[0]))
        with self.assertRaisesRegex(RuntimeError, "wrong retries total"):
            self.replay(seq, edit=lambda rows: rows[-1].update(retries=1))
        with self.assertRaisesRegex(RuntimeError, "wrong outcome"):
            self.replay(seq, edit=lambda rows: rows[-1].update(counts={"shop-v1": 4}))
        self.run_info["states"][0] = "running 0 false 1"
        with self.assertRaisesRegex(RuntimeError, "proxy or client failed"):
            self.replay(seq)

    def test_control_oom_always_fails(self):
        seq = ["shop-v1", "shop-v2", "shop-v2", "shop-v1"]
        self.run_info["states"][0] = "exited 137 true 0"
        with self.assertRaisesRegex(RuntimeError, "proxy or client failed"):
            self.replay(seq)
        self.assertFalse(self.replay(seq, allow_oom=True))
        self.run_info["states"][1] = "exited 1 false 0"
        with self.assertRaisesRegex(RuntimeError, "proxy or client failed"):
            self.replay(seq, allow_oom=True)

    def test_transport_totals(self):
        self.run_info["plan"] = "normal:4:1:0:0"
        seq = ["shop-v1"] * 3 + ["connection"]

        def recorded(rows):
            for row in rows:
                row["phase"] = "normal"
            for i in (-1, -2):
                rows[i]["details"] = {"POST HTTP/1 reused EOF": 1}

        def bad_total(rows):
            recorded(rows)
            rows[-1]["details"] = {}

        self.assertFalse(self.replay(seq, edit=recorded))
        with self.assertRaisesRegex(RuntimeError, "wrong transport details"):
            self.replay(seq, edit=bad_total)
        with self.assertRaisesRegex(RuntimeError, "unmatched transport failures"):
            self.replay(["shop-v1"] * 4, edit=recorded)

    def test_resource_samples(self):
        readings = [
            {"ID": "proxy1", "CPUPerc": "32%", "MemUsage": "12MiB / 256MiB"},
            {"ID": "other", "CPUPerc": "30%", "MemUsage": "10MiB / 256MiB"},
            {"ID": "client1", "CPUPerc": "10%", "MemUsage": "16MiB / 512MiB"},
            {"ID": "proxy1", "CPUPerc": "--", "MemUsage": "-- / --"},
        ]
        target = self.path / "samples.json"
        lab.save_samples(
            "\n".join("\x1b[H" + json.dumps(r) for r in readings), "proxy1", "client1", target
        )
        self.assertEqual(
            json.loads(target.read_text()),
            {"proxy": [["32%", "12MiB"]], "client": [["10%", "16MiB"]]},
        )
        with self.assertRaisesRegex(RuntimeError, "no Docker"):
            lab.save_samples("", "a", "b", target)
