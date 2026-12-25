# Ingress benchmarks

Measure a Go proxy and a pinned NGINX configuration against the same backend. The load generator checks responses as it runs. You can also rebuild the saved reports offline with Python alone.

[Verify a checkout](#verify-a-checkout) · [Compare a change](#compare-a-change) · [Workloads](#choose-a-workload) · [Profiling](#profile-the-go-proxy) · [Saved results](#keep-or-replay-a-run)

## Verify a checkout

Run all examples from the repository root. With Python 3.10 or later, you can check every named record without Docker, SSH, Go, or a network connection.

```sh
python3 -B -m unittest discover -s bench
```

The tests rebuild reports, CSV files, and comparisons in temporary directories. A passing run ends with `OK` and leaves the checkout untouched.

For the full CI checks before Docker, install Go 1.26 or later and a C compiler for the race detector. Run the following command to include all three Go modules and the pooled TLS integration.

```sh
./bench/verify
```

## Set up the lab

Use a Git checkout, Go 1.26 or later, Python 3.10 or later, and OpenSSH with `scp`. The runner builds a Linux binary locally for the target architecture. It copies the binary, worker, and NGINX configuration to a temporary directory over SSH. For the deployable images it also copies the Docker build inputs. The remote host needs no repository checkout or Go installation.

Use a quiet amd64 or arm64 Linux host with nine CPU cores and 12 GiB available for containers. The SSH user needs access to the local Docker daemon, readable cgroup v2 metrics, Python 3.10 or later, and OpenSSL with `-addext`. Docker needs access to the pinned images and build dependencies. Replace `docker@lab` with your SSH destination. Omit `--host` to run directly on a suitable Linux machine.

```mermaid
flowchart LR
    client["Load generator<br/>4 CPUs"] --> proxy["Go or NGINX<br/>2 CPUs"]
    proxy --> backend["Test backend<br/>3 CPUs"]
```

The runner tests one proxy at a time on an internal Docker network. Each container has a 4 GiB memory limit. The runner creates a temporary certificate and publishes no host ports. On normal exit it removes the containers, network, and scratch files. Docker keeps cached images.

## Compare a change

Start from a clean checkout. This example measures the pooled Go image with persistent HTTPS requests and mixed API calls. Pick a new record name for each baseline.

```sh
./bench/run --host docker@lab --pooled --cases tls api --seconds 5 --repeat 2 --record my-lab
```

A passing run writes `bench/records/my-lab/report.md`. Change the Go proxy, then rerun on the same machine. The runner inherits the image variant, cases, duration, and trial count from the baseline.

```sh
./bench/run --host docker@lab --compare bench/records/my-lab --record my-change
```

Open `bench/records/my-change/comparison.md`. The first table compares Go and NGINX in the new run. The second compares each proxy with its own baseline. Check whether NGINX also changed before attributing a difference to Go.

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

The [pooled HTTPS results](records/pooled-native-clean/report.md) and [native transport results](records/native-transport/report.md) use the commands above. Each `plan.json` identifies the source commit and records whether the working tree had local changes. Choose a run with `"dirty": false` when you need to check out the exact source. Earlier experiments with local changes can still be replayed from their saved samples.

Run `./bench/run --host docker@lab` for all default cases against the standalone proxy. The default run takes about nine minutes. Each proxy gets ten seconds per timed workload in each of two trials. The second trial reverses proxy order. Clients warm their connections before timing and wait for a complete reply before sending the next request.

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

### Check buffer reuse

Linux starts with one 4 KiB scratch buffer per epoll worker. A full read, a blocked write or a half-close moves the connection to the portable relay. It sends any unwritten bytes before reading more in that direction. The other direction can continue independently.

On Linux and macOS, the portable relay starts each TCP direction at 4 KiB. A full read switches the next read to a 65,535-byte buffer. Eight consecutive reads of 2 KiB or less switch back. A parked TCP read holds no buffer. UDP always reads into 65,535 bytes so a large packet can follow a small one without truncation.

Both pools grow on demand. Go can reclaim unused buffers during garbage collection. The pool sizes do not set a memory limit or guarantee when the operating system will recover memory.

Run the allocation checks and benchmarks from the repository root.

```sh
go test -run 'Allocations|StreamSizing|BurstBuffers' -bench 'Benchmark(Receive|CopyBuffer)$' -benchmem ./...
go -C pooled test -run '^$' -bench '^BenchmarkPeerHeaders$' -benchmem .
```

Look for zero allocations per operation after warmup. The benchmarks isolate a pipe read, an HTTP copy buffer cycle, and client address formatting. The proxy counters also include connection management and pool misses.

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

Use `./bench/verify` to catch missing inputs or stale reports before committing. The timestamped results stay local. A comparison requires matching host metadata, image, workload fingerprint, case order, concurrency, duration and trial count.

## Find the source

| File | Responsibility |
|---|---|
| [run](run) | Parses flags, builds the driver, packages the native image, and transfers files over SSH. |
| [worker.py](worker.py) | Runs containers and collects Linux cgroup metrics. |
| [driver.go](driver.go) and [fixture.go](fixture.go) | Generate load, serve known responses, and verify payloads. |
| [main.go](main.go) and [nginx.conf](nginx.conf) | Configure the standalone Go proxy and NGINX control. |
| [profile.go.tmpl](profile.go.tmpl) | Adds CPU sampling and runtime counters to the temporary Go image. |
| [report.py](report.py) and [test_report.py](test_report.py) | Validate samples, render reports, and check offline replay. |

## Interpret the numbers

- Rates count successful operations per second. For 1 MiB transfers, the rate also gives payload MiB/s. For idle tests, use the verified connection count and wake-up latency. The raw rate includes the idle interval.
- Latencies cover successful exchanges. Each trial uses nearest-rank percentiles with a 500 ms ceiling. The report takes the median across trials. Errors appear separately and fail the run.
- The CPU table shows user and kernel microseconds per verified operation. The runner reads the proxy container’s Linux cgroup counters after warmup and again when the client exits. Compare the same workload on the same host. Older recordings omit this table.
- Peak memory is the highest proxy cgroup reading sampled every 200 ms. The CSV includes proxy CPU seconds, warm-up time and each trial's counts. Short spikes may fall between readings.
- This is a closed-loop test on one host. The Go candidate and [NGINX configuration](nginx.conf) use one fixed backend. These results cover the forwarding paths only. They do not establish production capacity, HTTP/2 or HTTP/3 performance, certificate renewal behavior, or the cost of live route changes.
