# Compare Go and NGINX ingress

Compare the current Go candidate with NGINX on a Linux Docker host. Replace `docker@lab` with your SSH destination. Run all examples from the repository root. Use the same machine for both runs.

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

Use `--native` to test the deployable Go image. Its HTTPS handler uses Go's standard library. Both native and lab builds share the TCP and UDP relay.

```sh
./bench/run --host docker@lab --native --cases tcp hold udp --seconds 5 --repeat 2
```

Use `--pooled` to test the deployable Go image with pooled HTTP/1.1 forwarding. It includes TLS certificate selection and live route lookup. Run the same command with `--native` in place of `--pooled` to measure the standard Go server.

```sh
./bench/run --host docker@lab --pooled --cases tls api upload download events churn --seconds 5 --repeat 2
```

To repeat the [recorded pooled run](records/pooled-native-amd64/report.md) with its original workload settings, run the following from the repository root on the same lab setup.

```sh
./bench/run --host docker@lab --compare bench/records/pooled-native-amd64
```

Omit both image flags on a new run to measure the pooled HTTP/1.1 handler against a fixed backend. This handler rejects protocol upgrades and does not exercise live route changes or certificate management. Start with a short check before running the full suite.

```sh
./bench/run --host docker@lab --cases tls api --seconds 5 --repeat 1
./bench/run --host docker@lab
```

The default run takes about nine minutes. Each proxy gets ten seconds per timed workload in each of two trials. The second trial reverses proxy order. Clients warm their connections before timing and wait for a complete reply before sending the next request.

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

For a separate capacity check, use a host with space for at least 110,000 more connection tracking entries. This test creates 50,000 connections on each side of the proxy.

```sh
./bench/run --host docker@lab --cases hold50k --repeat 1
```

## Profile the Go proxy

Use `--profile` to measure the native Go proxy after warmup. The runner builds a temporary image with a private Unix socket for the load driver. The regular image has no profiling endpoint.

```sh
./bench/run --host docker@lab --profile --cases tcp udp tls --seconds 4 --repeat 2
```

Open `report.md` in the printed results directory. The Go proxy table divides allocations and allocated bytes by verified exchanges. The counters include the profiler and exclude the client and backend. Linux read and write counters omit some socket calls.

Set `run_dir` to the printed directory and inspect the first TCP trial with Go's profiler.

```sh
go tool pprof -top "$run_dir/tcp-1.cpu.pprof"
```

CPU profiles stay in the results directory when you save a named record. Run again with `--native` in place of `--profile` to compare throughput without sampling overhead.

### Check buffer reuse

Linux starts with one 4 KiB scratch buffer per epoll worker. A full read, a blocked write or a half-close moves the connection to the portable relay. It sends any unwritten bytes before reading more in that direction. The other direction can continue independently.

On Linux and macOS, the portable relay starts each TCP direction at 4 KiB. A full read switches the next read to a 65,535-byte buffer. Eight consecutive reads of 2 KiB or less switch back. A parked TCP read holds no buffer. UDP always reads into 65,535 bytes so a large packet can follow a small one without truncation.

Both pools grow on demand. Go can reclaim unused buffers during garbage collection. The pool sizes do not set a memory limit or guarantee when the operating system will recover memory.

Run the allocation checks and benchmarks from the repository root.

```sh
go test -run 'Allocations|StreamSizing|BurstBuffers' -bench 'Benchmark(Receive|CopyBuffer)$' -benchmem ./...
```

Look for zero allocations per operation after warmup. The benchmarks isolate a pipe read and an HTTP copy buffer cycle. The proxy counters also include connection management and pool misses.

## Keep or replay a run

The runner saves the commit, local change flag, compiler, binary hash, workload hash, image digest and settings in `plan.json`. It appends host metadata and completed trials to `samples.jsonl` as the run progresses. Keep both files. You can rebuild the CSV and Markdown offline with Python alone.

```sh
./bench/run --report bench/records/linux-amd64
```

See the [historical streaming comparison](records/linux-amd64-stream/comparison.md) for an example. Use the path printed by a previous run to compare it offline or promote it to a named baseline.

```sh
./bench/run --report "$run_dir" --compare bench/records/my-lab
./bench/run --report "$run_dir" --record candidate-1
```

Combine `--compare` and `--record` to keep the comparison with the new record. Only passing runs can become named records. Each name is unique. Commit the directory under `bench/records/` to share it. The timestamped results stay local. A comparison requires matching host metadata, image, workload fingerprint, case order, concurrency, duration and trial count.

## Interpret the numbers

- Rates count successful operations per second. For 1 MiB transfers, the rate also gives payload MiB/s. For idle tests, use the verified connection count and wake-up latency. The raw rate includes the idle interval.
- Latencies cover successful exchanges. Each trial uses nearest-rank percentiles with a 500 ms ceiling. The report takes the median across trials. Errors appear separately and fail the run.
- The CPU table shows user and kernel microseconds per verified operation. The runner reads the proxy container’s Linux cgroup counters after warmup and again when the client exits. Compare the same workload on the same host. Older recordings omit this table.
- Peak memory is the highest proxy cgroup reading sampled every 200 ms. The CSV includes proxy CPU seconds, warm-up time and each trial's counts. Short spikes may fall between readings.
- This is a closed-loop test on one host. The Go candidate and [NGINX configuration](nginx.conf) use one fixed backend. These results cover the forwarding paths only. They do not establish production capacity, HTTP/2 or HTTP/3 performance, certificate renewal behavior, or the cost of live route changes.
