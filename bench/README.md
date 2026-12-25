# Compare Go and NGINX ingress

Run the [recorded Linux workloads](records/linux-amd64-stream/report.md) against the current Go candidate. See [what changed with pooled streaming](records/linux-amd64-stream/comparison.md) for a comparison with the [original baseline](records/linux-amd64/report.md). Replace `docker@lab` with your SSH destination. Run all examples from the repository root.

```sh
./bench/run --host docker@lab --compare bench/records/linux-amd64-stream
```

Use the same machine for comparisons. On a different machine, establish a baseline there first.

```sh
./bench/run --host docker@lab --record my-lab
# Make a change to the Go proxy, then repeat the same workloads.
./bench/run --host docker@lab --compare bench/records/my-lab
```

Each run writes a new UTC timestamped directory under `bench/results/`. Open `comparison.md` to see how each proxy changed against its own baseline. The first table also compares the two proxies in the new run. Check the NGINX numbers for signs of a busy host before attributing a change to Go.

## Set up the lab

Use a Git checkout, Go 1.26 or later, Python 3.10 or later, and OpenSSH with `scp`. The runner builds the test binary locally. The separate Go module in this directory keeps benchmark dependencies out of the ingress image.

The target needs Linux on amd64 or arm64, a local Docker daemon with cgroup v2, readable cgroup metrics, Python 3.10 or later, and OpenSSL with `-addext`. Use a quiet machine with room for nine CPU cores and 12 GiB of container memory. Omit `--host` to run directly on that machine.

The runner pulls the NGINX image pinned in the root Dockerfile. It creates an internal Docker network, a temporary certificate and three containers. The client, proxy and backend have CPU quotas of four, two and three cores respectively. Each has a 4 GiB memory limit. The runner publishes no ports and removes the containers, network and scratch files on normal exit. Docker keeps the image in its cache.

## Choose a workload

Start with a short check before running the full suite.

```sh
./bench/run --host docker@lab --cases tls api --seconds 5 --repeat 1
./bench/run --host docker@lab
```

The default run takes about nine minutes. Each proxy gets ten seconds per timed workload in each of two trials. The second trial reverses proxy order. Clients warm their connections before timing and wait for a complete reply before sending the next request.

| Case | Clients | What the driver verifies |
|---|---:|---|
| `tls` | 512 | 1 KiB GET over persistent TLS 1.3 connections |
| `http` | 64 | 1 KiB GET over cleartext HTTP/1.1 |
| `api` | 128 | Two GETs, a 4 KiB POST and a missing resource per cycle over TLS, including 201 and 404 responses |
| `upload` | 16 | 1 MiB PUT over TLS, checked byte for byte by the backend |
| `download` | 16 | 1 MiB GET over TLS, checked byte for byte by the client |
| `events` | 32 | Two TLS events 100 ms apart, with first-event p99 below 100 ms |
| `churn` | 16 | Exactly 15,000 fresh TLS handshakes and GETs per trial, independent of duration |
| `tcp` | 1,000 | 1 KiB HTTP responses through a raw TCP relay |
| `udp` | 256 | 64-byte echoes with a client ID, sequence number and 250 ms deadline |
| `hold` | 10,000 | A request on every TCP connection before and after an idle interval |

For a separate capacity check, use a host with space for at least 110,000 more connection tracking entries. This test creates 50,000 connections on each side of the proxy.

```sh
./bench/run --host docker@lab --cases hold50k --repeat 1
```

## Keep or replay a run

The runner saves the commit, local change flag, compiler, binary hash, workload hash, image digest and settings in `plan.json`. It appends host metadata and completed trials to `samples.jsonl` as the run progresses. Keep both files. You can rebuild the CSV and Markdown offline with Python alone.

```sh
./bench/run --report bench/records/linux-amd64
```

Use the path printed by a previous run to compare it offline or promote it to a named baseline.

```sh
./bench/run --report "$run_dir" --compare bench/records/linux-amd64
./bench/run --report "$run_dir" --record candidate-1
```

Combine `--compare` and `--record` to keep the comparison with the new record. Only passing runs can become named records. Each name is unique. Commit the directory under `bench/records/` to share it. The timestamped results stay local. A comparison requires matching host metadata, image, workload fingerprint, case order, concurrency, duration and trial count.

## Interpret the numbers

- Rates count successful operations per second. For 1 MiB transfers, the rate also gives payload MiB/s. For idle tests, use the verified connection count and wake-up latency. The raw rate includes the idle interval.
- Latencies cover successful exchanges. Each trial uses nearest-rank percentiles with a 500 ms ceiling. The report takes the median across trials. Errors appear separately and fail the run.
- Peak memory is the highest proxy cgroup reading sampled every 200 ms. The CSV includes proxy CPU seconds, warm-up time and each trial's counts. Short spikes may fall between readings.
- This is a closed-loop test on one host. The Go candidate and [NGINX configuration](nginx.conf) use one fixed backend. These results cover the forwarding paths only. They do not establish production capacity, HTTP/2 or HTTP/3 performance, certificate renewal behavior, or the cost of live route changes.
