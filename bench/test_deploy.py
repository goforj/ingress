"""Check the deployment report without a Docker host."""

import contextlib
import io
import json
import tempfile
import unittest
from pathlib import Path
from types import SimpleNamespace
from unittest.mock import patch

from deploy import bootstrap, lab, receipts, replay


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

    def test_current_comparison_inputs(self):
        meta = dict.fromkeys(("docker", "cli", "go", "source", "driver"), "fixture")
        meta.update(variant="go", dirty=False)
        (self.path / "environment.json").write_text(json.dumps(meta))
        with self.assertRaisesRegex(RuntimeError, "need go"):
            replay.load_runs([self.path])
        for name in lab.CONTROLS:
            (self.path / name).mkdir()
        self.assertEqual(set(replay.load_runs([self.path])), set(replay.CURRENT_COLUMNS))
        with patch.object(replay, "metrics", return_value={}):
            text = "\n".join(replay.tables([self.path]))
        self.assertIn("| Metric | GoForj | Traefik | Caddy | NGINX |", text)

    def test_nginx_static_control(self):
        calls = []

        def docker(*args, **kwargs):
            calls.append(args)
            return "0" if args[0] == "wait" else "fixture"

        with contextlib.ExitStack() as stack, patch.object(lab, "run"), patch.object(
            lab, "docker", docker
        ), patch.object(lab, "network", return_value="private"):
            lab.static_proxy(stack, self.path, {"shop": "shop-test", "ledger": "ledger-test"}, "nginx")
        text = (self.path / "nginx/nginx.conf").read_text()
        self.assertIn("http2 on;", text)
        self.assertIn("server shop-test-web:3000;", text)
        self.assertIn("server ledger-test-web:3000;", text)
        self.assertIn("proxy_buffering off;", text)
        commands = [args for args in calls if args[0] == "create"]
        self.assertIn("nginx", commands[0])
        self.assertIn("/fixture/nginx.conf", commands[0])
        self.assertNotIn("-p", commands[0])
        self.assertEqual(sum(args[:2] == ("network", "connect") for args in calls), 2)

    def test_comparison_inputs(self):
        def run(variant, **overrides):
            path = self.path / variant
            path.mkdir(exist_ok=True)
            meta = dict.fromkeys(("docker", "cli", "go", "source", "driver"), "fixture")
            meta.update(variant=variant, dirty=False, **overrides)
            (path / "environment.json").write_text(json.dumps(meta))
            return path

        native, pooled, release = map(run, ("native", "pooled", "release"))
        with self.assertRaisesRegex(RuntimeError, "need native"):
            replay.load_runs([native, pooled, release])
        for engine in ("traefik", "caddy"):
            (native / engine).mkdir()
        self.assertEqual(set(replay.load_runs([native, pooled, release])), set(replay.COLUMNS))
        with self.assertRaisesRegex(RuntimeError, "invalid variant"):
            replay.load_runs([run("caddy")])
        with self.assertRaisesRegex(RuntimeError, "duplicate run"):
            replay.load_runs([native, native])
        with self.assertRaisesRegex(RuntimeError, "mismatched run environment"):
            replay.load_runs([native, run("release", driver="other")])

    def test_comparison_excludes_partial_latency_after_oom(self):
        engine = self.path / "traefik"
        self.run_info.update(http2=25, states=["exited 137 true 0", "exited 0 false 0"])
        for case in ("ramp", "pressure"):
            self.path = engine / case
            self.path.mkdir(parents=True)
            self.replay(["shop-v1", "shop-v2", "shop-v2", "shop-v1"], allow_oom=True)
            (self.path / "resources.json").write_text(
                json.dumps({"proxy": [["155.2%", "170MiB"], ["8%", "768KiB"], ["0%", "0B"]]})
            )
        with self.assertRaisesRegex(RuntimeError, "unexpected workload"):
            replay.metrics(engine)
        with patch.dict(lab.PLANS, dict.fromkeys(["ramp", "pressure"], self.run_info["plan"])):
            data = replay.metrics(engine)
        self.assertEqual(data["ramp", "result"], "OOM")
        self.assertEqual(data["pressure", "cpu"], "155%")
        self.assertEqual(data["ramp", "memory"], "170.0")
        self.assertNotIn(("deploy", "shop", "p99"), data)

    def test_ledger_of_writes(self):
        expected = sorted(receipts.expected_ids())
        self.assertEqual(len(expected), 1800)
        self.assertIn("0-0-0", expected)
        self.assertIn("0-179-46", expected)
        good = receipts.reconcile(expected)
        self.assertTrue(receipts.verified({"deployed": good, "recreated": good}))
        damaged = receipts.reconcile([expected[1], "other", *expected[1:]])
        self.assertEqual(damaged["duplicates"], 1)
        self.assertEqual(damaged["missing"], [expected[0]])
        self.assertEqual(damaged["unexpected"], ["other"])
        for phase in ("deployed", "recreated"):
            with self.subTest(phase=phase):
                self.assertFalse(
                    receipts.verified({"deployed": good, "recreated": good, phase: damaged})
                )

    def test_database_requires_saved_audit(self):
        self.run_info["plan"] = receipts.PLAN
        (self.path / "run.json").write_text(json.dumps(self.run_info))
        (self.path / "samples.jsonl").write_text("")
        with self.assertRaisesRegex(RuntimeError, "missing database verification"):
            lab.summarize(self.path)

    def test_database_scaffold(self):
        migration = self.path / "migrations/app/default"
        migration.mkdir(parents=True)

        def make(*args, **kwargs):
            if args[0] == "forj":
                path = migration / ("1_" + args[2] + ".go")
                path.write_text("Up {\n// New table\n}\n// Down reverses\nDown {\n// New table\n}")

        controller = self.path / "controller.go"
        receipts.initialize(make, self.path, controller, "shop1")
        receipts.expand(make, self.path)
        self.assertIn("example.com/shop1/internal/resources/database", controller.read_text())
        self.assertIn('s.CreateTable("receipts"', (migration / "1_create_receipts.go").read_text())
        self.assertIn('s.AddColumn("receipts"', (migration / "1_add_note.go").read_text())
        (migration / "1_add_note.go").write_text("changed layout")
        with self.assertRaisesRegex(RuntimeError, "unexpected migration scaffold"):
            receipts.expand(lambda *a, **kw: None, self.path)

    def test_shared_service_image_cleanup(self):
        compose = self.path / "deploy/production/compose.yaml"
        compose.parent.mkdir(parents=True)
        compose.touch()
        removed = []

        def docker(*args):
            if args[:2] == ("image", "ls"):
                if "--format" in args:
                    return "shop-app:latest\nshop-migrate_app:latest\nmanual:latest\nshop-preview:v3"
                return "unused"
            if args[:2] == ("image", "rm"):
                removed.append(args[-1])
            return ""

        with patch.object(lab, "docker", docker):
            lab.remove_app(self.path, "shop")
        self.assertEqual(removed, ["shop-app:latest", "shop-migrate_app:latest", "unused"])

    def test_recorded_migration_during_drain(self):
        self.check_migration_record("995efddf0508")

    def test_recorded_fresh_host_migration(self):
        self.check_migration_record("856b4f731bcf", fresh=True)

    def check_migration_record(self, cli, fresh=False):
        root = Path(__file__).parent / "deploy" / "records" / cli[:8]
        report = (root / "report.md").read_text()
        for db, name in (("sqlite", "SQLite"), ("postgres", "PostgreSQL 16")):
            case = db + "-drain"
            source = root / db
            folder = source / "native" / case
            meta = json.loads((source / "environment.json").read_text())
            self.assertFalse(meta["dirty"])
            self.assertIn(cli, meta["cli"])
            if fresh:
                launch = json.loads((source / "launch.json").read_text())
                self.assertIn("dev.goforj.proxy=go-v1", launch)
                self.assertNotIn("dev.goforj.ingress.variant=pooled", launch)
                self.assertEqual(launch[-1], meta["image"])
            with self.subTest(db=db), contextlib.redirect_stdout(io.StringIO()):
                self.assertTrue(lab.summarize(folder))
                rows, oom = replay.read_case(source / "native", case)
                self.assertFalse(oom)
                self.assertEqual(sum(row["offered"] for row in rows), 18_000)
                self.assertEqual(sum(row["http2"] for row in rows), 4_500)
                self.assertEqual(sum(row["post"] for row in rows if row["stream"] == "shop"), 1_800)
                self.assertFalse(any(row["retries"] or replay.misses(row) for row in rows))
                p99 = {row["stream"]: row["us"][2] / 1000 for row in rows if row["phase"] == "deploy"}
                self.assertIn(
                    f"| [{name}]({db}/native/{case}/run.json) | "
                    f"{p99['shop']:.2f} ms | {p99['ledger']:.2f} ms |",
                    report,
                )

    def test_recorded_rollback_retry(self):
        root = Path(__file__).parent / "deploy" / "records" / "a0964e09"
        meta = json.loads((root / "environment.json").read_text())
        self.assertFalse(meta["dirty"])
        self.assertIn("a0964e0981bc", meta["cli"])
        report = (root / "report.md").read_text()
        self.assertIn(meta["source"], report)
        with contextlib.redirect_stdout(io.StringIO()):
            self.assertTrue(lab.summarize(root / "native" / "rollback-drain"))
        rows, oom = replay.read_case(root / "native", "rollback-drain")
        self.assertFalse(oom)
        self.assertFalse(any(row["retries"] or replay.misses(row) for row in rows))
        self.assertEqual(sum(r["offered"] for r in rows), 180_000)
        self.assertEqual(sum(r["http2"] for r in rows), 45_000)
        self.assertEqual(sum(r["post"] for r in rows), 36_000)
        for row in rows:
            if row["phase"] == "deploy":
                total = sum(r["offered"] for r in rows if r["stream"] == row["stream"])
                self.assertIn(
                    f"| {row['stream'].title()} | {total:,} | 0 | 0 | {row['us'][2] / 1000:.3f} ms |",
                    report,
                )

    def test_deployment_fix_records(self):
        root = Path(__file__).parent / "observations" / "forj-deploy-856b4f73"
        report = (root / "report.md").read_text()
        for folder, label, variant, case, misses, retries in (
            ("nginx", "NGINX v0.1.0", "release", "switch", 4, 51),
            ("native", "Go before", "native", "switch", 0, 0),
            ("default", "Go default", "native", "switch", 0, 0),
            ("pooled-before", "Pooled before", "pooled", "pressure", 27_883, 0),
            ("pooled-after", "Pooled after", "pooled", "pressure", 0, 0),
        ):
            with self.subTest(folder=folder):
                meta = json.loads((root / folder / "environment.json").read_text())
                self.assertFalse(meta["dirty"])
                self.assertEqual(meta["variant"], variant)
                self.assertIn("856b4f731bcf" if folder == "default" else "dbe4cfb50d36", meta["cli"])
                rows, oom = replay.read_case(root / folder / variant, case)
                self.assertFalse(oom)
                scheduled = sum(row["offered"] for row in rows)
                self.assertEqual(scheduled, 1_055_000 if case == "switch" else 681_000)
                self.assertEqual(sum(map(replay.misses, rows)), misses)
                self.assertEqual(sum(row["retries"] for row in rows), retries)
                if case == "switch":
                    self.assertEqual(sum(row["post"] for row in rows), 206_800)
                    self.assertEqual(sum(row["http2"] for row in rows), 263_750)
                phase = "deploy" if case == "switch" else "pressure"
                p99 = {r["stream"]: r["us"][2] / 1000 for r in rows if r["phase"] == phase}
                _, memory = replay.peak(root / folder / variant / case)
                self.assertIn(
                    f"| [{label}]({folder}/{variant}/{case}/run.json) | {scheduled:,} | {misses:,} | "
                    f"{retries} | {p99['shop']:,.3f} | {p99['ledger']:,.3f} | {memory} |",
                    report,
                )

    def test_unified_bootstrap_and_switch(self):
        root = Path(__file__).parent / "deploy" / "records" / "unified"
        meta = json.loads((root / "environment.json").read_text())
        self.assertFalse(meta["dirty"])
        self.assertEqual(meta["variant"], "go")
        self.assertEqual(meta["image"], json.loads((root / "launch.json").read_text())[-1])
        case = root / "go" / "switch"
        events = json.loads((case / "run.json").read_text())["events"]
        self.assertEqual(
            list(events), ["upgrade", "upgraded", "reject", "rejected", "rollback", "reverted", "verified"]
        )
        rows, oom = replay.read_case(root / "go", "switch")
        self.assertFalse(oom)
        self.assertFalse(any(row["retries"] or replay.misses(row) for row in rows))
        report = (root / "report.md").read_text()
        for key, expected in (("offered", 1_055_000), ("http2", 263_750), ("post", 206_800)):
            self.assertEqual(sum(row[key] for row in rows), expected)
            self.assertIn(f"{expected:,}", report)
        for row in rows:
            self.assertIn(f"| {row['offered']:,} | {row['us'][2] / 1000:.3f} ms |", report)

    def test_pooled_bootstrap_used_the_pressure_test_image(self):
        root = Path(__file__).parent / "observations" / "forj-deploy-856b4f73"
        source = root / "pooled-cli"
        meta = json.loads((source / "environment.json").read_text())
        self.assertFalse(meta["dirty"])
        self.assertEqual(meta["variant"], "pooled")
        self.assertIn("856b4f731bcf", meta["cli"])
        pressure = json.loads((root / "pooled-after/environment.json").read_text())
        self.assertEqual(meta["image"], pressure["image"])
        self.assertEqual(meta["image"], json.loads((source / "launch.json").read_text())[-1])
        rows, oom = replay.read_case(source / "pooled", "smoke")
        self.assertFalse(oom)
        self.assertEqual(sum(row["offered"] for row in rows), 10_300)
        self.assertFalse(any(row["retries"] or replay.misses(row) for row in rows))

    def test_recorded_comparison(self):
        root = Path(__file__).parent / "observations" / "forj-deploy-7cd30aa"
        runs = sorted(root.glob("run-*"))
        self.assertEqual(len(runs), 3)
        historical = replay.load_runs(runs)
        expected = {
            "native": ("0", "0", "0"),
            "pooled": ("0", "0", "27,943"),
            "traefik": ("N/A", "0", "556,603"),
            "caddy": ("N/A", "0", "0"),
            "release": ("4", "63,957", "0"),
        }
        for name, misses in expected.items():
            stats = replay.metrics(historical[name])
            actual = tuple(stats.get((case, "misses"), "N/A") for case in ("switch", "ramp", "pressure"))
            self.assertEqual(actual, misses, name)
        native = historical["native"]
        totals = [
            row
            for case in ("switch", "ramp", "pressure")
            for row in replay.read_case(native, case)[0]
        ]
        self.assertEqual(sum(row["offered"] for row in totals), 2_711_000)
        self.assertFalse(any(row["retries"] or replay.misses(row) for row in totals))
        stream, oom = replay.read_case(root / "stream/native", "drain")
        self.assertFalse(oom)
        self.assertEqual(sum(row["offered"] for row in stream), 180_000)
        self.assertFalse(any(row["retries"] or replay.misses(row) for row in stream))
        cases = sorted((root / "initial").rglob("run.json"))
        self.assertEqual(len(cases), 12)
        for case in cases:
            with self.subTest(case=case), contextlib.redirect_stdout(io.StringIO()):
                path = case.parent
                rows, oom = replay.read_case(path.parent, path.name)
                self.assertTrue(rows)
                if oom:
                    self.assertEqual(path.parent.name, "traefik")

    def test_stream_recovery(self):
        sequence = ["shop-v1", "shop-v2", "shop-v2", "shop-v1"]
        events = ["upgrade", "stream", "deadline", "retry", "upgraded", "rollback", "verified"]
        self.run_info["events"] = dict.fromkeys(events, "2026-12-26T03:46:30Z")
        sample = self.path / "stream.txt"
        original = "".join(f"data: shop-v1 {index}\n\n" for index in range(75))
        with patch.dict(lab.PLANS, drain=self.run_info["plan"]):
            sample.write_text(original)
            self.assertTrue(self.replay(sequence))
            for text in (original[:-1], original.replace("v1 42", "v2 42"), original + original):
                sample.write_text(text)
                with self.assertRaisesRegex(RuntimeError, "truncated or mixed"):
                    self.replay(sequence)
            del self.run_info["events"]["deadline"]
            with self.assertRaisesRegex(RuntimeError, "incomplete stream recovery"):
                self.replay(sequence)

    def test_rollback_drain_needs_the_second_release_and_resume_hint(self):
        sequence = ["shop-v1", "shop-v2", "shop-v2", "shop-v1"]
        events = [
            "upgrade", "upgraded", "rollback", "stream", "deadline", "resume", "retry", "verified"
        ]
        self.run_info["events"] = dict.fromkeys(events, "2026-12-26T03:46:30Z")
        self.path = self.path / "rollback-drain"
        self.path.mkdir()
        self.assertEqual(lab.PLANS[self.path.name], lab.PLANS["drain"])
        sample = self.path / "stream.txt"
        original = "".join(f"data: shop-v2 {index}\n\n" for index in range(75))
        with patch.dict(lab.PLANS, drain=self.run_info["plan"]):
            sample.write_text(original.replace("v2", "v1"))
            with self.assertRaisesRegex(RuntimeError, "truncated or mixed"):
                self.replay(sequence)
            sample.write_text(original)
            self.assertTrue(self.replay(sequence))
            del self.run_info["events"]["resume"]
            with self.assertRaisesRegex(RuntimeError, "incomplete stream recovery"):
                self.replay(sequence)

    def test_combined_stream_needs_redeployment_and_intact_receipts(self):
        sequence = ["shop-v1", "shop-v2", "shop-v2", "shop-v1"]
        events = ["upgrade", "stream", "deadline", "retry", "upgraded", "redeploy", "verified"]
        self.run_info["events"] = dict.fromkeys(events, "2026-12-26T03:46:30Z")
        original = self.path
        for engine in ("sqlite", "postgres"):
            self.path = original / (engine + "-drain")
            self.path.mkdir()
            self.assertEqual(lab.DATABASES[self.path.name], engine)
            self.assertEqual(lab.PLANS[self.path.name], receipts.PLAN)
            (self.path / "stream.txt").write_text(
                "".join(f"data: shop-v1 {i}\n\n" for i in range(75))
            )
            with self.assertRaisesRegex(RuntimeError, "unexpected drain workload"):
                self.replay(sequence)
            with self.subTest(engine=engine), patch.object(receipts, "PLAN", self.run_info["plan"]):
                self.run_info.pop("receipts", None)
                with self.assertRaisesRegex(RuntimeError, "missing database verification"):
                    self.replay(sequence)
                audit = receipts.reconcile(receipts.expected_ids())
                self.run_info["receipts"] = {"deployed": audit, "recreated": audit}
                self.assertTrue(self.replay(sequence))
                self.run_info["receipts"]["recreated"] = receipts.reconcile([])
                self.assertFalse(self.replay(sequence))
                (self.path / "stream.txt").write_text("")
                with self.assertRaisesRegex(RuntimeError, "truncated or mixed"):
                    self.replay(sequence)

    def test_drain_diagnostic(self):
        project = "shop-production"
        deadline = "requests still active on shop.lab.test"
        destination = f"HTTPS for shop.lab.test points to {project}-handoff."
        guidance = "Leave both containers in place and retry the same command"
        result = lab.subprocess.CompletedProcess([], 1, "", deadline)
        lab.check_deadline(result, project, "drain")
        for text in (deadline, deadline + destination, deadline + guidance):
            result.stderr = text
            with self.assertRaisesRegex(RuntimeError, "missing active destination"):
                lab.check_deadline(result, project, "sqlite-drain")
        result.stderr = f"{deadline} {destination} {guidance}"
        lab.check_deadline(result, project, "postgres-drain")
        result.stdout = "Restoring shop\n"
        lab.check_deadline(result, project, "rollback-drain")
        result.stdout = ""
        result.returncode = 0
        with self.assertRaisesRegex(RuntimeError, "expected the native drain"):
            lab.check_deadline(result, project, "postgres-drain")

    def test_stream_on_both_controller_templates(self):
        controller = self.path / "controller.go"
        for source in (
            '"net/http"\n"time"\nweb.NewRoute(http.MethodGet, "/hello", c.Hello),',
            (lab.HERE / "receipts.go.tmpl").read_text(),
        ):
            controller.write_text(source)
            lab.add_stream(controller, "shop")
            text = controller.read_text()
            self.assertEqual(text.count('"time"'), 1)
            self.assertEqual(text.count('"fmt"'), 1)
            self.assertIn('"/stream", c.Stream', text)
            self.assertIn('const version = "shop-v1"', text)
        controller.write_text("handler changed")
        with self.assertRaisesRegex(RuntimeError, "missing hello route"):
            lab.add_stream(controller, "shop")

    def test_default_launch_keeps_ports_private(self):
        record = Path(__file__).parent / "observations" / "forj-deploy-856b4f73" / "default"
        args = json.loads((record / "launch.json").read_text())
        args[args.index("--stop-timeout"):args.index("--stop-timeout")] = ["-v", "/etc/forj:/etc/forj:ro"]
        env = {
            "LAB_DOCKER": "/bin/docker",
            "LAB_HOST": "ssh://lab",
            "LAB_OPTIONS": json.dumps(lab.proxy_options("private-network")),
        }
        target = ["--host", env["LAB_HOST"]]
        with patch.object(bootstrap.subprocess, "check_output", return_value="edge\n") as execute:
            for command in (
                ["--host", "ssh://other", *args],
                [*target, *args[:-1], "latest"],
                [*target, *args[:-1], "-p", "9000:9000", args[-1]],
                [*target, "run", "--name=forj-ingress", args[-1]],
            ):
                with self.subTest(args=command), self.assertRaisesRegex(RuntimeError, "unexpected"):
                    bootstrap.launch(command, self.path, env)
            execute.assert_not_called()
            with contextlib.redirect_stdout(io.StringIO()):
                bootstrap.launch([*target, *args], self.path, env)
            create, copy, start = [call.args[0] for call in execute.call_args_list]
            self.assertEqual(create[:4], ["/bin/docker", *target, "create"])
            self.assertIn("private-network", create)
            self.assertIn("/data", create)
            self.assertNotIn("-p", create)
            self.assertNotIn("forj-ingress-data:/data", create)
            self.assertEqual(create[-1], args[-1])
            self.assertEqual(copy[-1], "edge:/etc/")
            self.assertEqual(start[-2:], ["start", "edge"])
            self.assertEqual(json.loads((self.path / "launch.json").read_text()), args)
        with patch.object(bootstrap.os, "execv", side_effect=SystemExit) as forward:
            with self.assertRaises(SystemExit):
                bootstrap.launch([*target, "build"], self.path, env)
            forward.assert_called_once_with("/bin/docker", ["/bin/docker", *target, "build"])

    def test_default_launch_rejects_legacy_pooled_label(self):
        record = Path(__file__).parent / "observations" / "forj-deploy-856b4f73"
        pooled = json.loads((record / "pooled-cli/launch.json").read_text())
        env = bootstrap.environment(self.path, "docker@lab", lab.proxy_options("lab"))
        target = ["--host", env["LAB_HOST"]]
        with patch.object(bootstrap.subprocess, "check_output") as execute:
            with self.assertRaisesRegex(RuntimeError, "unexpected"):
                bootstrap.launch([*target, *pooled], self.path, env)
            execute.assert_not_called()

    def test_first_deployment_checks_selection_and_cleans_up_on_failure(self):
        for mode in ("not-created", "error", "wrong-engine", "wrong-image", "go"):
            args = SimpleNamespace(host="docker@lab", output=self.path)
            root = self.path / mode
            root.mkdir()

            def deploy(host, temp, name, *extra, env):
                self.assertEqual((host, temp, name), (args.host, root, "shop"))
                self.assertEqual(extra, ())
                self.assertEqual(env["LAB_HOST"], "ssh://" + host)
                folder = root / "bootstrap"
                if mode != "not-created":
                    (folder / "edge.id").write_text("edge")
                    (folder / "launch.json").write_text('["image"]')
                if mode == "error":
                    raise RuntimeError("failed deployment")
                return json.dumps({"proxy": "pooled" if mode == "wrong-engine" else "GoForj Ingress"})

            image = "other" if mode == "wrong-image" else "image"
            with self.subTest(mode=mode), patch.object(lab, "deploy_app", deploy), patch.object(
                lab, "docker", return_value=image
            ) as docker:
                with contextlib.ExitStack() as stack:
                    if mode == "go":
                        result = lab.first_deployment(stack, root, "network", args)
                        self.assertEqual(result, ("edge", "image"))
                    else:
                        with self.assertRaises(RuntimeError):
                            lab.first_deployment(stack, root, "network", args)
                if mode == "not-created":
                    docker.assert_not_called()
                else:
                    docker.assert_called_with("rm", "-fv", "edge")

    def test_bootstrap_requires_go(self):
        command = [
            "lab.py", "--host", "docker@lab", "--bootstrap", "--variant", "release",
            "--output", str(self.path / "out"),
        ]
        with patch.object(lab.sys, "argv", command), contextlib.redirect_stderr(io.StringIO()):
            with self.assertRaises(SystemExit):
                lab.main()

    def test_drain_requires_its_own_native_trial(self):
        command = [
            "lab.py",
            "--host",
            "docker@lab",
            "--image",
            "local",
            "--output",
            str(self.path / "out"),
        ]
        for args in (
            ["--variant", "release"],
            ["--variant", "go", "--controls"],
            ["ramp", "--variant", "go"],
        ):
            for case in ("drain", "rollback-drain", "sqlite-drain", "postgres-drain"):
                error = io.StringIO()
                with (
                    self.subTest(args=args, case=case),
                    patch.object(lab.sys, "argv", [*command, "--cases", case, *args]),
                    contextlib.redirect_stderr(error),
                    patch.object(lab, "execute") as execute,
                ):
                    with self.assertRaises(SystemExit):
                        lab.main()
                    execute.assert_not_called()
                    self.assertIn(f"run {case} alone", error.getvalue())
