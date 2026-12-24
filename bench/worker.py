"""Run a fixed plan on a Linux Docker host. Only JSON records go to stdout."""

import contextlib
import json
import os
import platform
import signal
import subprocess as sp
import time
import uuid
from pathlib import Path


def docker(*args):
    return sp.check_output(["docker", *args], text=True, timeout=180).strip()


def emit(**fields):
    print(json.dumps(fields), flush=True)


def cgroup(name):
    pid = docker("inspect", "-f", "{{.State.Pid}}", name)
    path = Path(f"/proc/{pid}/cgroup").read_text().split("0::")[-1].strip()
    return Path("/sys/fs/cgroup" + path)


@contextlib.contextmanager
def container(network, role, image, *args):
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
    if args == ("nginx",):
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
            yield name
    finally:
        docker("rm", "-f", name)


def measure(network, plan, engine, mode, clients):
    image = plan["image"]
    limit = max(2048, clients * 2)
    config = Path("nginx.conf").read_text()
    Path("active.conf").write_text(
        config.replace("worker_connections 2048", f"worker_connections {limit}")
    )
    args = ["nginx"] if engine == "nginx" else []
    with container(network, "proxy", image, *args) as proxy:
        group = cgroup(proxy)

        def cpu():
            return int((group / "cpu.stat").read_text().split()[1])

        with container(
            network, "client", image, mode, str(clients), str(plan["seconds"])
        ) as proc:
            if proc.stdout.readline().strip() != "ready":
                raise RuntimeError(f"{engine} {mode} warmup failed")
            before = cpu()
            peak = 0
            while proc.poll() is None:
                peak = max(peak, int((group / "memory.current").read_text()))
                time.sleep(0.2)
            if proc.returncode:
                raise RuntimeError(f"{engine} {mode} failed")
            result = json.load(proc.stdout)
            return dict(result, peak_bytes=peak, cpu_seconds=(cpu() - before) / 1e6)


def interrupted(*_):
    raise RuntimeError("benchmark interrupted or timed out")


def main():
    for sig in (signal.SIGTERM, signal.SIGHUP, signal.SIGALRM):
        signal.signal(sig, interrupted)
    plan = json.loads(Path("plan.json").read_text())
    image = plan["image"]
    if not Path("/sys/fs/cgroup/cgroup.controllers").exists():
        raise RuntimeError("Run on a Linux Docker host with cgroup v2")
    docker("pull", image)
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
        with container(network, "backend", image):
            for i in range(plan["repeat"]):
                engines = ["go", "nginx"] if i % 2 == 0 else ["nginx", "go"]
                for mode, clients in plan["cases"].items():
                    for engine in engines:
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


if __name__ == "__main__":
    main()
