#!/usr/bin/env python3
"""Run the deployable Go images and pinned controls at bounded rates on Linux."""

import argparse
import contextlib
import hashlib
import json
import os
import platform
import signal
import subprocess
import sys
import tempfile
import time
import uuid
from pathlib import Path

import soak_report
from proxies import CADDY, TRAEFIK, control
from soak_report import ENGINES, GO, INTERVAL

HERE = Path(__file__).resolve().parent
ISSUER = """issuer.lab.test {
    tls internal
    acme_server {
        lifetime 15m
    }
}
"""


def docker(*args):
    return subprocess.check_output(
        ["docker", *args], text=True, timeout=60, stderr=subprocess.PIPE
    ).strip()


def wait_until(at):
    time.sleep(max(0, at - time.time()))


def manage(name, *args):
    return docker("exec", name, "ingress", *args)


def register(name, port):
    manage(
        name,
        "register",
        "--project",
        "lab",
        "--domain",
        "fixture.test",
        "--upstream",
        f"backend:{port}",
    )


def ready(fn):
    for attempt in range(30):
        try:
            return fn()
        except subprocess.CalledProcessError:
            if attempt == 29:
                raise
            time.sleep(1)


def start(stack, net, role, *args):
    name = net + "-" + role
    cid = docker(
        "run",
        "-d",
        "--name",
        name,
        "--network",
        net,
        "--network-alias",
        role,
        "--cpus",
        "1",
        "--memory",
        "256m",
        "--memory-swap",
        "256m",
        "--log-driver",
        "json-file",
        "--log-opt",
        "max-size=12m",
        "--log-opt",
        "max-file=2",
        "-e",
        "GOMAXPROCS=1",
        *args,
    )
    stack.callback(docker, "rm", "-fv", cid)
    return name


def prepare(stack, path, engine, images, driver):
    net = "ingress-soak-" + uuid.uuid4().hex[:12]
    network = docker("network", "create", "--internal", net)
    stack.callback(docker, "network", "rm", network)
    path.mkdir()
    cert = path / "cert.pem"
    start(
        stack,
        net,
        "backend",
        "-v",
        f"{driver}:/app:ro",
        "--entrypoint",
        "/app",
        images["nginx"],
        "soak-backend",
    )
    image = images[engine]
    if engine in GO:
        (path / "Issuer").write_text(ISSUER)
        ca = start(
            stack,
            net,
            "issuer.lab.test",
            "-v",
            f"{path}/Issuer:/etc/caddy/Caddyfile:ro",
            CADDY,
        )
        ready(
            lambda: docker(
                "cp", f"{ca}:/data/caddy/pki/authorities/local/root.crt", cert
            )
        )
        proxy = start(
            stack,
            net,
            "proxy",
            "--network-alias",
            "fixture.test",
            "-v",
            f"{cert}:/etc/ingress/ca.pem:ro",
            "-e",
            "INGRESS_ACME_DIRECTORY=https://issuer.lab.test/acme/local/directory",
            image,
        )
        ready(lambda: manage(proxy, "health"))
        register(proxy, 7000)
        manage(
            proxy,
            "register",
            "--project",
            "lab",
            "--listeners",
            '{"tcp:9000":"backend:7000","udp:9000":"backend:7000"}',
        )
        ready(lambda: manage(proxy, "status", "--domain", "fixture.test"))
    else:
        subprocess.run(
            [
                "openssl",
                "req",
                "-x509",
                "-newkey",
                "ec",
                "-pkeyopt",
                "ec_paramgen_curve:prime256v1",
                "-nodes",
                "-days",
                "2",
                "-keyout",
                path / "key.pem",
                "-out",
                cert,
                "-subj",
                "/CN=fixture.test",
                "-addext",
                "subjectAltName=DNS:fixture.test",
            ],
            timeout=15,
            check=True,
            stderr=subprocess.PIPE,
        )
        if engine == "nginx":
            filename = "nginx.conf"
            config = (
                (HERE / filename)
                .read_text()
                .replace("listen 8080;", "")
                .replace("listen 8443 ssl;", "listen 443 ssl;")
                .replace(
                    "http {",
                    "http {\n server { listen 80; return 308 https://$host$request_uri; }",
                )
            )
            command = [
                "--entrypoint",
                "nginx",
                "-c",
                "/nginx.conf",
                "-g",
                "daemon off;",
            ]
        else:
            filename, config, command = control(engine, True)
        (path / filename).write_text(config)
        proxy = start(
            stack,
            net,
            "proxy",
            "-v",
            f"{path}:/cert:ro",
            "-v",
            f"{path}/{filename}:/{filename}:ro",
            *command[:2],
            image,
            *command[2:],
        )
    return net, proxy, cert


def resource_paths(proxy):
    pid = docker("inspect", "-f", "{{.State.Pid}}", proxy)
    proc = Path("/proc") / pid
    group = (proc / "cgroup").read_text().split("0::")[-1].strip()
    return proc, Path("/sys/fs/cgroup" + group)


def read_pairs(path):
    return {
        k: int(v) for k, v in (line.split() for line in path.read_text().splitlines())
    }


def resources(proc, group):
    memory = read_pairs(group / "memory.stat")
    events = read_pairs(group / "memory.events")
    cpu = read_pairs(group / "cpu.stat")
    row = {
        "anon_bytes": memory["anon"],
        "socket_bytes": memory.get("sock", 0),
        "memory_bytes": int((group / "memory.current").read_text()),
        "cpu_us": cpu["usage_usec"],
        "throttled_us": cpu.get("throttled_usec", 0),
        "oom_kills": events["oom_kill"],
        "tasks": int((group / "pids.current").read_text()),
    }
    try:
        row["open_fds"] = len(os.listdir(proc / "fd"))
    except PermissionError:
        pass
    try:
        for proto in ("tcp", "udp"):
            rows = []
            for ip in ("", "6"):
                table = proc / "net" / (proto + ip)
                if table.exists():
                    rows.extend(table.read_text().splitlines()[1:])
            row[proto + "_sockets"] = sum(
                proto == "udp" or r.split()[3] == "01" for r in rows
            )
    except PermissionError:
        pass
    return row


def execute(args, output):
    nginx = next(
        line.split()[1]
        for line in (HERE.parent / "Dockerfile").read_text().splitlines()
        if line.startswith("FROM nginx:")
    )
    images = {
        "native": args.native,
        "pooled": args.pooled,
        "nginx": nginx,
        "caddy": CADDY,
        "traefik": TRAEFIK,
    }
    paths, targets, clients = {}, {}, {}
    with (
        tempfile.TemporaryDirectory(prefix="ingress-soak-") as tmp,
        contextlib.ExitStack() as stack,
    ):
        for engine in ENGINES:
            targets[engine] = prepare(
                stack, Path(tmp) / engine, engine, images, args.driver
            )
            paths[engine] = resource_paths(targets[engine][1])
        start_time = int(time.time()) + 15
        plan = {
            "start": start_time,
            "minutes": args.minutes,
            "images": images,
            "image_ids": {
                k: docker("inspect", "-f", "{{.Image}}", p)
                for k, (_, p, _) in targets.items()
            },
            "arch": platform.machine(),
            "kernel": platform.release(),
            "driver_sha256": hashlib.sha256(args.driver.read_bytes()).hexdigest(),
            "runner_sha256": hashlib.sha256(Path(__file__).read_bytes()).hexdigest(),
            "docker": docker("version", "--format", "{{.Server.Version}}"),
        }
        (output / "plan.json").write_text(json.dumps(plan, indent=2) + "\n")
        for engine, (net, _, cert) in targets.items():
            clients[engine] = start(
                stack,
                net,
                "client",
                "-v",
                f"{args.driver}:/app:ro",
                "-v",
                f"{cert}:/lab/cert.pem:ro",
                "--entrypoint",
                "/app",
                nginx,
                "soak",
                engine,
                str(start_time),
                str(args.minutes),
            )
        print(f"Starting soak. Results in {output}", flush=True)
        with (output / "samples.jsonl").open("w") as samples:
            for minute in range(args.minutes + 1):
                # Allow the final in-flight requests to finish before reading their counters.
                wait_until(
                    start_time + 60 * minute + (7 if minute == args.minutes else 2)
                )
                for engine in ENGINES:
                    proxy = targets[engine][1]
                    sample = {
                        "engine": engine,
                        "minute": minute,
                        "time": int(time.time()),
                    }
                    sample.update(resources(*paths[engine]))
                    if engine in GO:
                        try:
                            sample["expires"] = json.loads(
                                manage(proxy, "status", "--domain", "fixture.test")
                            )["expires"]
                        except subprocess.CalledProcessError:
                            # Keep recording after a failed handshake to measure the recovery interval.
                            sample["certificate_error"] = True
                    if minute:
                        line = json.loads(
                            docker("logs", "--tail", "1", clients[engine])
                        )
                        if line["minute"] != minute:
                            raise RuntimeError(f"{engine} missing minute {minute}")
                        sample["traffic"] = line["traffic"]
                    print(
                        json.dumps(sample, separators=(",", ":")),
                        file=samples,
                        flush=True,
                    )
                if minute % INTERVAL == 0 and minute < args.minutes:
                    wait_until(start_time + 60 * minute + 25)
                    for engine in GO:
                        proxy = targets[engine][1]
                        register(proxy, 7000 if (minute // INTERVAL) % 2 else 7001)
                        manage(proxy, "drain", "--domain", "fixture.test")
                if minute % 15 == 0:
                    print("Sampled minute", minute, flush=True)
        for engine, client in clients.items():
            if docker("wait", client) != "0":
                raise RuntimeError(f"{engine} driver failed")


def finish(output):
    text, passed = soak_report.report(*soak_report.load(output))
    (output / "report.md").write_text(text)
    print(text, end="")
    if not passed:
        raise SystemExit(1)


def build(args, scratch):
    """Build only missing inputs, without replacing any local image tags."""
    if args.driver:
        args.driver = args.driver.resolve(strict=True)
    else:
        args.driver = scratch / "driver"
        subprocess.run(
            ["go", "build", "-mod=readonly", "-trimpath", "-o", args.driver, "."],
            cwd=HERE,
            env=dict(os.environ, GOWORK="off", CGO_ENABLED="0", GOOS="linux"),
            check=True,
        )
    for engine in GO:
        if getattr(args, engine):
            continue
        image = subprocess.check_output(
            ["docker", "build", "--quiet", "--target", engine, "."],
            cwd=HERE.parent,
            text=True,
        ).strip()
        setattr(args, engine, image)


def interrupt(*_):
    raise InterruptedError("stopping soak")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--minutes",
        type=int,
        default=240,
        help="duration in minutes (1 to 1440, default 240)",
    )
    parser.add_argument(
        "--output",
        type=Path,
        help="new directory for results (default bench/results/soak-<UTC>)",
    )
    parser.add_argument("--native", help="use an existing native image")
    parser.add_argument("--pooled", help="use an existing pooled image")
    parser.add_argument("--driver", type=Path, help="use an existing Linux driver")
    args = parser.parse_args()
    if not 1 <= args.minutes <= 1440:
        parser.error("use 1 to 1440 minutes")
    if (
        platform.system() != "Linux"
        or not Path("/sys/fs/cgroup/cgroup.controllers").is_file()
    ):
        parser.error("run on a Linux Docker host with cgroup v2")
    if not args.output:
        args.output = (
            HERE / "results" / time.strftime("soak-%Y%m%dT%H%M%SZ", time.gmtime())
        )
    if args.output.exists():
        parser.error(f"output directory already exists: {args.output}")
    for sig in (signal.SIGHUP, signal.SIGTERM):
        signal.signal(sig, interrupt)
    try:
        with tempfile.TemporaryDirectory(prefix="ingress-driver-") as tmp:
            build(args, Path(tmp))
            args.output.mkdir(mode=0o700, parents=True)
            execute(args, args.output)
        finish(args.output)
    except subprocess.CalledProcessError as exc:
        sys.exit(exc.stderr or str(exc))
    except (OSError, RuntimeError, ValueError, subprocess.TimeoutExpired) as exc:
        sys.exit(str(exc))


if __name__ == "__main__":
    main()
