# Ingress benchmarks

Compare GoForj Ingress, Traefik, Caddy, and NGINX side by side. Every new run prints the same four columns in the terminal and saves them in Markdown. The tables show verified throughput, errors, p99 latency, peak memory, and CPU time per verified operation.

[Full workload sweep](observations/pooled-sweep-486fcca/report.md) · [Deployment results](observations/forj-deploy-7cd30aa/report.md) · [Run a deployment](deploy/README.md) · [Verify a checkout](#verify-a-checkout) · [Improve a workload](#improve-a-workload) · [Compare a change](#compare-a-change) · [Workloads](#choose-a-workload) · [Profiling](#profile-the-go-proxy) · [Saved results](#keep-or-replay-a-run)

For a short comparison of persistent HTTPS and mixed API requests, replace `docker@lab` with your [Linux Docker host](#set-up-the-lab). Run this from the repository root.

```sh
./bench/run --host docker@lab --pooled --cases tls api --seconds 5 --repeat 2
```

## Verify a checkout

Run all examples from the repository root. With Python 3.10 or later, you can check every named record without Docker, SSH, Go, or a network connection.

```sh
python3 -B -m unittest discover -s bench
```

The tests rebuild reports, CSV files, and comparisons in temporary directories. A passing run ends with `OK` and leaves the checkout untouched.

For the full CI checks before Docker, install Go 1.26 or later and a C compiler for the race detector. Run the following command to include all three Go modules, the pooled TLS integration and release archive checks.

```sh
./bench/verify
```

## Set up the lab

Use a Git checkout, Go 1.26 or later, Python 3.10 or later, and OpenSSH with `scp`. The runner builds a Linux binary locally for the target architecture. It copies the binary, worker, and proxy configurations to a temporary directory over SSH. For the deployable images it also copies the Docker build inputs. The remote host needs no repository checkout or Go installation.

Use a quiet amd64 or arm64 Linux host with nine CPU cores and 12 GiB available for containers. The SSH user needs access to the local Docker daemon, readable cgroup v2 metrics, Python 3.10 or later, and OpenSSL with `-addext`. Docker needs access to the pinned images and build dependencies. Replace `docker@lab` with your SSH destination. Omit `--host` to run directly on a suitable Linux machine.

```mermaid
flowchart LR
    client["Load generator<br/>4 CPUs"] --> proxy["GoForj / Traefik / Caddy / NGINX<br/>One at a time, 2 CPUs"]
    proxy --> backend["Test backend<br/>3 CPUs"]
```

The runner tests one proxy at a time on an internal Docker network. Each container has a 4 GiB memory limit. The runner creates a temporary certificate and publishes no host ports. On normal exit it removes the containers, network, and scratch files. Docker keeps cached images.

Each proxy gets the same certificate, backend, client concurrency, and resource limits. The client verifies TLS 1.3 and uses HTTP/1.1 for HTTPS. The runner pins the Traefik and Caddy images in [proxies.py](proxies.py) and NGINX in the [Dockerfile](../Dockerfile). The report includes the image digests.

The stock Caddy image has no raw TCP or UDP module. Those cells show `N/A`. HTTP redirects check the exact HTTPS destination. Traefik returns 301 for the test GET, while GoForj, Caddy, and NGINX return 308.

## Improve a workload

Start with a concrete symptom, such as rising p99 during uploads. Pick the smallest workload that reproduces it, then check the paths that share the changed code. Run from the repository root on the [same quiet Docker host](#set-up-the-lab).

| Change | Start with | Check before merging |
|---|---|---|
| HTTP forwarding, buffers or redirects | http, tls, api | Uploads, downloads, streams, fresh TLS and the other Go build |
| TCP or UDP relays | tcp, udp | Low and high concurrency, idle connections and listener changes |
| TLS policy or live routes | [Private HTTPS test](../docs/docker.md#try-native-go) | [Deployment under load](deploy/README.md) and [certificate renewal](#run-a-soak-test) |

1. **Record a clean baseline.** Use `--native` for the standard image or `--pooled` for the optional path. Omitting both tests a fixed backend. Record the same host, driver, proxy versions, concurrency and limits on both sides.
2. **Measure the cause.** Use a [CPU profile](#profile-the-go-proxy), [heap samples](#profile-memory-under-load) or a focused Go benchmark in a separate run. Write a regression test for the behavior you need to preserve. Change one thing at a time.
3. **Compare clean commits.** Commit the baseline record and candidate code before the measured rerun. Check `plan.json` for the expected commit and a false dirty flag. Use `--compare` to inherit the baseline settings. A changed driver, backend, control image or workload needs a new baseline.
4. **Check the tradeoff.** Inspect errors, p99, CPU per verified operation and peak memory alongside throughput. If all proxies move together or the gain is inside the run-to-run range, repeat the comparison. Keep failed and unsupported cells visible. Reject a faster path that drops traffic or weakens authentication, TLS, request handling or isolation.
5. **Leave the evidence.** Commit the two named records and the generated comparison. Describe the hypothesis, result, cost and decision in the PR. Preserve useful [rejected experiments](experiments/README.md) and [failed observations](#review-a-run-with-errors) separately. Keep credentials, private host details, certificates and profiles out of Git.

Run the [full sweep](../BENCHMARKS.md#run-the-comparison) on the affected build before making a broad throughput claim. For changes to shared routes or certificate handling, check both Go images under sustained traffic. [Refresh the README](#refresh-the-readme-charts) only from verified records, then run `./bench/verify`. Follow the [image release guide](../docs/releasing.md) to ship the change.

## Compare a change

A live comparison requires the same load driver on both sides. The current driver honors HTTP responses that signal the end of a connection. Records from earlier drivers still replay offline. Take a fresh baseline before testing a code change.

Start from a clean checkout. This example measures the pooled Go image with persistent HTTPS requests and mixed API calls. Pick a new record name for each baseline.

```sh
./bench/run --host docker@lab --pooled --cases tls api --seconds 5 --repeat 2 --record my-lab
```

A passing run writes `bench/records/my-lab/report.md`. Commit that directory. Make and commit the proxy change, then rerun on the same machine with a clean working tree. The runner inherits the image variant, cases, duration, and trial count from the baseline.

```sh
./bench/run --host docker@lab --compare bench/records/my-lab --record my-change
```

Open `bench/records/my-change/comparison.md`. The first five tables compare all four proxies. The trial medians show how each proxy changed against its own baseline. Look for changes in the other proxies before attributing a difference to GoForj.

### Compare the two Go images

The [GoForj CLI preview](https://github.com/goforj/goforj/pull/453) builds the standard image with `--ingress native` and the [pooled HTTP/1.1 image](../docs/docker.md#pooled-http11) with `--ingress pooled`. Check the pooled method and connection limits before choosing it. Both image IDs from the CLI on Linux amd64 matched the IDs in the [standard](records/native-idle-128/plan.json) and [pooled](records/pooled-vs-native/plan.json) benchmark plans.

These are median verified requests per second across four seven-second trials per proxy. Both runs used the same Linux host, two CPUs per proxy and the same load generator. Low-rate soak tests ran in the background. Every response passed verification.

<!-- images:start -->

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| HTTPS, standard | 54,992 | 47,899 | 36,746 | 106,098 |
| HTTPS, pooled | 106,605 | 47,957 | 36,529 | 104,769 |
| Mixed API, standard | 61,134 | 54,797 | 39,792 | 124,561 |
| Mixed API, pooled | 128,583 | 54,432 | 39,751 | 125,047 |

<!-- images:end -->

With 512 HTTPS clients and 128 mixed API clients, pooling roughly doubled GoForj throughput. NGINX used less peak memory on both workloads and had lower mixed API p99 latency. See the [standard run](records/native-idle-128/report.md) and [pooled comparison](records/pooled-vs-native/comparison.md) for latency, CPU time and memory.

To repeat both runs on your host, keep the checkout unchanged between commands.

```sh
./bench/run --host docker@lab --native --cases tls api --seconds 7 --repeat 4 --record standard
./bench/run --host docker@lab --pooled --compare bench/records/standard --record pooled
```

## Choose a workload

| Option for a new run | Go proxy under test | Use it for |
|---|---|---|
| `--pooled` | Deployable Go image with pooled HTTP/1.1 | TLS, live route lookup, and pooled forwarding |
| `--native` | Deployable Go image with the standard HTTP library | Standard HTTP forwarding, TCP, and UDP |
| Neither option | Standalone lab proxy with a fixed backend | Isolating forwarding costs without certificate management or live routes |

The two deployable images share TCP and UDP code. The standalone HTTP handler rejects protocol upgrades. To run the same cases as the recorded tests on a different machine, supply the settings explicitly.

```sh
./bench/run --host docker@lab --pooled --cases tls api upload download events churn --seconds 5 --repeat 2
./bench/run --host docker@lab --native --cases http tcp hold udp --seconds 5 --repeat 2
```

Use `--clients` with a single `http`, `tls`, `api`, `tcp` or `udp` workload to test 1 to 2,048 concurrent clients. A comparison reuses the saved client count.

```sh
./bench/run --host docker@lab --pooled --cases http --clients 512 --record busy
./bench/run --host docker@lab --compare bench/records/busy
./bench/run --host docker@lab --pooled --cases tcp --clients 64
./bench/run --host docker@lab --pooled --cases udp --clients 64
```

The earlier two-proxy [pooled HTTPS results](records/pooled-native-clean/report.md) and [native transport results](records/native-transport/report.md) used the case selections above. New runs also test Traefik and Caddy. Each `plan.json` identifies the source commit and records whether the working tree had local changes. Choose a run with `"dirty": false` when you need to check out the exact source. Earlier experiments with local changes can still be replayed from their saved samples.

Run `./bench/run --host docker@lab` for all default cases against the standalone proxy. By default, each proxy gets ten seconds per timed workload in each of two trials. The second trial reverses proxy order. Clients warm their connections before timing and wait for a complete reply before sending the next request.

| Case | Clients | What the driver verifies |
|---|---:|---|
| `tls` | 512 | 1 KiB GET over persistent TLS 1.3 connections |
| `http` | 64 | 1 KiB GET over cleartext HTTP/1.1 in the lab, or a verified HTTPS redirect with `--native` or `--pooled` |
| `api` | 128 | Two GETs, a 4 KiB POST and a missing resource per cycle over TLS, including 201 and 404 responses |
| `upload` | 16 | 1 MiB PUT over TLS, checked byte for byte by the backend |
| `download` | 16 | 1 MiB GET over TLS, checked byte for byte by the client |
| `events` | 32 | Two TLS events 100 ms apart, with first-event p99 below 100 ms |
| `churn` | 16 | Exactly 15,000 fresh TLS handshakes and GETs per trial, independent of duration |
| `tcp` | 1,000 | 1 KiB HTTP responses through a raw TCP relay |
| `udp` | 256 | 64-byte echoes with a client ID, sequence number and 250 ms deadline |
| `hold` | 10,000 | A request on every TCP connection before and after an idle interval |

To keep 2,000 TLS connections active, opt into `tls2k`. It sends the same 1 KiB GET as `tls`. Each client waits for its reply and immediately sends another request. This workload runs close to the pooled listener's 2,048-connection limit.

```sh
./bench/run --host docker@lab --pooled --cases tls2k --seconds 15 --repeat 2
```

For a separate capacity check, use a host with space for at least 110,000 more connection tracking entries. This test creates 50,000 connections on each side of the proxy.

```sh
./bench/run --host docker@lab --cases hold50k --repeat 1
```

### TCP and UDP by client count

Each row links to four seven-second trials per proxy on the same Linux host. TCP measures verified 1 KiB responses per second. UDP measures verified 64-byte echoes per second. Each proxy had two CPUs. Two low-rate soak tests ran in the background.

<!-- transports:start -->

| Clients | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| [TCP, 4](records/pooled-tcp-4/report.md) | 86,347 | 96,745 | N/A | 92,561 |
| [TCP, 64](records/pooled-tcp-64/report.md) | 185,472 | 175,127 | N/A | 179,725 |
| [TCP, 1,000](observations/pooled-sweep-486fcca/report.md) | 160,349 | 125,598 | N/A | 148,705 |
| [UDP, 4](records/pooled-udp-4/report.md) | 118,024 | 124,184 | N/A | 164,661 |
| [UDP, 64](records/pooled-udp-64/report.md) | 194,921 | 187,998 | N/A | 162,321 |
| [UDP, 256](observations/pooled-sweep-486fcca/report.md) | 211,941 | FAIL | N/A | 193,821 |

<!-- transports:end -->

All three UDP proxies passed at 4 and 64 clients. At 256 clients, Traefik missed 1,373 checks, so the table withholds that rate. Stock Caddy has no raw TCP or UDP listener. The runner accepts up to 2,048 clients, which can exceed the proxy's [UDP session limit](../docs/ports.md#share-listeners-with-https).

Four-client UDP rates varied between runs. The [same Go image](records/udp-queue-before/report.md) reached 159,340 echoes/s on a repeat. See [how we tested a shared UDP event loop](experiments/udp-ready/README.md) for both results, CPU costs and the tradeoff at one client.

To isolate the cost of forwarding a datagram, run the [UDP benchmark](../internal/transport/udp_bench_test.go) on loopback.

```sh
GOMAXPROCS=2 go test ./internal/transport -run '^$' -bench '^BenchmarkUDP$' -benchmem -benchtime=2s -count=3
```

Each client sends its own ID and sequence number and checks the complete reply. The direct run talks to an echo server. The relay run adds one GoForj UDP listener. The driver, relay and server share the process, so `ns/op` measures elapsed time divided by completed exchanges across all clients. Use the linked Docker reports for per-client latency and proxy memory.

## Run a soak test

In the [six-minute CertMagic test](soaks/certmagic-6m/report.md), each Go image renewed its certificate twice and switched backends twice. Clients verified 53,779 exchanges across the two Go images without a traffic error. The private issuer used five-minute certificates to exercise renewal during the short run. To repeat it in a disposable checkout of [`b252d2c`](https://github.com/goforj/ingress/tree/b252d2c041df15453c7a3414388fda7ba58c2dff), change `lifetime 15m` to `lifetime 5m` in `bench/soak.py` and run `./bench/soak.py --minutes 6`.

In [22 hours of mixed traffic](soaks/validated-22h/report.md), clients verified 25,753,011 exchanges across five proxies without a traffic error. Standard Go completed 99.952% of its schedule. Each Go build switched backends 264 times and renewed a short-lived certificate 131 times through a private issuer.

The [initial 23-hour run](observations/initial-23h/report.md) recorded 110 errors on NGINX. The client tried to reuse connections after the server sent `Connection: close`. The [corrected driver](https://github.com/goforj/ingress/commit/cd44daa2d24b5998c9f52fefdc16ccd00583b3a9) opened a new connection for the next request. Both runs used the same five image IDs and overlapped on the lab host. These errors are separate from the [four missed responses during a deployment](observations/forj-deploy-7cd30aa/report.md).

Both long runs used the [shared proxy code at `cd44daa`](https://github.com/goforj/ingress/tree/cd44daa2d24b5998c9f52fefdc16ccd00583b3a9). We also tested the two images the [GoForj CLI](https://github.com/goforj/goforj/blob/7cd30aa9204bc2051b0910152e4859455d88992e/internal/forj/deploy_ingress_image.go) builds from [`55c7aad`](https://github.com/goforj/ingress/commit/55c7aad1a7a5262a89da617bece790ca41415bf3), which adds standalone TCP and UDP listeners. In that [four-hour run](soaks/cli-55c7aad-4h/report.md), the clients verified 4,682,489 exchanges across five proxies and reported no traffic errors. Check the schedule coverage and protocol mix before comparing totals.

Use the soak test to check connections, route changes and certificate renewal under steady traffic. For maximum throughput, use [the short comparisons](#compare-a-change).

On a Linux Docker host with cgroup v2, Go 1.26 or later, Python 3.10 or later and OpenSSL, run this from the repository root. The command builds both Go images and the load generator, then exercises all five images for four hours.

```sh
./bench/soak.py
```

Use `--minutes 1` for a smoke test or `--minutes 1440` for a full day. A one-minute run includes a route change. Allow at least 15 minutes to exercise renewal. To reuse existing images or a Linux driver, pass `--native IMAGE`, `--pooled IMAGE` or `--driver PATH`.

Both Go builds and the three pinned controls run concurrently on separate internal Docker networks. The runner publishes no ports and caps each container at one CPU and 256 MiB. It removes the containers and networks on exit. Docker keeps cached images.

| Traffic | Target per proxy |
|---|---|
| Mixed HTTPS requests | 40 per second across four persistent clients |
| HTTP redirects | 5 per second, with the status and destination checked |
| Fresh TLS 1.3 handshakes and event streams | One of each every two seconds |
| Raw TCP and UDP | 5 exchanges per second each, except on stock Caddy |
| HTTPS burst | 16 additional clients at 20 requests per second each for ten seconds every five minutes |

When an HTTP response signals that the connection will close, the client checks the whole reply and opens a new socket for the next request. A truncated reply or unexpected disconnect still counts as an error. The client never retries a failed exchange.

During every burst, the runner switches each Go proxy between two backends and waits for old requests to drain. An HTTP/2 client checks which backend served its request once per second. A private ACME issuer supplies 15-minute certificates. The controls use static certificates and routes.

### Read a soak report

Open `report.md` in the printed directory under `bench/results/`. To pick a directory, pass `--output` with a new path. `plan.json` identifies the images and driver. `samples.jsonl` contains one resource sample per proxy at startup and after each minute. Each traffic entry includes its verified count, errors, p99 and maximum latency in microseconds.

On phones, the report shows the opening median, closing median and highest minute sample of anonymous memory for each proxy. Each median covers one hour or half the run, whichever is shorter. Open **Full timeline** to see every minute on a shared scale. The report lists total memory separately.

The runner checks every minute for missing traffic, the expected backend, live certificate expiry and out-of-memory kills. Failed checks, exchange errors, an incomplete run or a failed driver result in a nonzero exit. A late response may cause the driver to skip a tick. The report shows verified exchanges as a percentage of scheduled exchanges so those delays remain visible.

To inspect a run in progress, pass its directory to the report reader. The preview only includes minutes that all five proxies have completed. It returns a nonzero status until the full run passes. Omit `--progress` to replay a complete run, including a saved `samples.jsonl.gz` archive.

```sh
python3 bench/soak_report.py bench/results/four-hours --progress
```

To save a completed run, use `--record` with a new name. The command rejects incomplete or failed runs. It writes the original plan, compressed minute samples, report and both memory views under `bench/soaks/`.

```sh
python3 bench/soak_report.py bench/results/four-hours --record four-hours
```

For a complete run with failures, use `--save-failed`. It writes the same files to `bench/observations/` and exits with status 1 to preserve the failed verdict. The report lists the first and last affected minutes by workload. Check the `first_error` field in those samples before drawing conclusions about the proxy.

```sh
python3 bench/soak_report.py bench/results/four-hours --save-failed first-attempt
```

## Profile the Go proxy

Use `--profile` to measure the standard Go image after warmup. Combine `--pooled --profile` to profile the pooled image. The runner builds a temporary image with a private Unix socket for the load driver. The regular image has no profiling endpoint.

```sh
./bench/run --host docker@lab --profile --cases tcp udp tls --seconds 4 --repeat 2
```

See the [recorded allocation comparison](records/pooled-profile-after/comparison.md) for an example. Open `report.md` in the printed results directory. The Go proxy table divides allocations and allocated bytes by verified exchanges. The counters include the profiler and exclude the client and backend. Linux read and write counters omit some socket calls.

Set `run_dir` to the printed directory and inspect the first TCP trial with Go's profiler.

```sh
go tool pprof -top "$run_dir/tcp-1.cpu.pprof"
```

CPU profiles stay in the results directory when you save a named record. For a throughput comparison, repeat the same image choice without `--profile`. Use `--native` explicitly for the standard image.

### Profile memory under load

Use `--heap` to find which Go allocations stay live while requests are in flight. It enables `--profile`, samples an allocation every 4 KiB on average and forces a garbage collection about 250 ms after warmup. The probe saves CPU and heap profiles locally. Set `run_dir` to the printed results directory.

```sh
./bench/run --host docker@lab --pooled --heap --cases http --clients 512 --seconds 4 --repeat 1
go tool pprof -top -inuse_space "$run_dir/http-1.heap.pprof"
go tool pprof -top "$run_dir/http-1.cpu.pprof"
```

The [512-client snapshot](records/redirect-512-heap/report.md#go-memory-snapshot) measured 5.23 MiB of live heap objects and 3.06 MiB of Go stacks. The sampled heap attributed about 2.15 MiB to buffered readers, 1.13 MiB to the CPU profiler and 0.99 MiB to request contexts. Heap profiles estimate allocations. The report reads the totals from the Go runtime.

The [shared-worker snapshot](records/redirect-runtime-heap/report.md#go-memory-snapshot) measured 1.81 MiB of live heap objects and 1.00 MiB of Go stacks at the same concurrency. Its four-proxy comparison includes the original snapshot. Both include profiling overhead.

The forced collection and profiling work affect timing, allocations and peak memory. Use an unprofiled run to compare proxies. Named records keep the memory totals and omit both binary profiles. The command above uses the same client count, duration and trial count as the saved profiles.

### Profile persistent TLS locally

Collect CPU and live heap profiles without Docker from the repository root. The proxy runs in a separate process with two Go processors. Its profiles exclude the backend and client. Every persistent TLS 1.3 client checks the status and full 1 KiB response before profiling starts.

```sh
profile_dir=$(mktemp -d)
GOWORK=off go test -run '^TestNativeCapacityProfile$' -v . -args -capacity-output "$profile_dir/native" -capacity-clients 8 -capacity-duration 1s
GOWORK="$PWD/pooled.work" go test -tags pooled -overlay=pooled/overlay.json -run '^TestNativeCapacityProfile$' -v . -args -capacity-output "$profile_dir/pooled" -capacity-clients 8 -capacity-duration 1s
go tool pprof -top -inuse_space "$profile_dir/pooled/heap.pprof"
```

Each empty output directory receives `cpu.pprof`, `heap.pprof`, `heap-after-load.pprof` and `result.json`. The JSON includes live heap and stack bytes, verified replies, source revision, dirty state, toolchain, CPU time and origin connection counts. Use `-capacity-clients 512` or `2000` and `-capacity-duration 6s` to repeat the capacity diagnostics. `-capacity-procs` changes the proxy's processor count. Collection stops after 4,096 origin connections to bound local connection churn.

In native mode, `-capacity-idle-conns` overrides the idle origin cache for an experiment. `-capacity-idle-wait 31s` adds a snapshot after clients close and the production 30-second idle timeout expires. The JSON records open origin sockets after load and after the wait, alongside both memory snapshots.

To compare native origin reuse with finite traffic on Linux or macOS, run three bursts per idle limit. Reverse `-capacity-burst-order` in a later run to check order effects. The driver and backend share the process in this finite comparison. Its connection counts and local p99 are separate from the isolated proxy profiles above.

```sh
GOWORK=off go test -run '^TestNativeOriginBursts$' -v . -args -capacity-origin-bursts -capacity-clients 512 -capacity-burst-order 128,256,512 -capacity-output "$profile_dir/bursts"
```

Each native route owns its transport. An experimental 512-connection idle cache can retain up to 384 more origin sockets than 128 for at most 30 seconds without reuse. Retiring the route closes its idle connections immediately. This per-route cache has no fixed host-wide ceiling, and it does not cap concurrent requests.

For a cumulative idle-cache measurement, run `TestNativeIdleFootprint` with `-capacity-idle-routes 4 -capacity-clients 512 -capacity-burst-order 128,512`. It checks open origin sockets across independent routes and their release on retirement. Heap and stack deltas cover both sides of the loopback connections in one process, so they conservatively bound the proxy cache cost and differ from container memory. The complete diagnostic stays within 4,096 origin connections.

The snapshot forces a garbage collection and includes profiling and test-process overhead. `p99_us` covers all verified round trips, including warmup and the forced collection, with the benchmark driver's 500 ms histogram cap. CPU time covers the proxy child's lifetime, including startup and any idle wait. These local diagnostics do not compare proxies. Instrumentation stays in test files, so production images remain unprofiled.

See the [native idle connection experiment](experiments/README.md#idle-connections-in-native-go) for the four-proxy runs, burst timings and memory cost across four routes.

### Shared redirect workers

On Linux, the pooled image uses the full fasthttp server for up to two open connections per Go processor. Additional connections share a parser and response buffers per worker for complete GET redirects to registered hosts. The worker parses each request with fasthttp and uses the same redirect handler as the full server. Each request checks the current route table. The configured header capacity, connection limit, read timeout and idle timeout still apply.

Workers start after their first socket arrives and park through Go's network poller while idle. A blocking poll syscall can keep a Go processor unavailable to other listeners until the runtime reclaims it. The [idle-wait comparison](records/tls-api-runtime-poller/comparison.md) includes the resulting TLS/API regression and the correction. The [original-source control](records/tls-api-original-clean/report.md) checks performance before shared redirect workers.

Split requests, pipelining, request bodies, unknown hosts and certificate challenges move to the full server with their original bytes. A blocked response writer finishes independently before the socket returns to a worker. Shutdown waits for those writes and for active requests delegated to the full server.

The [64-client comparison](records/redirect-64-stable/comparison.md) and [512-client comparison](records/redirect-512-stable/comparison.md) each used four eight-second trials. The clean baselines ran on the same host. A [four-client check](records/redirect-4-stable/comparison.md) used two four-second trials against the earlier writer-reuse baseline. All three confirmations used committed source with a clean working tree. The README includes throughput, p99 and peak memory for all four proxies side by side. To measure the same two busy cases with the current driver, run both client counts.

```sh
for clients in 64 512; do
    ./bench/run --host docker@lab --pooled --cases http --clients "$clients" --seconds 8 --repeat 4
done
```

Also test persistent HTTPS and mixed API requests while the cleartext listener is idle. The [clean-source confirmation](records/tls-api-stable/comparison.md) retains the original throughput. NGINX still has lower p99 latency and peak memory in these two workloads.

```sh
./bench/run --host docker@lab --pooled --cases tls api --seconds 5 --repeat 2
```

Other operating systems use the full pooled server for every redirect. The standard Go image and NGINX compatibility image keep their existing HTTP listeners.

The [origin-read scheduling experiment](experiments/README.md) preserved protocol handling and dial deadlines but reduced mixed API throughput and increased HTTPS tail latency. Its four-proxy comparison and source patch remain available for reproduction.

### Redirect buffers

Before the shared workers, the pooled listener recycled its response writer before yielding to other connections. A separate experiment kept a smaller writer per client. Compare the two changes against the same baseline on the two-CPU proxy.

| Clients | Original writer | 1 KiB writer | Recycled writer |
|---:|---|---|---|
| 4 | [Baseline](records/redirect-4-guarded/report.md) | [Comparison](records/redirect-4-writer/comparison.md) | [Comparison](records/redirect-4-recycle/comparison.md) |
| 64 | [Baseline](records/redirect-64-guarded/report.md) | [Comparison](records/redirect-64-writer/comparison.md) | [Comparison](records/redirect-64-recycle/comparison.md) |
| 512 | [Baseline](records/redirect-512-guarded/report.md) | [Comparison](records/redirect-512-writer/comparison.md) | [Comparison](records/redirect-512-recycle/comparison.md) |

Use the [comparison workflow](#compare-a-change) to test a buffer change. The original runs used two trials, each lasting four seconds at 4 and 512 clients and six seconds at 64 clients.

Two further experiments at 512 clients kept the same request header limit. Neither ships in the listener.

- [Limiting concurrent yields](records/redirect-512-bounded/comparison.md) to 16 per Go processor reduced peak memory to 13.89 MiB. The median request took 0.08 ms, but p99 rose to 33.98 ms.
- [Sharing 512-byte redirect buffers](records/redirect-512-scratch/comparison.md) through a Go `sync.Pool` used 18.78 MiB at peak, up from 16.79 MiB.

### Redirect scheduling

The full pooled server yields when its number of open connections exceeds twice the value of `GOMAXPROCS` at startup. This includes its idle connections. On Linux, this applies to delegated connections. Shared redirect workers use readiness events instead.

The [4-client](records/redirect-4-yield/comparison.md), [64-client](records/redirect-64-yield/comparison.md) and [512-client](records/redirect-512-yield/comparison.md) experiments yielded after every response. That cost 7.4% throughput at four clients. The linked reports include the baseline from before the scheduling and buffer changes.

The [guarded listener profile](records/redirect-guarded-profile/comparison.md) and [unconditional yield profile](records/redirect-yield-profile/comparison.md) show what changed when the pooled listener yielded between requests. With 64 persistent clients, Linux counted 2.00 reads per redirect before the change and 1.01 after it. Writes held at 1.00 and neither run triggered garbage collection. The Linux counters omit some socket operations. Reproduce the profile with the same client count and duration.

```sh
./bench/run --host docker@lab --profile --pooled --cases http --seconds 6 --repeat 1
```

### Check buffer reuse

Linux starts with one 4 KiB scratch buffer per epoll worker. A full read, a blocked write or a half-close moves the connection to the portable relay. It sends any unwritten bytes before reading more in that direction. The other direction can continue independently.

At 1,000 clients, shared Linux workers forwarded 25% more responses per second than the portable relay. At four clients the portable relay was faster. The [TCP forwarding experiment](experiments/tcp-relay/README.md) shows why we kept shared workers and includes the patches and results for all four proxies.

On Linux and macOS, the portable relay starts each TCP direction at 4 KiB. A full read switches the next read to a 65,535-byte buffer. Eight consecutive reads of 2 KiB or less switch back. A parked TCP read holds no buffer. UDP always reads into 65,535 bytes so a large packet can follow a small one without truncation.

Both pools grow on demand. Go can reclaim unused buffers during garbage collection. The pool sizes do not set a memory limit or guarantee when the operating system will recover memory.

Run the allocation checks and benchmarks from the repository root.

```sh
go test -run 'Allocations|StreamSizing|BurstBuffers' -bench 'Benchmark(Receive|CopyBuffer)$' -benchmem ./...
go -C pooled test -run '^$' -bench '^BenchmarkPeerHeaders$' -benchmem .
```

Look for zero allocations per operation after warmup. The benchmarks isolate a pipe read, an HTTP copy buffer cycle, and client address formatting. The proxy counters also include connection management and pool misses.

Measure buffered forwarding with 1 KiB and 64 KiB replies. The in-memory upstream isolates copying and header processing. Go's buffer pools may need several iterations to adapt to the larger reply.

```sh
go -C pooled test -run '^$' -bench '^BenchmarkBufferedForward$' -benchmem -count=3 .
```

Measure the pooled HTTP/1.1 redirect handler without client or network overhead. The benchmark checks the HTTPS destination for the root, a short path, a longer path and a query string. The four-proxy `http` workload measures the complete request for `GET /`.

```sh
GOWORK="$PWD/pooled.work" go test -tags pooled -overlay=pooled/overlay.json -run '^TestPooledRedirects$' -bench '^BenchmarkPooledRedirect$' -benchmem -count=3 .
```

## Earlier experiments

In a [test with 2,000 active HTTPS clients](observations/tls2k-busy/report.md), the pooled listener rejected requests when all 1,024 upstream connections were busy. It now waits up to 250 ms for a connection. All four proxies completed the [two 15-second follow-up trials](records/tls2k-wait/report.md) with zero errors.

| Question | Recorded evidence |
|---|---|
| How did the first four-proxy run compare? | [Original report and image digests](observations/four-proxy/report.md) |
| Why keep 128 idle connections per route in native Go? | [Burst latency, shared-host costs and the four-proxy comparison](experiments/README.md#idle-connections-in-native-go) |
| Why use an 8 KiB upstream buffer? | [Throughput and latency](records/forward-8k/comparison.md) and [write counts](records/api-writes-8k/comparison.md) |
| How does handing off a buffered response affect large downloads? | [Response buffer comparison](records/response-swap/comparison.md) |
| How did recycling TLS writers affect memory? | [Buffer reuse comparison](records/https-memory-reuse/comparison.md) |
| Why keep a separate streaming path? | [Download throughput with the discarded direct forwarding experiment](records/response-direct/comparison.md) |
| What changed when GoForj skipped unnecessary header cleanup? | [Mixed API and persistent HTTPS](records/headers-after/comparison.md) |
| How does the pooled Go image compare with NGINX? | [HTTPS, API, transfers, events, and fresh TLS connections](records/pooled-native-clean/report.md) |
| How does the standard Go image handle raw connections? | [HTTP redirects, TCP, 10,000 idle connections, and UDP](records/native-transport/report.md) |
| What changed when we reused the hostname and IP buffer? | [Allocations and garbage collection](records/pooled-profile-after/comparison.md) |
| How do idle connections affect memory use? | [TCP buffer comparison](records/tcp-pooled/comparison.md) |

## Keep or replay a run

The runner prints a new directory under `bench/results/` for every load test. Git ignores these directories. The runner saves the commit, local change flag, compiler, binary hash, workload hash, image digest and settings in `plan.json`. It appends host metadata and completed trials to `samples.jsonl` as the run progresses. Keep both files. You can rebuild the CSV and Markdown offline with Python alone.

```sh
./bench/run --report bench/records/linux-amd64
```

Set `run_dir` to the directory printed by a previous run. You can compare a compatible run offline or save it as a named record.

```sh
./bench/run --report "$run_dir" --compare bench/records/my-lab
./bench/run --report "$run_dir" --record candidate-1
```

Combine `--compare` and `--record` to keep the comparison with the new record. Only passing runs can become named records. Each name is unique. Commit the directory under `bench/records/` to share it. For comparisons, include the baseline directory too. The generated `baseline.txt` identifies that run by its UTC start time.

Use `./bench/verify` to catch missing inputs or stale reports before committing. The timestamped results stay local. Historical two-proxy reports still replay with their original columns. Record a fresh four-proxy baseline before comparing a new run. A comparison requires matching host metadata, image, workload fingerprint, case order, concurrency, duration and trial count.

### Review a run with errors

The [four-proxy report](observations/four-proxy/report.md) includes all trials, including failed UDP verification. The runner preserves measured rates in the detailed table but marks failed cells in the summary. You can replay the report with Python alone. Expect exit code 1 because the run contains errors.

The [ten-workload sweep](observations/pooled-sweep-486fcca/report.md) ran on Linux amd64 while two low-rate soak tests were active. The driver checked all 148 trials across the four proxies. GoForj passed all 40 of its trials. With 256 UDP clients, the driver verified 5,371,596 replies through Traefik and recorded 1,373 errors. The summary marks the UDP rate **FAIL** and the [CSV](observations/pooled-sweep-486fcca/results.csv) keeps every measurement. The [earlier sweep](observations/runtime-sweep/report.md) remains available for comparison.

```sh
./bench/run --report bench/observations/four-proxy
```

To share a complete run that failed verification, copy its `plan.json` and `samples.jsonl` into a new directory under `bench/observations/`. Run `./bench/run --report` with that directory to generate the report and CSV. Check in all four files. The offline tests replay these observations and reject them as comparison baselines.

### Refresh the README charts

Run `python3 bench/readme.py` from the repository root. It rebuilds the [full comparison](../BENCHMARKS.md#results), the [Go image](#compare-the-two-go-images) and [TCP and UDP](#tcp-and-udp-by-client-count) tables in this guide, and the SVG charts in `docs/images/`. The [README chart](../README.md#benchmarks) and the full report use the [512-client redirects](records/redirect-512-stable/report.md) and the [API and HTTPS trials](records/tls-api-stable/report.md). Each workload or metric has a linear scale from zero to its largest value. The bar lengths use unrounded measurements.

The workload table shows the recorded client counts on desktop. Compact tables keep all four proxies visible on phones. Bold numbers mark the highest displayed count in each row, including ties. Expand the results below a table to copy the values as text.

When updating the comparison, select complete, verified runs in [readme.py](readme.py). Use the same host, pooled image, workload and control images for the featured results. The [full sweep](observations/pooled-sweep-486fcca/report.md) stays separate so readers can also inspect failed or unsupported cases. Run `python3 -B -m unittest discover -s bench` to check the tables and charts against the saved trials.

## Find the source

| File | Responsibility |
|---|---|
| [run](run) | Parses flags, builds the driver, packages the native image, and transfers files over SSH. |
| [worker.py](worker.py) | Runs containers and collects Linux cgroup metrics. |
| [soak.py](soak.py), [soak.go](soak.go) and [soak_report.py](soak_report.py) | Exercise and verify live route changes, short-lived certificates and sustained traffic in private networks. |
| [readme.py](readme.py) and [charts.py](charts.py) | Draw the charts and tables from the same measurements as the reports. |
| [driver.go](driver.go) and [fixture.go](fixture.go) | Generate load, serve known responses, and verify payloads. |
| [proxies.py](proxies.py) | Pins Traefik and Caddy, defines their routes, and selects the supported workloads. |
| [main.go](main.go) and [nginx.conf](nginx.conf) | Configure the standalone Go proxy and NGINX control. |
| [profile.go.tmpl](profile.go.tmpl) and [heap.go.tmpl](heap.go.tmpl) | Add CPU sampling, runtime counters and optional heap snapshots to the temporary Go image. |
| [report.py](report.py) and [test_report.py](test_report.py) | Validate samples, render reports, and check offline replay. |

## Interpret the numbers

- Rates count successful operations per second. For 1 MiB transfers, the rate also gives payload MiB/s. For idle tests, use the verified connection count and wake-up latency. The raw rate includes the idle interval.
- Latencies cover successful exchanges. Each trial uses nearest-rank percentiles with a 500 ms ceiling. The report takes the median across trials. A failed trial marks its cell `FAIL` and makes the command exit nonzero. The error table totals errors across trials. The trial details retain the measured rates, including failed trials.
- The CPU table shows user and kernel microseconds per verified operation. The runner reads the proxy container’s Linux cgroup counters after warmup and again when the client exits. Compare the same workload on the same host. Older recordings omit this table.
- Peak memory is the highest proxy cgroup reading sampled every 200 ms. The CSV includes proxy CPU seconds, warm-up time and each trial's counts. Short spikes may fall between readings.
- This is a closed-loop test on one host. All proxies use one fixed backend. These results cover the forwarding paths only. They do not establish production capacity, HTTP/2 or HTTP/3 performance, certificate renewal behavior, or the cost of live route changes.
