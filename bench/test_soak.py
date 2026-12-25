"""Check the long-running Docker orchestration without needing a Docker daemon."""

import argparse
import collections
import contextlib
import io
import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from unittest.mock import Mock, patch

import soak


class Soak(unittest.TestCase):
    def setUp(self):
        scratch = tempfile.TemporaryDirectory()
        self.addCleanup(scratch.cleanup)
        self.output = Path(scratch.name)
        self.driver = self.output / "app"
        self.driver.write_bytes(b"test")
        self.calls = []
        self.minutes = collections.Counter()
        self.fault = ""

    def docker(self, *args):
        self.calls.append(args)
        if args[:2] == ("network", "create"):
            self.assertIn("--internal", args)
            return args[-1]
        if args[0] == "run":
            self.assertNotIn("-p", args)
            self.assertNotIn("--publish", args)
            self.assertEqual(args[args.index("--cpus") + 1], "1")
            self.assertEqual(args[args.index("--memory") + 1], "256m")
            return args[args.index("--name") + 1]
        if args[0] == "exec" and args[3] == "status":
            self.minutes["status"] += 1
            if self.fault == "certificate" and self.minutes["status"] == 5:
                raise subprocess.CalledProcessError(1, "ingress status")
            return '{"expires":"2026-12-25T10:15:00Z"}'
        if args[0] == "logs":
            self.minutes[args[-1]] += 1
            return json.dumps(
                {
                    "minute": 0 if self.fault == "gap" else self.minutes[args[-1]],
                    "traffic": {"api": {"errors": int(self.fault == "exchange")}},
                }
            )
        if args[0] == "wait":
            return "1" if self.fault == "driver" else "0"
        return "test"

    def exercise(self, fault="", minutes=1):
        self.fault = fault
        args = argparse.Namespace(
            minutes=minutes,
            native="native-image",
            pooled="pooled-image",
            driver=self.driver,
        )
        with (
            patch.object(soak, "docker", self.docker),
            patch.object(soak, "wait_until"),
            patch.object(soak, "resource_paths", return_value=(None, None)),
            patch.object(soak, "resources", return_value={"oom_kills": 0}),
            patch.object(subprocess, "run"),
            contextlib.redirect_stdout(io.StringIO()),
        ):
            soak.execute(args, self.output)

    def check_cleanup(self):
        nets = {a[-1] for a in self.calls if a[:2] == ("network", "create")}
        containers = {a[a.index("--name") + 1] for a in self.calls if a[0] == "run"}
        self.assertEqual(len(nets), 5)
        self.assertEqual(len(containers), 17)
        self.assertEqual(
            nets, {a[-1] for a in self.calls if a[:2] == ("network", "rm")}
        )
        self.assertEqual(containers, {a[-1] for a in self.calls if a[0] == "rm"})

    def test_samples_switch_and_drain(self):
        self.exercise(minutes=6)
        plan = json.loads((self.output / "plan.json").read_text())
        self.assertEqual(set(plan["image_ids"]), set(soak.ENGINES))
        self.assertEqual(plan["minutes"], 6)
        samples = [
            json.loads(line)
            for line in (self.output / "samples.jsonl").read_text().splitlines()
        ]
        self.assertEqual(len(samples), 35)
        switches = [a[-1] for a in self.calls if a[0] == "exec" and "--upstream" in a]
        self.assertEqual(
            switches, ["backend:7000"] * 2 + ["backend:7001"] * 2 + ["backend:7000"] * 2
        )
        self.assertEqual(sum("drain" in a for a in self.calls), 4)
        self.check_cleanup()

    def test_late_or_failed_driver_aborts_and_cleans_up(self):
        for fault, message in (("gap", "missing minute"), ("driver", "driver failed")):
            with (
                self.subTest(fault=fault),
                self.assertRaisesRegex(RuntimeError, message),
            ):
                self.exercise(fault)
            self.check_cleanup()
            self.calls.clear()
            self.minutes.clear()

    def test_failures_remain_visible_after_recovery(self):
        for fault in ("certificate", "exchange"):
            with self.subTest(fault=fault):
                self.exercise(fault, 2)
            records = (self.output / "samples.jsonl").read_text().splitlines()
            self.assertEqual(len(records), 15)
            self.assertIn(
                '"certificate_error":true' if fault == "certificate" else '"errors":1',
                records[5],
            )
            self.check_cleanup()
            self.calls.clear()
            self.minutes.clear()

    def test_retry_stops_after_readiness_or_limit(self):
        error = subprocess.CalledProcessError(1, "not ready")
        with patch.object(soak.time, "sleep"):
            self.assertEqual(soak.ready(Mock(side_effect=[error, "ready"])), "ready")
            failure = Mock(side_effect=error)
            with self.assertRaises(subprocess.CalledProcessError):
                soak.ready(failure)
            self.assertEqual(failure.call_count, 30)

    def test_cgroup_and_network_counters(self):
        for name, data in {
            "memory.stat": "anon 400\nsock 8",
            "memory.events": "oom_kill 0",
            "cpu.stat": "usage_usec 123\nthrottled_usec 6",
            "memory.current": "550",
            "pids.current": "8",
            "net/tcp": "header\n0 a b 01\n1 a b 06",
            "net/tcp6": "header\n0 a b 01",
            "net/udp": "header\n0 a b 07",
            "fd/0": "",
        }.items():
            path = self.output / name
            path.parent.mkdir(exist_ok=True)
            path.write_text(data)
        stats = soak.resources(self.output, self.output)
        self.assertEqual(
            stats,
            {
                "anon_bytes": 400,
                "socket_bytes": 8,
                "memory_bytes": 550,
                "cpu_us": 123,
                "throttled_us": 6,
                "oom_kills": 0,
                "tasks": 8,
                "open_fds": 1,
                "tcp_sockets": 2,
                "udp_sockets": 1,
            },
        )
        with (
            patch("os.listdir", side_effect=PermissionError),
            patch.object(Path, "exists", side_effect=PermissionError),
        ):
            restricted = soak.resources(self.output, self.output)
        self.assertEqual(
            restricted,
            {
                k: v
                for k, v in stats.items()
                if k not in {"open_fds", "tcp_sockets", "udp_sockets"}
            },
        )

    def test_cli_duration_limit(self):
        for minutes in ("0", "1441"):
            argv = [
                "soak.py",
                "--native",
                "n",
                "--pooled",
                "p",
                "--driver",
                str(self.driver),
                "--output",
                str(self.output / "run"),
                "--minutes",
                minutes,
            ]
            with (
                patch.object(sys, "argv", argv),
                contextlib.redirect_stderr(io.StringIO()),
                self.assertRaises(SystemExit) as error,
            ):
                soak.main()
            self.assertEqual(error.exception.code, 2)
            self.assertFalse((self.output / "run").exists())

    def test_signal_unwinds_cleanup_stack(self):
        with self.assertRaises(InterruptedError):
            soak.interrupt()

    def test_build_only_missing_inputs(self):
        args = argparse.Namespace(native=None, pooled="existing", driver=None)
        with (
            patch.object(subprocess, "run") as compile_driver,
            patch.object(
                subprocess, "check_output", return_value="native-id\n"
            ) as build_image,
        ):
            soak.build(args, self.output)
        self.assertEqual(compile_driver.call_args.kwargs["env"]["GOWORK"], "off")
        self.assertEqual(compile_driver.call_args.kwargs["env"]["CGO_ENABLED"], "0")
        self.assertEqual(args.driver, self.output / "driver")
        self.assertEqual(build_image.call_count, 1)
        self.assertIn("native", build_image.call_args.args[0])
        self.assertEqual((args.native, args.pooled), ("native-id", "existing"))

        args.driver = self.driver
        with (
            patch.object(subprocess, "run") as compile_driver,
            patch.object(subprocess, "check_output") as build_image,
        ):
            soak.build(args, self.output)
        self.assertEqual(args.driver, self.driver.resolve())
        compile_driver.assert_not_called()
        build_image.assert_not_called()

    def test_default_run_and_report_path(self):
        with (
            patch.object(sys, "argv", ["soak.py"]),
            patch.object(soak, "HERE", self.output),
            patch.object(soak.signal, "signal"),
            patch.object(soak.platform, "system", return_value="Linux"),
            patch.object(Path, "is_file", return_value=True),
            patch.object(soak, "build"),
            patch.object(soak, "execute") as execute,
            patch.object(soak, "finish") as finish,
        ):
            soak.main()
        args, folder = execute.call_args.args
        self.assertEqual(args.minutes, 240)
        self.assertEqual(folder.parent, self.output / "results")
        self.assertTrue(folder.is_dir())
        finish.assert_called_once_with(folder)

    def test_cli_refuses_an_unsuitable_host_or_existing_directory(self):
        for system, cgroup, reason in [
            ("Darwin", True, "Linux Docker host"),
            ("Linux", False, "cgroup v2"),
            ("Linux", True, "already exists"),
        ]:
            with (
                self.subTest(system=system, cgroup=cgroup),
                patch.object(soak.platform, "system", return_value=system),
                patch.object(Path, "is_file", return_value=cgroup),
                patch.object(sys, "argv", ["soak.py", "--output", str(self.output)]),
                contextlib.redirect_stderr(io.StringIO()) as errors,
                self.assertRaises(SystemExit) as exit_status,
            ):
                soak.main()
            self.assertEqual(exit_status.exception.code, 2)
            self.assertIn(reason, errors.getvalue())

    def test_build_failures_stop_before_startup(self):
        for error in (
            subprocess.CalledProcessError(1, "docker", stderr="build failed"),
            OSError("failed"),
        ):
            with (
                self.subTest(error=error),
                patch.object(
                    sys, "argv", ["soak.py", "--output", str(self.output / "run")]
                ),
                patch.object(soak.signal, "signal"),
                patch.object(soak.platform, "system", return_value="Linux"),
                patch.object(Path, "is_file", return_value=True),
                patch.object(soak, "build", side_effect=error),
                patch.object(soak, "execute") as execute,
                self.assertRaisesRegex(SystemExit, "failed"),
            ):
                soak.main()
            execute.assert_not_called()
