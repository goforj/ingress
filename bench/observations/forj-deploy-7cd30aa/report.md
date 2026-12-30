# Two GoForj apps on one host

**Standard Go Ingress served all 2,711,000 scheduled requests with no retries.** That includes an upgrade, a failed startup, a rollback and a separate run that kept about 1,600 slow requests in flight. The pooled Go build had lower p99 latency on the fast routes at 20,000 requests/sec. It hit limits when Shop slowed down.

For a first managed HTTP deployment with [GoForj #453](https://github.com/goforj/goforj/pull/453), choose `--ingress native` on a fresh host. The default NGINX release lost four POST responses in the deployment trial. These measurements cover two generated HTTP apps without a database. They do not establish a safe request rate for a different app.

## Read the tables

- Latency is in milliseconds, measured from each scheduled arrival to a verified response. Failed or skipped requests have no latency. Check the miss count before comparing p99.
- A miss includes an unsent request, a timeout, a transport error, an unexpected HTTP status or a response that failed verification. Retries count extra connections used by the client. They are separate from misses.
- The proxy limit was two CPUs and 256 MiB. Peak CPU and memory are the highest Docker samples. A CPU reading of 200% uses both CPUs. OOM means Docker stopped the proxy at its memory limit. Latency from a partial OOM run is omitted.
- Static Traefik and Caddy routes had no GoForj upgrade or rollback. The NGINX column uses the managed GoForj v0.1.0 release. N/A means the operation was unavailable or the measurement was incomplete.

### Fast routes

| Metric | Go native | Go pooled | Traefik | Caddy | NGINX |
| --- | ---: | ---: | ---: | ---: | ---: |
| Result | Pass | Pass | Pass | Pass | Misses |
| Shop p99 at 5k/s | 2.46 | 1.72 | 2.40 | 7.36 | 1.93 |
| Shop p99 at 10k/s | 3.63 | 2.87 | 4.37 | 9.02 | 2.34 |
| Shop p99 at 20k/s | 8.01 | 4.92 | 9.57 | 13.97 | 562.81 |
| Ledger p99 at 20k/s | 6.86 | 4.51 | 8.55 | 11.32 | 73.62 |
| All misses | 0 | 0 | 0 | 0 | 63,957 |
| Of which skipped | 0 | 0 | 0 | 0 | 63,957 |
| Client retries | 0 | 0 | 0 | 0 | 3,206 |
| Peak CPU | 169% | 163% | 181% | 195% | 210% |
| Peak MiB | 41.2 | 31.4 | 121.6 | 56.2 | 78.9 |

### Upgrade, rejected startup and rollback

| Metric | Go native | Go pooled | Traefik | Caddy | NGINX |
| --- | ---: | ---: | ---: | ---: | ---: |
| Result | Pass | Pass | N/A | N/A | Misses |
| Shop p99 | 2.95 | 1.73 | N/A | N/A | 1.74 |
| Ledger p99 | 2.93 | 1.67 | N/A | N/A | 1.66 |
| Shop slow p99 | 503.41 | 502.19 | N/A | N/A | 504.16 |
| All misses | 0 | 0 | N/A | N/A | 4 |
| Of which skipped | 0 | 0 | N/A | N/A | 0 |
| Client retries | 0 | 0 | N/A | N/A | 63 |
| Peak CPU | 128% | 104% | N/A | N/A | 123% |
| Peak MiB | 31.1 | 26.5 | N/A | N/A | 85.7 |

### Slow requests on Shop

| Metric | Go native | Go pooled | Traefik | Caddy | NGINX |
| --- | ---: | ---: | ---: | ---: | ---: |
| Result | Pass | Misses | OOM | Pass | Pass |
| Shop fast misses | 0 | 19,339 | 30,000 | 0 | 0 |
| Shop slow misses | 0 | 8,604 | 96,000 | 0 | 0 |
| Ledger misses | 0 | 0 | 120,000 | 0 | 0 |
| Shop fast p99 | 12.67 | 2,904.52 | N/A | 26.36 | 344.50 |
| Ledger p99 | 12.52 | 10.91 | N/A | 26.52 | 505.56 |
| Ledger recovery p99 | 1.86 | 2.03 | N/A | 2.86 | 1.83 |
| All misses | 0 | 27,943 | 556,603 | 0 | 0 |
| Of which skipped | 0 | 1,119 | 226,686 | 0 | 0 |
| Client retries | 0 | 0 | 62 | 0 | 9 |
| Peak CPU | 152% | 143% | 139% | 161% | 186% |
| Peak MiB | 212.6 | 155.6 | 251.7 | 254.7 | 167.1 |

## What changed during the tests

**Fast routes.** The client stepped from 1,000 to 5,000, 10,000 and 20,000 requests/sec before returning to 5,000. The top step lasted 25 seconds. The client skipped 63,957 unsent Shop requests in the NGINX run when it reached its in-flight limit. Shop took 80% of requests. Ledger took the rest.

**Live deployment.** At 5,000 requests/sec, Shop went from v1 to v2. An unhealthy candidate failed before the route changed. The CLI then restored v1 from its saved release while the checkout was still broken. Ledger kept serving from its original container. Both Go builds completed all 1,055,000 requests, including warmup. The NGINX client saw [four EOFs on reused HTTP/1.1 POST connections](run-release/release/switch/samples.jsonl). A failed response cannot establish whether the app handled a write.

**Slow requests.** Shop served 1,000 fast requests/sec and Ledger served 4,000. A separate Shop handler waited 500 ms per request. The client added 1,000 and then 3,200 of these requests per second for 30 seconds each. The pooled HTTP/1.1 path limits a route to 1,024 upstream connections and waits up to 250 ms for a slot. The client recorded 7,657 HTTP 502 responses, 19,167 timeouts and 1,119 unsent requests on Shop. Ledger had zero misses through the same proxy. Traefik reached its memory limit and its remaining scheduled traffic still counts against it.

## What happens when a request outlives the drain deadline?

A [separate native trial](stream/native/drain/run.json) kept an HTTP/1.1 event stream open for 75 seconds. The first deployment returned an error when the 30-second drain deadline expired. New requests already reached Shop v2 through its temporary container. The stream stayed on v1 and received all [75 events in order](stream/native/drain/stream.txt.gz).

After the stream closed, repeating `forj deploy` moved traffic from the temporary container to the regular Shop service. We ran `forj deploy:rollback` to restore v1. Ledger kept its original container. The client verified [180,000 scheduled requests](stream/native/drain/samples.jsonl) with zero retries, separate from the five-image comparison above.

If you see `requests still active`, leave both containers running. Check the current route with `docker exec forj-ingress ingress list` on the host. Retry the same deployment after the active requests finish. [Repeat the streaming test](../../deploy/README.md#keep-a-stream-open-during-deployment).

## Reproduce the comparison

Run the [deployment workload](../../deploy/README.md) or regenerate these tables from the repository root.

```sh
results=bench/observations/forj-deploy-7cd30aa
./bench/run deploy-report "$results/run-native" "$results/run-pooled" "$results/run-release"
```

The [client and runner](https://github.com/goforj/ingress/tree/fb446bb3c9a2d7a702bbd28cb476374343478655/bench/deploy) used the [Compose CLI](https://github.com/goforj/goforj/commit/7cd30aa9204bc2051b0910152e4859455d88992e), its pinned [Go builds](https://github.com/goforj/ingress/commit/55c7aad1a7a5262a89da617bece790ca41415bf3), GoForj Ingress v0.1.0 and the [pinned Traefik 3.8.3 and Caddy 2.11.9 images](../../../scripts/internal/lab/images.env). Each run directory includes its environment, per-second samples, release events, process states and resource measurements.

The tests ran on December 26, 2026 on one shared Debian amd64 host with an Intel Core i7-12700, Linux 6.12.113 and Docker 26.1.5. Low-rate soak tests ran in the background. The client, proxy and apps shared the host. Private HTTPS used a test CA. One quarter of requests required HTTP/2. One in five fast requests posted a 1 KiB payload. The client verified the protocol, status, app, release and payload. These single trials measure this workload. They do not rank the proxies across all configurations.

## Earlier runs

[Go development runs](initial/go) include a client with a 512-request limit per fast route. It skipped 1,162 scheduled requests in the pooled ramp. An earlier pooled pressure trial missed 27,920 requests. The [first release run](initial/release) missed six responses during deployment. Its Traefik ramp hit the memory limit before the runner could start Caddy. The [diagnostic run](initial/diagnostics) recorded eight POST responses ending in EOF, three of them on Ledger.

These files keep the original environment and runner information, including the flag for uncommitted changes. The tables above use only the matched runs with identical client binaries. The matching runner starts each static control again before the next workload.
