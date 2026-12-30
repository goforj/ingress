"""Exercise replay and comparison with no Docker dependency."""

import json
import runpy
import shutil
import subprocess
import tarfile
import tempfile
import unittest
from pathlib import Path

import proxies
import readme
import report
import worker
from deploy import replay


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

    def test_four_proxy_report(self):
        folder = self.sample(cpu_seconds=0.001)
        plan, host, original = report.load(folder)
        plan.update(
            schema=2,
            native=True,
            pooled=True,
            native_image="test",
            cases={"events": 2, "udp": 2},
            controls={"nginx": "fixture", "traefik": "t", "caddy": "c"},
        )
        path = folder / "plan.json"
        path.write_text(json.dumps(plan))
        rows = [
            dict(original[0], mode=mode, engine=engine)
            for mode in plan["cases"]
            for engine in proxies.engines(mode)
        ]

        def save(samples):
            (folder / "samples.jsonl").write_text(
                "".join(json.dumps(row) + "\n" for row in [host, *samples])
            )

        save(rows)
        self.assertTrue(report.render(folder, folder))
        text = (folder / "comparison.md").read_text()
        self.assertEqual(
            text.count("| Workload | GoForj | Traefik | Caddy | NGINX |"), 5
        )
        self.assertIn("| events | 20 | 20 | 20 | 20 |", text)
        self.assertIn("| udp | 20 | 20 | N/A | 20 |", text)
        self.assertIn("| udp | 25.00 | 25.00 | N/A | 25.00 |", text)
        runner = Path(__file__).with_name("run").resolve()
        result = subprocess.run(
            [runner, "--report", folder], check=True, text=True, capture_output=True
        )
        self.assertEqual(result.stdout.count("Traefik"), 5)
        self.assertIn("N/A", result.stdout)
        self.assertIn("Total errors", result.stdout)
        self.assertIn("CPU microseconds", result.stdout)
        save(rows[:-1])
        with self.assertRaisesRegex(ValueError, "Incomplete"):
            report.load(folder)
        rows[1]["errors"] = 1
        save(rows)
        self.assertFalse(report.render(folder))
        self.assertIn(
            "| events | 20 | FAIL | 20 | 20 |", (folder / "report.md").read_text()
        )
        failure = subprocess.run(
            [runner, "--report", folder], check=False, text=True, capture_output=True
        )
        self.assertEqual(failure.returncode, 1)
        self.assertIn("FAIL", failure.stdout)
        self.assertIn("| events | 0 | 1 | 0 | 0 |", (folder / "report.md").read_text())
        with self.assertRaisesRegex(ValueError, "pinned proxies"):
            report.check_plan(
                plan, dict(plan, controls={**plan["controls"], "caddy": "other"})
            )
        del plan["controls"]["traefik"]
        path.write_text(json.dumps(plan))
        with self.assertRaisesRegex(ValueError, "proxy images"):
            report.load(folder)

    def test_proxy_modes(self):
        for mode in ("tcp", "udp", "hold", "hold50k"):
            self.assertEqual(proxies.engines(mode), ("go", "traefik", "nginx"))
        for native in (False, True):
            _, config, _ = proxies.control("caddy", native)
            self.assertIn("http://:80 {" if native else "http://:8080 {", config)
            self.assertEqual("redir " in config, native)
            _, _, args = proxies.control("traefik", native)
            self.assertIn(
                "--entrypoints.secure.address=:443"
                if native
                else "--entrypoints.secure.address=:8443",
                args,
            )
            self.assertEqual(any("redirections" in a for a in args), native)

    def test_default_runtime_report(self):
        folder = self.sample()
        path = folder / "plan.json"
        plan = json.loads(path.read_text())
        plan.update(
            runtime="go",
            native=True,
            native_image="default-image",
            controls={"nginx": "fixture", "traefik": "t", "caddy": "c"},
        )
        rows = report.load(folder)[2]
        for row in rows:
            row["cpu_seconds"] = 1
        text = "\n".join(report.matrix(plan, rows))
        self.assertIn("GoForj build: **default image**.", text)
        self.assertIn("- GoForj: `default-image`", text)
        self.assertNotIn("**standard**", text)

    def test_native_image_report(self):
        folder = self.sample()
        path = folder / "plan.json"
        plan = json.loads(path.read_text())
        plan.update(native=True, native_image="test-image")
        for variant in ("standard", "pooled"):
            path.write_text(json.dumps(plan))
            self.assertTrue(report.render(folder))
            self.assertIn(
                f"Native Go image ({variant}) `test-image`",
                (folder / "report.md").read_text(),
            )
            plan["pooled"] = True

    def test_report_rejects_pooled_override(self):
        result = subprocess.run(
            [Path(__file__).with_name("run"), "--report", self.sample(), "--pooled"],
            check=False,
            capture_output=True,
            text=True,
        )
        self.assertEqual(result.returncode, 2)
        self.assertIn("unrecognized arguments: --pooled", result.stderr)

    def test_cpu_times(self):
        (self.root / "cpu.stat").write_text(
            "usage_usec 50\nsystem_usec 10\nnr_periods 5\nuser_usec 40\n"
        )
        self.assertEqual(
            worker.cpu_times(self.root),
            {"usage_usec": 50, "user_usec": 40, "system_usec": 10},
        )

    def test_cpu_breakdown(self):
        folder = self.sample(user_cpu_seconds=0.0001, system_cpu_seconds=0.0002)
        self.assertTrue(report.render(folder))
        text = (folder / "report.md").read_text()
        self.assertIn("| events | go | 2.50 | 5.00 |", text)
        _, _, rows = report.load(folder)
        self.assertIn("FAIL", report.cpu_breakdown([dict(rows[0], verified=0)])[-1])
        self.assertEqual(report.cpu_breakdown([{}]), [])

    def test_profiles(self):
        folder = self.sample(
            proxy_allocs=20,
            proxy_bytes=400,
            gc_cycles=1,
            gc_cpu_seconds=0.02,
            pause_ns=35000,
            syscr=80,
            syscw=40,
        )
        plan, _, rows = report.load(folder)
        plan["profile"] = True
        (folder / "plan.json").write_text(json.dumps(plan))
        self.assertTrue(report.render(folder))
        text = (folder / "report.md").read_text()
        self.assertEqual(
            text.count(
                "| events | 1 | 0.50000 | 10.00 | 1 | 20.00 | 0.035 | 2.00 | 1.00 |"
            ),
            1,
        )
        baseline = self.sample(
            "profile-before",
            proxy_allocs=80,
            proxy_bytes=800,
            gc_cycles=2,
            gc_cpu_seconds=0.04,
            pause_ns=40000,
            syscr=80,
            syscw=40,
        )
        (baseline / "plan.json").write_text(json.dumps(dict(plan, started="before")))
        self.assertTrue(report.render(folder, baseline))
        comparison = (folder / "comparison.md").read_text()
        self.assertIn("| Run | Case | Trial |", comparison)
        self.assertEqual(comparison.count("| Baseline | events | 1 | 2.00000 |"), 1)
        self.assertEqual(comparison.count("| Current | events | 1 | 0.50000 |"), 1)
        self.assertIn("FAIL", report.profiles([dict(rows[0], verified=0)])[-1])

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

    def test_readme_snapshot(self):
        for path, content in readme.artifacts().items():
            with self.subTest(path=path):
                self.assertEqual(
                    path.read_text(), content, "Run python3 bench/readme.py"
                )

    def test_observations(self):
        # Preserve failed trials as evidence without admitting them as baselines.
        root = Path(__file__).resolve().parent / "observations"
        for path in root.glob("*/"):
            if (path / "samples.jsonl.gz").is_file():
                continue  # test_archived_soaks replays compressed per-minute samples.
            with self.subTest(observation=path.name):
                launch = path / "default" / "launch.json"
                if launch.is_file():
                    # test_deployment_fix_records replays the separate switch and pressure trials.
                    args = json.loads(launch.read_text())
                    meta = json.loads((launch.parent / "environment.json").read_text())
                    self.assertEqual(args[-1], meta["image"])
                    self.assertIn("dev.goforj.proxy=go-v1", args)
                    self.assertNotIn("dev.goforj.ingress.variant=pooled", args)
                    continue
                if (path / "run-native" / "environment.json").is_file():
                    runs = sorted(path.glob("run-*"))
                    tables = "\n".join(replay.tables(runs))
                    self.assertIn(tables, (path / "report.md").read_text())
                    continue
                dest = self.root / path.name
                dest.mkdir()
                for name in ("plan.json", "samples.jsonl"):
                    shutil.copyfile(path / name, dest / name)
                self.assertFalse(report.render(dest))
                for name in ("report.md", "results.csv"):
                    self.assertEqual(
                        (dest / name).read_bytes(), (path / name).read_bytes()
                    )
                with self.assertRaisesRegex(
                    ValueError, "Baseline contains failed samples"
                ):
                    report.render(dest, path)

    def test_checked_in_records(self):
        records = Path(__file__).resolve().parent / "records"
        folders = sorted(path for path in records.iterdir() if path.is_dir())
        self.assertTrue(folders)
        by_start = {report.load(path)[0]["started"]: path for path in folders}
        for path in folders:
            with self.subTest(record=path.name):
                ref = path / "baseline.txt"
                baseline = None
                if ref.exists():
                    started = ref.read_text().strip()
                    self.assertIn(started, by_start, "Include the baseline record")
                    baseline = by_start[started]
                generated = report.record(path, self.root, path.name, baseline)
                self.assertEqual(
                    {file.name for file in generated.iterdir()},
                    {file.name for file in path.iterdir()},
                )
                for file in generated.iterdir():
                    original = path / file.name
                    self.assertEqual(
                        file.read_bytes(), original.read_bytes(), str(original)
                    )

    def test_record_comparison(self):
        source = self.sample()
        baseline = self.sample("control", rate=10, verified=20)
        dest = report.record(source, self.root, "candidate", baseline)
        self.assertEqual((dest / "baseline.txt").read_text(), "control\n")
        self.assertIn("+100.0%", (dest / "comparison.md").read_text())
        with self.assertRaises(ValueError):
            report.record(
                source, self.root, "mismatch", self.sample("other", host="arm64")
            )
        self.assertFalse((self.root / "mismatch").exists())

    def test_mismatched_workloads(self):
        plan = report.load(self.sample())[0]
        with self.assertRaisesRegex(ValueError, "driver.*--report.*fresh baseline"):
            report.check_plan(plan, dict(plan, workload="previous-driver"))
        for key in ("repeat", "seconds", "image", "cases"):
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

    def test_tls_capacity_case_is_opt_in(self):
        runner = runpy.run_path(str(Path(__file__).with_name("run")))
        self.assertEqual(runner["CASES"]["tls2k"], 2000)
        self.assertNotIn("tls2k", runner["DEFAULTS"])
        self.assertEqual(proxies.engines("tls2k"), tuple(proxies.NAMES))

    def test_heap_probe(self):
        runner = runpy.run_path(str(Path(__file__).with_name("run")))
        for heap in (False, True):
            runner["package_native"](self.root, True, heap)
            with tarfile.open(self.root / "native.tar") as archive:
                self.assertIn("bench_profile.go", archive.getnames())
                self.assertFalse(any(name.startswith("pooled/") for name in archive.getnames()))
                self.assertTrue(any(name.startswith("internal/transport/") for name in archive.getnames()))
                self.assertEqual("bench_heap.go" in archive.getnames(), heap)
            row = {"mode": "http", "trial": 1, "cpu_profile": "Y3B1"}
            if heap:
                row["heap_profile"] = "aGVhcA=="
            runner["save_profiles"](self.root, row, heap)
            self.assertEqual(row, {"mode": "http", "trial": 1})
            self.assertEqual((self.root / "http-1.cpu.pprof").read_bytes(), b"cpu")
            self.assertEqual((self.root / "http-1.heap.pprof").exists(), heap)
        self.assertEqual((self.root / "http-1.heap.pprof").read_bytes(), b"heap")

    def test_heap_report(self):
        rows = [
            {
                "engine": "go",
                "mode": "http",
                "trial": 1,
                "verified": 0,
                "heap_alloc": 2**20,
                "heap_inuse": 2**21,
                "stack_inuse": 2**19,
                "runtime_bytes": 2**22,
            },
            {"engine": "nginx"},
        ]
        values = "| http | 1 | 1.00 | 2.00 | 0.50 | 4.00 |"
        self.assertEqual(report.profiles(rows)[-1], values)
        self.assertEqual(
            report.profiles(rows, rows)[-2:],
            ["| Baseline " + values, "| Current " + values],
        )

    def test_client_override(self):
        runner = runpy.run_path(str(Path(__file__).with_name("run")))
        select = runner["workload_clients"]
        self.assertEqual(select(["http"], None), {"http": 64})
        self.assertEqual(list(select(None, None)), runner["DEFAULTS"])
        for mode in ("http", "api", "tls", "tcp", "udp"):
            for count in (1, 512, 2048):
                self.assertEqual(select([mode], count), {mode: count})
            baseline = {"cases": {mode: 4}}
            self.assertEqual(select([mode], None, baseline), {mode: 4})
            self.assertEqual(select([mode], 8, baseline), {mode: 8})
        self.assertEqual(select(["tcp"], None), {"tcp": 1000})
        self.assertEqual(select(["udp"], None), {"udp": 256})
        baseline = {"cases": {"http": 4}}
        self.assertEqual(select(["tls"], None, baseline), select(["tls"], None))

    def test_cli_rejects_conflicting_settings(self):
        runner = Path(__file__).with_name("run").resolve()
        for args in (
            ["--native"],
            ["--pooled"],
            ["--report", "run", "--seconds", "5"],
            ["--report", "run", "--host", "lab"],
            ["--report", "run", "--clients", "2"],
            ["--report", "run", "--heap"],
            ["--clients", "1"],
            ["--cases", "tls", "api", "--clients", "1"],
            ["--cases", "hold", "--clients", "2"],
            ["--cases", "http", "--clients", "0"],
            ["--cases", "api", "--clients", "2049"],
            ["--cases", "tcp", "udp", "--clients", "16"],
            ["--cases", "tcp", "--clients", "0"],
            ["--cases", "udp", "--clients", "2049"],
            ["--cases", "api", "api"],
            ["--repeat", "0"],
            ["--seconds", "301"],
        ):
            result = subprocess.run(
                [runner, *args], cwd=self.root, capture_output=True, check=False
            )
            self.assertEqual(result.returncode, 2)
