# Managed HTTPS on a new host

The [updated CLI](https://github.com/goforj/goforj/commit/856b4f731bcf05908929f5afb96a08a96661ff65) selected standard Go with just `--domain`. All **1,055,000 requests** returned the expected response during an upgrade, a failed startup and a rollback. A separate test of the optional pooled build verified all **681,000 requests** with a slow upstream.

These follow-ups used the same Linux amd64 host as the [five-image comparison](../forj-deploy-7cd30aa/report.md) on December 26, 2026. The proxy had two CPUs and 256 MiB. Each trial used two generated GoForj apps and a private certificate issuer. Misses include unsent requests, failures and unexpected responses. Retries count extra connections acquired by the client. The p99 values cover verified fast responses from scheduled arrival during the busiest phase. Memory is the highest Docker sample across the trial.

## Switch a live route

| Image | Scheduled | Misses | Retries | Shop p99 (ms) | Ledger p99 (ms) | Peak MiB |
|---|---:|---:|---:|---:|---:|---:|
| [NGINX v0.1.0](nginx/release/switch/run.json) | 1,055,000 | 4 | 51 | 1.688 | 1.602 | 112.1 |
| [Go before](native/native/switch/run.json) | 1,055,000 | 0 | 0 | 2.543 | 2.559 | 30.0 |
| [Go default](default/native/switch/run.json) | 1,055,000 | 0 | 0 | 2.466 | 2.435 | 34.2 |

Each run sent 5,000 warmup requests, then 5,000 requests/sec for 210 seconds. The client sent 206,800 POSTs and required HTTP/2 for 263,750 requests. Shop moved from v1 to v2, rejected a candidate that exited before readiness and rolled back with the source still broken. Ledger kept its original container.

The [previous CLI](https://github.com/goforj/goforj/commit/dbe4cfb50d36e11c32d1da4a66faf16568d50f5f) reused a prestarted proxy for the first two runs. All four [lost responses](nginx/release/switch/samples.jsonl) were POSTs on reused HTTP/1.1 sockets. Three occurred during the upgrade and one during rollback. The echo handler cannot tell us whether a write committed. See the separate [SQLite and PostgreSQL write checks](../../deploy/records/856b4f73/report.md).

In the third run, the CLI built [the pinned Go source](https://github.com/goforj/ingress/commit/9076d9128191715c83d8dc02c59acac8e6c37773) on a host without a managed proxy. Its [launch arguments](default/launch.json) selected the same image ID as a plain Docker build. A test adapter replaced the public bindings and persistent volume with an isolated Docker network, a temporary volume, the private issuer and the same resource limits. It left engine selection, the image build, app deployment and traffic checks to the CLI and harness. Public DNS and public certificate renewal were outside this test.

## Keep fast requests moving while Shop slows down

| Image | Scheduled | Misses | Retries | Shop p99 (ms) | Ledger p99 (ms) | Peak MiB |
|---|---:|---:|---:|---:|---:|---:|
| [Pooled before](pooled-before/pooled/pressure/run.json) | 681,000 | 27,883 | 0 | 2,922.787 | 8.329 | 149.6 |
| [Pooled after](pooled-after/pooled/pressure/run.json) | 681,000 | 0 | 0 | 3.845 | 5.097 | 131.7 |

The [first run](pooled-before/environment.json) recorded 7,600 HTTP 502 responses, 19,169 timeouts and 1,114 skipped requests. At peak load, 3,200 requests/sec waited 500 ms each on Shop, alongside 5,000 fast requests/sec across both apps. The HTTP/1.1 listener admitted up to 2,048 connections, but only 1,024 upstream connections were available to Shop. The [second build](pooled-after/environment.json) lets a route open up to 2,048 connections on demand. The listener limit, 250 ms pool wait and single-attempt policy stayed the same. Both trials used the previous CLI with a prestarted pooled proxy.

These are single runs of the same traffic plans. The driver source stayed the same. The Go build includes the source revision, so driver hashes differ across checkouts. The original five-image table still shows the earlier builds and their failures.

On a host without a managed proxy, `forj deploy --domain shop.lab.test --ingress pooled` [started the same image](pooled-cli/launch.json) as the successful pressure test. Ledger reused it without an engine flag. The [two-app smoke test](pooled-cli/pooled/smoke/run.json) verified all 10,300 requests with zero misses or client retries. Repeat it with `--variant pooled --bootstrap --cases smoke`.

## Reproduce the checks

From the repository root, replay the samples and check the table values offline.

```sh
python3 -B -m unittest discover -s bench -p test_deploy.py
```

For live traffic, follow the [deployment lab instructions](../../deploy/README.md) with `--variant native --bootstrap --cases switch` or `--variant pooled --image IMAGE --cases pressure`. Each folder includes the CLI, image ID, source revision and driver hash in `environment.json`. The CLI's [bootstrap regression tests](https://github.com/goforj/goforj/blob/856b4f731bcf05908929f5afb96a08a96661ff65/internal/deploy/proxy_test.go) cover fresh and existing hosts.
