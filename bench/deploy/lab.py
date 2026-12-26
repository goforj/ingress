#!/usr/bin/env python3
"""Exercise two disposable GoForj Apps on a dedicated Linux Docker daemon."""

import argparse
import contextlib
import gzip
import hashlib
import json
import os
import re
import subprocess
import sys
import tempfile
import time
import uuid
from collections import Counter
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent))
from deploy import bootstrap, receipts
from proxies import CADDY, TRAEFIK

PLANS = {
    "smoke": "smoke:5:800:200:0,mixed:5:800:200:60",
    "ramp": "warm:5:800:200:0,r1:20:800:200:0,r5:25:4000:1000:0,r10:25:8000:2000:0,r20:25:16000:4000:0,return:15:4000:1000:0",
    "switch": "warm:5:800:200:0,deploy:210:3900:1000:100",
    "drain": "warm:5:500:500:0,deploy:175:500:500:0",
    "pressure": "warm:5:800:200:0,baseline:20:1000:4000:0,slow:30:1000:4000:1000,pressure:30:1000:4000:3200,recovery:30:1000:4000:0",
}
PLANS["burst"] = PLANS["ramp"]
PLANS["rollback-drain"] = PLANS["drain"]
MIGRATED_DRAINS = {name + "-drain": name for name in receipts.COMPONENTS}
DATABASES = {name: name for name in receipts.COMPONENTS} | MIGRATED_DRAINS
DRAINS = {"drain", "rollback-drain", *MIGRATED_DRAINS}
PLANS.update(dict.fromkeys(DATABASES, receipts.PLAN))
APPS = ("shop", "ledger")
ALIASES = ["--network-alias", "shop.lab.test", "--network-alias", "ledger.lab.test"]
LIMITS = ["--cpus", "2", "--memory", "256m", "--memory-swap", "256m"]
CONTROLS = ("traefik", "caddy")
CA = "/data/caddy/pki/authorities/local/root.crt"
CONTROLLER = "internal/hello/controller.go"


def run(*args, cwd=None, **kwargs):
    return subprocess.run(
        args, cwd=cwd, check=True, text=True, stdout=subprocess.PIPE, **kwargs
    ).stdout.strip()


def docker(*args, **kwargs):
    return run("docker", *args, **kwargs)


def check(ok, message):
    if not ok:
        raise RuntimeError(message)


def create(stack, *args):
    container = docker("create", *args)
    stack.callback(docker, "rm", "-fv", container)
    return container


def network(stack, name):
    net = docker("network", "create", "--internal", name)
    stack.callback(docker, "network", "rm", net)
    return net


def remove_app(path, project):
    compose = path / "deploy/production/compose.yaml"
    if not compose.exists():
        return
    docker("compose", "-p", project, "-f", compose, "down", "--volumes", "--remove-orphans")
    labels = f"label=com.docker.compose.project={project}"
    # App and migration can share one image ID. Remove only our tags before unused builds.
    tags = docker("image", "ls", "--filter", labels, "--format", "{{.Repository}}:{{.Tag}}")
    for tag in tags.splitlines():
        if tag.startswith(project + "-") and tag.endswith(":latest"):
            docker("image", "rm", "--no-prune", tag)
    unused = docker(
        "image", "ls", "-aq", "--no-trunc", "--filter", labels, "--filter", "dangling=true"
    )
    for image in set(unused.splitlines()):
        docker("image", "rm", "--no-prune", image)
    owned = docker("network", "ls", "-q", "--filter", f"label=dev.goforj.proxy={project}")
    for net in owned.splitlines():
        if docker("network", "inspect", "--format", "{{.Name}}", net) == project + "-ingress":
            docker("network", "rm", net)


def fixture(root, name, project, database=None, *, stream=False):
    path = root / name
    run(
        "forj",
        "new",
        "--name",
        project,
        "--module",
        f"example.com/{project}",
        "--path",
        name,
        "--components",
        receipts.COMPONENTS[database] if database else "cli,web_api,docker",
        "--atlas",
        "skip",
        "--no-global",
        "--no-interaction",
        cwd=root,
    )
    controller = path / CONTROLLER
    if database:
        receipts.initialize(run, path, controller, project)
    else:
        text = controller.read_text()
        original = 'web.NewRoute(http.MethodGet, "/hello", c.Hello),'
        check(original in text and "// Hello is" in text, "unexpected generated controller")
        text = text.replace('"net/http"', '"net/http"\n"io"\n"strings"\n"time"')
        text = text.replace(
            original,
            original
            + """
            web.NewRoute(http.MethodPost, "/hello", c.Hello),
            web.NewRoute(http.MethodGet, "/slow", c.Hello),""",
        )
        handler = (HERE / "hello.go.tmpl").read_text().replace("APP-v1", name + "-v1")
        controller.write_text(text.split("// Hello is")[0] + handler)
    if stream:
        add_stream(controller, name)
    run("gofmt", "-w", controller)


def add_stream(controller, name):
    """Both the echo and receipt handlers can keep a request open across a switch."""
    text = controller.read_text()
    hello = 'web.NewRoute(http.MethodGet, "/hello", c.Hello),'
    check(hello in text, "missing hello route")
    imports = '"fmt"' if '"time"' in text else '"fmt"\n"time"'
    text = text.replace('"net/http"', '"net/http"\n' + imports)
    text = text.replace(hello, hello + '\nweb.NewRoute(http.MethodGet, "/stream", c.Stream),')
    handler = (HERE / "stream.go.tmpl").read_text().replace("APP-v1", name + "-v1")
    controller.write_text(text + "\n" + handler)


def proxy_options(net):
    return [
        *LIMITS, "--network", net, *ALIASES, "-e",
        "INGRESS_ACME_DIRECTORY=https://issuer.lab.test/acme/local/directory",
    ]


def serve(stack, root, net, image, variant):
    issuer = create(
        stack,
        "--network",
        net,
        "--network-alias",
        "issuer.lab.test",
        "--cpus",
        "0.5",
        "--memory",
        "128m",
        CADDY,
    )
    (root / "Caddyfile").write_text("issuer.lab.test {\n tls internal\n acme_server\n}\n")
    docker("cp", root / "Caddyfile", issuer + ":/etc/caddy/Caddyfile")
    docker("start", issuer)
    cert = root / "ingress/ca.pem"
    cert.parent.mkdir()
    for _ in range(30):
        try:
            docker("cp", issuer + ":" + CA, cert, stderr=subprocess.DEVNULL)
            break
        except subprocess.CalledProcessError:
            time.sleep(0.2)
    check(cert.is_file(), "issuer failed to start")
    if image is None:
        return issuer, None, cert
    owner = "nginx-v1" if variant == "release" else "go-v1"
    labels = ["--label", "dev.goforj.proxy=" + owner]
    if variant == "pooled":
        labels.extend(["--label", "dev.goforj.ingress.variant=pooled"])
    edge = create(
        stack,
        "--name",
        "forj-ingress",
        *labels,
        *proxy_options(net),
        image,
    )
    docker("cp", cert.parent, edge + ":/etc/")
    docker("start", edge)
    return issuer, edge, cert


def deploy_app(host, root, name, *extra, env=None):
    return run(
        "forj", "deploy", "--host", host, "--domain", name + ".lab.test",
        *extra, "--no-interaction", "--json", cwd=root / name, env=env,
    )


def first_deployment(stack, root, net, args):
    """Leave the engine unspecified for the default run and explicitly opt into pooling."""
    env = bootstrap.environment(root, args.host, proxy_options(net), args.variant)
    extra = ["--ingress", "pooled"] if args.variant == "pooled" else []
    folder = root / "bootstrap"
    edge = None
    try:
        result = json.loads(deploy_app(args.host, root, "shop", *extra, env=env))
    finally:
        if (folder / "edge.id").is_file():
            edge = (folder / "edge.id").read_text()
            stack.callback(docker, "rm", "-fv", edge)
    check(edge, "CLI did not create the managed proxy")
    check(result.get("proxy") == args.variant, f"expected {args.variant} Go Ingress")
    launch = (folder / "launch.json").read_text()
    image = docker("inspect", "-f", "{{.Image}}", edge)
    check(image == json.loads(launch)[-1], "running image differs from CLI selection")
    (args.output / "launch.json").write_text(launch)
    return edge, image


def tagged(project, *filters):
    args = ["--filter", f"label=com.docker.compose.project={project}"]
    for item in filters:
        args.extend(["--filter", item])
    return docker("ps", "-aq", *args)


def identity(project):
    service = tagged(
        project,
        "label=com.docker.compose.service=app",
        "label=com.docker.compose.oneoff=False",
        "health=healthy",
    )
    return docker("inspect", "--format", "{{.Id}} {{.State.StartedAt}} {{.RestartCount}}", service)


def probe(issuer, name, version):
    body = docker(
        "exec",
        issuer,
        "curl",
        "-fsS",
        "--max-time",
        "5",
        "--cacert",
        CA,
        f"https://{name}.lab.test/api/v1/hello",
    )
    check(body == f"{name}-v{version}", f"wrong {name} revision")


def verify_stream(result):
    """A successful drain exercise needs every ordered event from the old release."""
    version = 2 if result.name == "rollback-drain" else 1
    expected = "".join(f"data: shop-v{version} {index}\n\n" for index in range(75))
    # The archived copy keeps the final blank SSE line intact in a compressed fixture.
    path = result / "stream.txt"
    data = (
        path.read_bytes()
        if path.is_file()
        else gzip.decompress((result / "stream.txt.gz").read_bytes())
    )
    check(data == expected.encode(), "truncated or mixed event stream")


def check_deadline(attempt, project, case):
    """The original stream benchmark predates the CLI recovery guidance."""
    rollback = case == "rollback-drain"
    message = attempt.stderr + (attempt.stdout if rollback else "")
    check(
        attempt.returncode
        and (rollback or not attempt.stdout)
        and "requests still active on shop.lab.test" in message,
        "expected the native drain deadline",
    )
    if rollback or case in MIGRATED_DRAINS:
        check(
            f"HTTPS for shop.lab.test points to {project}-handoff." in message
            and "retry the same command" in message,
            "missing active destination or safe retry guidance",
        )


def drain_and_retry(shop, project, issuer, result, mark):
    """Exceed the drain deadline without abandoning a streaming response or stopping the old App."""
    rollback = result.name == "rollback-drain"
    command = ["forj", "deploy:rollback"] if rollback else ["forj", "deploy", "--json"]
    serving = identity(project)
    url = "https://shop.lab.test/api/v1/stream"
    request = [
        "docker",
        "exec",
        issuer,
        "curl",
        "-fsSN",
        "--http1.1",
        "--max-time",
        "100",
        "--cacert",
        CA,
        url,
    ]
    with subprocess.Popen(request, stdout=subprocess.PIPE, text=True) as stream:
        first = stream.stdout.readline()
        check(first == f"data: shop-v{2 if rollback else 1} 0\n", "old stream did not start")
        mark("stream")
        attempt = subprocess.run(
            command,
            cwd=shop,
            text=True,
            capture_output=True,
            check=False,
            timeout=100,
        )
        check_deadline(attempt, project, result.name)
        mark("deadline")
        probe(issuer, "shop", 1 if rollback else 2)
        probe(issuer, "ledger", 1)
        if rollback:
            status = run("forj", "deploy:status", cwd=shop)
            check(
                f"{project}-handoff:3000" in status
                and "forj deploy:rollback" in status
                and "Repair " not in status,
                "status did not offer to resume the rollback",
            )
            mark("resume")
        check(identity(project) == serving, "replaced the App before its stream finished")
        check(stream.poll() is None, "stream ended before the new route served traffic")
        (result / "stream.txt").write_text(first + stream.stdout.read())
        check(stream.wait(timeout=10) == 0, "stream request failed")
    verify_stream(result)
    mark("retry")
    run(*command, cwd=shop)


def switch(root, projects, issuer, driver, result):
    """Change Shop under traffic and verify that Ledger keeps its original instance."""
    database = result.name in DATABASES
    shop = root / "shop"
    file = shop / CONTROLLER
    launcher = shop / "internal/cmd/run_cmd.go"
    controller, original = file.read_text(), launcher.read_text()
    ledger = identity(projects["ledger"])
    events = {}

    def mark(action):
        events[action] = time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime())
        print(events[action], action, flush=True)

    def verify(version):
        check(
            docker("inspect", "--format", "{{.State.Running}}", driver) == "true",
            "traffic ended early",
        )
        probe(issuer, "shop", version)
        probe(issuer, "ledger", 1)
        check(identity(projects["ledger"]) == ledger, "Ledger changed")
        label = "label=dev.goforj.handoff=" + projects["shop"]
        check(not docker("ps", "-aq", "--filter", label), "handoff container remains")

    def handoff(*cmd):
        result = subprocess.run(["forj", *cmd], cwd=shop, text=True, capture_output=True, check=False)
        check(
            result.returncode == 0 and "Checking replacement for shop.lab.test" in result.stderr,
            "expected a live handoff during " + cmd[0],
        )

    try:
        verify(1)
        if database:
            receipts.expand(run, shop)
        file.write_text(controller.replace('"shop-v1"', '"shop-v2"'))
        mark("upgrade")
        if result.name in DRAINS and result.name != "rollback-drain":
            drain_and_retry(shop, projects["shop"], issuer, result, mark)
        elif database:
            run("forj", "deploy", "--json", cwd=shop)
        else:
            handoff("deploy", "--json")
        mark("upgraded")
        verify(2)
        if result.name in ("drain", "rollback-drain"):
            mark("rollback")
            if result.name == "rollback-drain":
                prior = json.loads(run("forj", "deploy:status", "--json", cwd=shop))
                # Recovery must use the saved build even when the Project no longer compiles.
                file.write_text("package hello\nfunc intentionallyBroken(\n")
                drain_and_retry(shop, projects["shop"], issuer, result, mark)
                current = json.loads(run("forj", "deploy:status", "--json", cwd=shop))
                check(
                    current["upstream"] == projects["shop"] + "-web:3000"
                    and current["current"]["id"] == prior["previous"]["id"]
                    and current["previous"]["id"] == prior["current"]["id"],
                    "the main route or saved release history did not recover",
                )
            else:
                handoff("deploy:rollback")
            verify(1)
            mark("verified")
            return events
        if database:
            # Deploy the original handler on the expanded schema. Database rollback stays disabled.
            file.write_text(controller)
            mark("redeploy")
            run("forj", "deploy", "--json", cwd=shop)
            verify(1)
            mark("verified")
            return events
        serving = identity(projects["shop"])
        descriptor = shop / "deploy/production/compose.yaml"
        saved = descriptor.read_bytes()
        check("if len(c.runtimes) == 0 {" in original, "unexpected generated launcher")
        launcher.write_text(original.replace("if len(c.runtimes) == 0 {", "if len(c.runtimes) > 0 {"))
        mark("reject")
        result = subprocess.run(
            ["forj", "deploy", "--json"], cwd=shop, text=True, capture_output=True, check=False
        )
        check(
            result.returncode
            and not result.stdout
            and "HTTPS still points to the previous service" in result.stderr,
            "expected startup failure before routing",
        )
        mark("rejected")
        verify(2)
        check(
            saved == descriptor.read_bytes() and serving == identity(projects["shop"]),
            "bad replacement activated",
        )
        mark("rollback")
        handoff("deploy:rollback")
        mark("reverted")
        verify(1)
        mark("verified")
    finally:
        file.write_text(controller)
        launcher.write_text(original)
    return events


def static_proxy(stack, root, projects, engine):
    """Give each static control its own network, certificate and the same App aliases."""
    net = network(stack, "control-" + uuid.uuid4().hex[:12])
    directory = root / engine
    directory.mkdir()
    cert = directory / "cert.pem"
    run(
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
        directory / "key.pem",
        "-out",
        cert,
        "-subj",
        "/CN=shop.lab.test",
        "-addext",
        "subjectAltName=DNS:shop.lab.test,DNS:ledger.lab.test",
        stderr=subprocess.PIPE,
    )
    if engine == "caddy":
        config = directory / "Caddyfile"
        text = "{\n admin off\n auto_https off\n}\n"
        for name, project in projects.items():
            text += f"""{name}.lab.test {{
 tls /fixture/cert.pem /fixture/key.pem
 reverse_proxy {project}-web:3000 {{
  transport http {{
   compression off
   keepalive_idle_conns_per_host 1024
  }}
 }}
}}
"""
        command = ["--entrypoint", "caddy", CADDY, "run", "--config", "/fixture/Caddyfile"]
    else:
        config = directory / "routes.yml"
        text = "tls:\n  certificates:\n    - certFile: /fixture/cert.pem\n      keyFile: /fixture/key.pem\nhttp:\n  routers:\n"
        for name in projects:
            text += f'    {name}: {{entryPoints: [secure], rule: "Host(`{name}.lab.test`)", service: {name}, tls: {{}}}}\n'
        text += "  services:\n"
        for name, project in projects.items():
            text += (
                f'    {name}: {{loadBalancer: {{servers: [{{url: "http://{project}-web:3000"}}]}}}}\n'
            )
        command = [
            "--entrypoint",
            "traefik",
            TRAEFIK,
            "--entrypoints.secure.address=:443",
            "--serverstransport.maxidleconnsperhost=1024",
            "--providers.file.filename=/fixture/routes.yml",
            "--providers.file.watch=false",
            "--global.checknewversion=false",
            "--global.sendanonymoususage=false",
        ]
    config.write_text(text)
    edge = create(stack, "--network", net, *ALIASES, *LIMITS, *command)
    docker("cp", directory, edge + ":/fixture")
    for project in projects.values():
        docker("network", "connect", project + "-ingress", edge)
    docker("start", edge)
    probe_id = create(
        stack,
        "--network",
        net,
        "--entrypoint",
        "sh",
        CADDY,
        "-ec",
        'for app in shop ledger; do test "$(curl -fsS --retry 5 --retry-all-errors --max-time 3 --cacert /root.crt https://$app.lab.test/api/v1/hello)" = "$app-v1"; done',
    )
    docker("cp", cert, probe_id + ":/root.crt")
    docker("start", "-a", probe_id)
    check(docker("wait", probe_id) == "0", "static control did not route both Apps")
    return net, edge, cert


def save_samples(raw, edge, driver, dest):
    """Retain CPU and memory observations, omitting Docker names and local IDs."""
    samples = {"proxy": [], "client": []}
    for row in re.findall(r"\{[^}]+\}", raw):
        entry = json.loads(row)
        if entry["ID"] not in (driver, edge) or not entry["CPUPerc"].endswith("%"):
            continue
        role = "proxy" if entry["ID"] == edge else "client"
        samples[role].append([entry["CPUPerc"], entry["MemUsage"].split(" / ")[0]])
    check(all(samples.values()), "no Docker resource samples")
    dest.write_text(json.dumps(samples, separators=(",", ":")) + "\n")


def audit_writes(root, issuer):
    """Check every committed payload before and after recreating the Compose stack."""

    def read():
        ids = docker(
            "exec",
            issuer,
            "curl",
            "-fsS",
            "--max-time",
            "10",
            "--cacert",
            CA,
            "https://shop.lab.test/api/v1/receipts",
        )
        return receipts.reconcile(ids.splitlines())

    deployed = read()
    for operation in ("down", "up"):
        run("forj", "--env", "production", operation, cwd=root / "shop")
    probe(issuer, "shop", 1)
    return {"deployed": deployed, "recreated": read()}


def trial(root, output, routing, projects, issuer, case):
    net, edge, cert = routing
    result = output / case
    result.mkdir(parents=True)
    with contextlib.ExitStack() as stack:
        driver = create(
            stack,
            "--network",
            net,
            "--cpus",
            "3",
            "--memory",
            "512m",
            "--memory-swap",
            "512m",
            "--entrypoint",
            "/check",
            CADDY,
            "-plan",
            PLANS[case],
            "-h2",
            "25",
            *(["-burst"] if case == "burst" else []),
        )
        docker("cp", root / "check", driver + ":/check")
        docker("cp", cert, driver + ":/test-ca.pem")
        docker("start", driver)
        print("Checking", case, flush=True)
        events = {}
        with tempfile.TemporaryFile(mode="w+t") as stats:
            watcher = subprocess.Popen(
                ["docker", "stats", "--no-trunc", "--format", "{{json .}}", edge, driver],
                stdout=stats,
            )
            try:
                if case == "switch" or case in DRAINS or case in DATABASES:
                    time.sleep(7)
                    events = switch(root, projects, issuer, driver, result)
                code = docker("wait", driver, timeout=300)
            finally:
                watcher.terminate()
                watcher.wait(timeout=15)
            stats.seek(0)
            save_samples(stats.read(), edge, driver, result / "resources.json")
        logs = subprocess.run(["docker", "logs", driver], text=True, check=True, capture_output=True)
        (result / "samples.jsonl").write_text(logs.stdout)
        statuses = docker(
            "inspect",
            "--format",
            "{{.State.Status}} {{.State.ExitCode}} {{.State.OOMKilled}} {{.RestartCount}}",
            edge,
            driver,
        ).splitlines()
        info = {
            "plan": PLANS[case],
            "start": logs.stderr.split()[3],
            "http2": 25,
            "states": statuses,
            "events": events,
        }
        if case in DATABASES and code == "0":
            info["receipts"] = audit_writes(root, issuer)
        (result / "run.json").write_text(json.dumps(info, indent=2) + "\n")
        check(code == "0", "traffic client failed")
        return summarize(result, allow_oom=output.name in CONTROLS)


def summarize(result, *, allow_oom=False):
    """Reconcile each second with the plan, including omitted and failed requests."""
    meta = json.loads((result / "run.json").read_text())
    oom = allow_oom and meta["states"] == ["exited 137 true 0", "exited 0 false 0"]
    check(
        oom or meta["states"] == ["running 0 false 0", "exited 0 false 0"], "proxy or client failed"
    )
    if oom:
        print(f"{result.parent.name} exceeded its memory limit. This trial failed.")
    rows = [json.loads(s) for s in (result / "samples.jsonl").read_text().splitlines()]
    by_key = {(r["phase"], r["stream"], r["second"]): r for r in rows}
    check(len(rows) == len(by_key), "duplicate traffic sample")
    cursor = 0
    passed = not oom
    if result.name in DRAINS or meta["plan"] == PLANS["drain"]:
        database = result.name in MIGRATED_DRAINS
        plan = receipts.PLAN if database else PLANS["drain"]
        check(meta["plan"] == plan, "unexpected drain workload")
        recovery = "redeploy" if database else "rollback"
        events = ["upgrade", "stream", "deadline", "retry", "upgraded", recovery, "verified"]
        if result.name == "rollback-drain":
            events = [
                "upgrade", "upgraded", "rollback", "stream", "deadline", "resume", "retry", "verified"
            ]
        check(list(meta["events"]) == events, "incomplete stream recovery")
        verify_stream(result)
    if result.name in DATABASES or meta["plan"] == receipts.PLAN:
        check(meta["plan"] == receipts.PLAN and "receipts" in meta, "missing database verification")
        for when, record in meta["receipts"].items():
            print(f"{when}: {record['received']:,} of {record['expected']:,} writes recorded")
        passed &= receipts.verified(meta["receipts"])
    for part in meta["plan"].split(","):
        phase, seconds, *rates = part.split(":")
        end = cursor + int(seconds)
        for name, rate in zip(("shop", "ledger", "slow"), map(int, rates), strict=True):
            if not rate:
                continue
            try:
                total = by_key.pop((phase, name, -1))
                block = [by_key.pop((phase, name, i)) for i in range(cursor, end)]
            except KeyError as error:
                raise RuntimeError(f"missing sample {error}") from error
            check(
                all(r["offered"] == sum(r["counts"].values()) == rate for r in block),
                "wrong request count",
            )
            for field in ("offered", "post", "http2", "retries"):
                check(total[field] == sum(r[field] for r in block), f"wrong {field} total")
            counts, details = Counter(), Counter()
            for r in block:
                counts.update(r["counts"])
                details.update(r.get("details", {}))
            check(dict(counts) == total["counts"], "wrong outcome totals")
            check(dict(details) == total.get("details", {}), "wrong transport details")
            if details:
                check(
                    sum(details.values())
                    == sum(counts[k] for k in ("read", "connection", "timeout")),
                    "unmatched transport failures",
                )
            allowed = {"ledger-v1"} if name == "ledger" else {"shop-v1"}
            if phase == "deploy" and name != "ledger":
                allowed.add("shop-v2")
                v1 = [r["second"] for r in block if r["counts"].get("shop-v1")]
                v2 = [r["second"] for r in block if r["counts"].get("shop-v2")]
                check(
                    v1
                    and v2
                    and min(v1) < min(v2) < max(v2) < max(v1)
                    and not any(min(v2) < x < max(v2) for x in v1),
                    "wrong release order",
                )
                check("verified" in meta["events"], "incomplete rollback or redeployment")
            failures = {k: n for k, n in counts.items() if k not in allowed}
            passed &= not failures
            latency = f"{total['us'][2] / 1000:.3f} ms" if total["us"] else "n/a"
            print(
                f"{phase:10s} {name:6s} {total['offered']:>8,} scheduled   p99 {latency:>12}   "
                f"{total['retries']} retries  {failures or ''}"
            )
            if details:
                print("  ", dict(details))
        cursor = end
    check(not by_key, "unexpected samples")
    return passed


def execute(args, root, stack):
    os.environ.pop("DOCKER_CONTEXT", None)
    os.environ.pop("FORJ_INGRESS_IMAGE", None)
    os.environ["DOCKER_HOST"] = "ssh://" + args.host
    device = docker("version", "--format", "{{.Server.Os}}/{{.Server.Arch}} {{.Server.Version}}")
    arch = device.split()[0]
    check(arch in {"linux/amd64", "linux/arm64"}, "expected a Linux Docker host")
    check(
        not docker("ps", "-aq", "--filter", "name=^/forj-(ingress|proxy)$"),
        "use an isolated Docker host without forj-ingress or forj-proxy",
    )
    image = None
    variant = args.variant
    if not args.bootstrap:
        image = docker("image", "inspect", "--format", "{{.Id}}", "--", args.image)
        go = docker(
            "image", "inspect", "--format", '{{index .Config.Labels "dev.goforj.ingress"}}', image
        )
        check((go == "go-v1") == (variant != "release"), "wrong ingress image family")
    args.output.mkdir(parents=True)
    run(
        "go",
        "build",
        "-trimpath",
        "-o",
        root / "check",
        ".",
        cwd=HERE,
        env=dict(os.environ, CGO_ENABLED="0", GOOS="linux", GOARCH=arch.split("/")[1]),
    )
    report = {
        "docker": device,
        "cli": run("forj", "--version", cwd=root),
        "variant": variant,
        "image": image,
        "go": run("go", "version"),
        "source": run("git", "rev-parse", "HEAD", cwd=HERE),
        "dirty": bool(run("git", "status", "--porcelain", cwd=HERE)),
        "driver": hashlib.sha256((root / "check").read_bytes()).hexdigest(),
    }
    projects = {}
    for name in APPS:
        slug = name + uuid.uuid4().hex[:9]
        project = slug + "-production"
        label = "label=com.docker.compose.project=" + project
        check(
            not tagged(project)
            and not docker("image", "ls", "-aq", "--filter", label)
            and not docker("volume", "ls", "-q", "--filter", label)
            and not docker("network", "ls", "-q", "--filter", label)
            and not docker("network", "ls", "-q", "--filter", "label=dev.goforj.proxy=" + project),
            "test project already exists",
        )
        database = DATABASES.get(args.cases[0]) if name == "shop" else None
        fixture(root, name, slug, database, stream=name == "shop" and args.cases[0] in DRAINS)
        projects[name] = project
        stack.callback(remove_app, root / name, project)
    net = network(stack, projects["shop"] + "-edge")
    issuer, edge, cert = serve(stack, root, net, image, variant)
    if args.bootstrap:
        edge, report["image"] = first_deployment(stack, root, net, args)
    else:
        extra = ["--ingress", variant] if variant != "release" else []
        deploy_app(args.host, root, "shop", *extra)
    (args.output / "environment.json").write_text(json.dumps(report, indent=2) + "\n")
    probe(issuer, "shop", 1)
    deploy_app(args.host, root, "ledger")
    probe(issuer, "ledger", 1)
    check(docker("inspect", "--format", "{{.Id}}", "forj-ingress") == edge, "proxy was replaced")
    if variant != "release":
        reply = docker(
            "exec",
            issuer,
            "curl",
            "--max-time",
            "5",
            "-sS",
            "--http1.1",
            "--cacert",
            CA,
            "-X",
            "REPORT",
            "-w",
            " %{http_code}",
            "https://shop.lab.test/api/v1/hello",
        )
        check((reply == "unsupported method 405") == (variant == "pooled"), "wrong Go variant")
    success = True
    for case in args.cases:
        success &= trial(root, args.output / variant, (net, edge, cert), projects, issuer, case)
    if args.controls:
        for engine in CONTROLS:
            for case in args.cases:
                if case == "switch":
                    continue
                # A failed control must not contaminate the next independent workload.
                with contextlib.ExitStack() as controls:
                    temp = controls.enter_context(tempfile.TemporaryDirectory(dir=root))
                    routing = static_proxy(controls, Path(temp), projects, engine)
                    success &= trial(root, args.output / engine, routing, projects, issuer, case)
    return success


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--host", required=True, help="dedicated user@host with Docker and Compose")
    parser.add_argument("--variant", required=True, choices=("release", "native", "pooled"))
    source = parser.add_mutually_exclusive_group(required=True)
    source.add_argument("--image", help="trusted local image on the remote daemon")
    source.add_argument("--bootstrap", action="store_true", help="let forj build the Go proxy")
    parser.add_argument("--output", type=Path, required=True, help="new results directory")
    parser.add_argument("--cases", nargs="+", choices=PLANS, default=["ramp", "switch", "pressure"])
    parser.add_argument(
        "--controls", action="store_true", help="also run static cases on Traefik and Caddy"
    )
    args = parser.parse_args()
    if args.bootstrap and args.variant == "release":
        parser.error("--bootstrap requires --variant native or pooled")
    if args.output.exists() or len(args.cases) != len(set(args.cases)):
        parser.error("choose a new output directory and distinct cases")
    drains = DRAINS.intersection(args.cases)
    if drains and (len(args.cases) != 1 or args.controls or args.variant != "native"):
        parser.error(f"run {min(drains)} alone with --variant native and without --controls")
    if set(args.cases).intersection(DATABASES) and (len(args.cases) != 1 or args.controls):
        parser.error("run one database case at a time without --controls")
    if args.controls and args.cases == ["switch"]:
        parser.error("only managed GoForj images support the deployment case")
    os.umask(0o077)
    with (
        tempfile.TemporaryDirectory(prefix="forj-traffic-", dir="/tmp") as tmp,
        contextlib.ExitStack() as stack,
    ):
        return 0 if execute(args, Path(tmp), stack) else 1


if __name__ == "__main__":
    sys.exit(main())
