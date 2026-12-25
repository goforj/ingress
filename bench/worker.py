"""Run a fixed plan on a Linux Docker host. Only JSON records go to stdout."""

import base64
import contextlib
import json
import os
import platform
import signal
import subprocess as sp
import sys
import time
import uuid
from pathlib import Path

from proxies import control, engines


def docker(*args):
    return sp.check_output(["docker", *args], text=True, timeout=180).strip()


def emit(**fields):
    print(json.dumps(fields), flush=True)


def cgroup(name):
    pid = docker("inspect", "-f", "{{.State.Pid}}", name)
    path = Path(f"/proc/{pid}/cgroup").read_text().split("0::")[-1].strip()
    return Path("/sys/fs/cgroup" + path)


@contextlib.contextmanager
def container(network, role, image, *args, profile=False):
    cpus = {"backend": 3, "proxy": 2, "client": 4}[role]
    name = network + "-" + role
    cmd = [
        "docker",
        "run",
        "--name",
        name,
        "--network",
        network,
        "--network-alias",
        role,
        "--cpus",
        str(cpus),
        "--memory",
        "4g",
        "--ulimit",
        "nofile=400000:400000",
        "--sysctl",
        "net.ipv4.ip_local_port_range=10240 65535",
        "-e",
        f"GOMAXPROCS={cpus}",
        "-v",
        f"{Path.cwd()}/app:/app:ro",
    ]
    if role == "proxy":
        cmd += [
            "-v",
            f"{Path.cwd()}/cert:/cert:ro",
            "-v",
            f"{Path.cwd()}/active.conf:/nginx.conf:ro",
        ]
    if role == "client":
        cmd += ["-v", f"{Path.cwd()}/cert/cert.pem:/lab/cert.pem:ro"]
    else:
        cmd.append("-d")
    if profile:
        cmd += ["-v", f"{Path.cwd()}/measure:/measure", "-e", "INGRESS_PROFILE=1"]
    if args == ("native",):
        cmd += ["-v", f"{Path.cwd()}/data:/data", network]
    elif args and args[0] in ("caddy", "traefik"):
        filename, config, command = control(*args)
        Path(filename).write_text(config)
        cmd += [
            "-v",
            f"{Path.cwd()}/{filename}:/{filename}:ro",
            *command[:2],
            image,
            *command[2:],
        ]
    elif args == ("nginx",):
        cmd += [
            "--entrypoint",
            "nginx",
            image,
            "-c",
            "/nginx.conf",
            "-g",
            "daemon off;",
        ]
    else:
        cmd += ["--entrypoint", "/app", image, role, *args]
    try:
        if role == "client":
            with sp.Popen(cmd, stdout=sp.PIPE, text=True) as proc:
                try:
                    yield proc
                finally:
                    if proc.poll() is None:
                        proc.terminate()
        else:
            sp.check_output(cmd, timeout=30)
            time.sleep(0.5)
            if docker("inspect", "-f", "{{.State.Running}}", name) != "true":
                raise RuntimeError(docker("logs", name))
            if args == ("native",):
                for flag, value in [
                    ("--domain", "fixture.test"),
                    ("--listen", "tcp:9000"),
                    ("--listen", "udp:9000"),
                ]:
                    docker(
                        "exec",
                        name,
                        "ingress",
                        "register",
                        "--project",
                        "lab",
                        flag,
                        value,
                        "--upstream",
                        "backend:7000",
                    )
            yield name
    finally:
        docker("rm", "-fv", name)


def cpu_times(group):
    return {
        name: int(value)
        for name, value in (
            line.split() for line in (group / "cpu.stat").read_text().splitlines()
        )
        if name in ("usage_usec", "user_usec", "system_usec")
    }


def measure(network, plan, engine, mode, clients):
    image = plan["image"]
    limit = max(2048, clients * 2)
    config = Path("nginx.conf").read_text()
    if plan.get("native"):
        config = (
            config.replace("listen 8080;", "listen 443 ssl;")
            .replace("listen 8443 ssl;", "")
            .replace(
                "http {",
                "http {\n server { listen 80; return 308 https://$host$request_uri; }",
            )
            .replace(
                "proxy_set_header Connection",
                "proxy_set_header Host $host;\n   proxy_set_header X-Real-IP $remote_addr;\n   proxy_set_header X-Forwarded-Port 443;\n   proxy_set_header Connection",
            )
        )
    Path("active.conf").write_text(
        config.replace("worker_connections 2048", f"worker_connections {limit}")
    )
    args = ["nginx"] if engine == "nginx" else []
    if plan.get("native") and engine == "go":
        args = ["native"]
    profile = plan.get("profile") and engine == "go"
    if profile:
        Path("measure").mkdir(exist_ok=True)
        Path("measure/probe").unlink(missing_ok=True)
    if engine in ("caddy", "traefik"):
        args = [engine, plan["native"]]
    proxy_image = plan["controls"].get(engine, image)
    with container(network, "proxy", proxy_image, *args, profile=profile) as proxy:
        group = cgroup(proxy)

        with container(
            network,
            "client",
            image,
            "redirect301"
            if plan["native"] and engine == "traefik" and mode == "http"
            else mode,
            str(clients),
            str(plan["seconds"]),
            *(["native"] if plan.get("native") else []),
            profile=profile,
        ) as proc:
            if proc.stdout.readline().strip() != "ready":
                print(
                    sp.check_output(
                        ["docker", "logs", proxy], stderr=sp.STDOUT, text=True
                    )[:500],
                    file=sys.stderr,
                )
                raise RuntimeError(f"{engine} {mode} warmup failed")
            before = cpu_times(group)
            peak = 0
            while proc.poll() is None:
                peak = max(peak, int((group / "memory.current").read_text()))
                time.sleep(0.2)
            if proc.returncode:
                raise RuntimeError(f"{engine} {mode} failed")
            after = cpu_times(group)
            result = json.load(proc.stdout)
            if profile:
                result["cpu_profile"] = base64.b64encode(
                    Path("measure/cpu.pprof").read_bytes()
                ).decode()
            return dict(
                result,
                peak_bytes=peak,
                cpu_seconds=(after["usage_usec"] - before["usage_usec"]) / 1e6,
                user_cpu_seconds=(after["user_usec"] - before["user_usec"]) / 1e6,
                system_cpu_seconds=(after["system_usec"] - before["system_usec"]) / 1e6,
            )


def interrupted(*_):
    raise RuntimeError("benchmark interrupted or timed out")


def main():
    for sig in (signal.SIGTERM, signal.SIGHUP, signal.SIGALRM):
        signal.signal(sig, interrupted)
    plan = json.loads(Path("plan.json").read_text())
    image = plan["image"]
    if not Path("/sys/fs/cgroup/cgroup.controllers").exists():
        raise RuntimeError("Run on a Linux Docker host with cgroup v2")
    for pinned in plan["controls"].values():
        docker("pull", pinned)
    emit(
        kind="host",
        arch=platform.machine(),
        kernel=platform.release(),
        cpus=os.cpu_count(),
        cpu_model=next(
            (
                line.split(":", 1)[1].strip()
                for line in Path("/proc/cpuinfo").read_text().splitlines()
                if line.startswith("model name") and ":" in line
            ),
            "unknown",
        ),
        docker=docker("version", "--format", "{{.Server.Version}}"),
        image_id=docker("image", "inspect", "-f", "{{.Id}}", image),
    )
    Path("cert").mkdir(mode=0o700)
    sp.run(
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
            "1",
            "-keyout",
            "cert/key.pem",
            "-out",
            "cert/cert.pem",
            "-subj",
            "/CN=fixture.test",
            "-addext",
            "subjectAltName=DNS:fixture.test",
        ],
        check=True,
    )
    network = "ingress-bench-" + uuid.uuid4().hex[:12]
    docker("network", "create", "--internal", network)
    try:
        if plan.get("native"):
            cache = Path(
                "data/go-acme/https:%2F%2Facme-v02.api.letsencrypt.org%2Fdirectory"
            )
            cache.mkdir(parents=True)
            (cache / "fixture.test").write_bytes(
                Path("cert/key.pem").read_bytes() + Path("cert/cert.pem").read_bytes()
            )
            with open("native.tar", "rb") as archive:
                sp.run(
                    [
                        "docker",
                        "build",
                        "--quiet",
                        "--target",
                        "pooled" if plan.get("pooled") else "native",
                        "-t",
                        network,
                        "-",
                    ],
                    stdin=archive,
                    stdout=sp.DEVNULL,
                    check=True,
                    timeout=300,
                )
            emit(
                kind="image",
                id=docker("image", "inspect", "--format", "{{.Id}}", network),
            )
        with container(network, "backend", image):
            for i in range(plan["repeat"]):
                for mode, clients in plan["cases"].items():
                    order = engines(mode)
                    for engine in reversed(order) if i % 2 else order:
                        if mode == "hold50k":
                            ct = Path("/proc/sys/net/netfilter")
                            if (ct / "nf_conntrack_count").exists() and int(
                                (ct / "nf_conntrack_max").read_text()
                            ) - int((ct / "nf_conntrack_count").read_text()) < 110000:
                                raise RuntimeError(
                                    "Insufficient connection tracking headroom for 50,000 proxied connections"
                                )
                        emit(kind="start", engine=engine, mode=mode, trial=i + 1)
                        signal.alarm(
                            plan["seconds"] + (240 if mode == "hold50k" else 60)
                        )
                        try:
                            result = measure(network, plan, engine, mode, clients)
                        finally:
                            signal.alarm(0)
                        emit(
                            kind="sample",
                            engine=engine,
                            mode=mode,
                            trial=i + 1,
                            clients=clients,
                            **result,
                        )
    finally:
        docker("network", "rm", network)
        if plan.get("native"):
            sp.run(["docker", "image", "rm", network], stdout=sp.DEVNULL, check=False)


if __name__ == "__main__":
    main()
