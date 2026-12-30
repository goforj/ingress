# Benchmark experiments

## Scheduling upstream reads

[origin-read.patch](origin-read.patch) yields before reading an upstream reply when more than two requests per Go processor are pending. It preserves the standard parser, dialer, DNS cache and dial deadlines. The [four-proxy comparison](../records/tls-api-origin-read/comparison.md) used two five-second trials in opposite proxy orders. Mixed API throughput fell 8.0%, and HTTPS p99 latency rose 34.9%. The patch remains available for reproduction and is not applied to the image.

For this historical patch, use a clean [pre-v0.3.0 checkout](https://github.com/goforj/ingress/tree/89b36eb3ce7f74213a6f5c0c44c53c4c1952b616) with the original build flags. From its root, record a baseline on your Linux Docker host. Apply the patch and rerun with the same driver.

```sh
./bench/run --host docker@lab --pooled --cases tls api --seconds 5 --repeat 2 --record before-origin-read
git apply --unidiff-zero bench/experiments/origin-read.patch
./bench/run --host docker@lab --compare bench/records/before-origin-read
```

Reverse the experiment after recording the result.

```sh
git apply --reverse --unidiff-zero bench/experiments/origin-read.patch
```

## Idle connections in native Go

The standard Go proxy keeps up to **128 idle upstream connections per route** for 30 seconds. We tried 512. That helped closely spaced bursts, but four busy routes could then hold 2,048 idle sockets on a shared host. We kept 128. This setting applies to the standard Go transport. The [HTTP/1.1 transport](../../docs/docker.md#http-behavior-and-limits) has its own connection pool.

### Continuous traffic

Each proxy had two CPUs on the same Linux amd64 host. The table shows median verified requests per second across four seven-second trials per workload. The runner alternated proxy order. Both runs completed without errors while separate, paced soak tests were running.

| Workload and Go idle limit | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| HTTPS, 512 clients, limit 128 | 54,992 | 47,899 | 36,746 | 106,098 |
| HTTPS, 512 clients, limit 512 | 55,734 | 47,894 | 36,945 | 105,646 |
| Mixed API, 128 clients, limit 128 | 61,134 | 54,797 | 39,792 | 124,561 |
| Mixed API, 128 clients, limit 512 | 61,031 | 54,532 | 39,908 | 123,853 |

With the larger pool, GoForj's HTTPS p99 moved from 15.68 to 15.49 ms. Peak proxy memory rose from 77.44 to 86.57 MiB. See the [baseline](../records/native-idle-128/report.md) and [comparison](../records/native-idle-512/comparison.md) for latency, CPU and memory across all four proxies.

### Bursts and idle sockets

On macOS arm64, 512 clients sent three waves through the standard proxy to a local Go server. Each request waited at the server until all 512 arrived. Running the limits in [forward](native-idle/bursts-forward.json) and [reverse](native-idle/bursts-reverse.json) order gave the following results. The latency range covers the second and third waves in both runs.

| Idle limit | Upstream connections opened in three waves | Warm p99 |
|---:|---:|---:|
| 128 | 1,280 | 47.82 to 77.68 ms |
| 256 | 1,024 | 46.69 to 55.24 ms |
| 512 | 512 | 10.80 to 20.74 ms |

The [four-route test](native-idle/footprint.json) retained 512 sockets at the default limit and 2,048 at the larger limit. Heap and stack growth went from 23.8 to 75.9 MiB for the whole test process, including the upstream servers. Removing the routes closed all the connections.

### Reproduce the experiment

Run the [local diagnostics](../README.md#profile-persistent-tls-locally) with `GOMAXPROCS=2` for the burst and four-route tests. For the Linux comparison, use the historical diagnostic checkout linked below and run the commands below from its root. The [patch](native-idle/change.patch) changes the two idle limits and adds a reuse test. Applying it to [the diagnostic commit](https://github.com/goforj/ingress/commit/1cee32a8139392821170580ab90e993ca16028bd) recreates the exact source tree used for the 512 run. The 128 run predates the test-only diagnostics.

```sh
./bench/run --host docker@lab --native --cases tls api --seconds 7 --repeat 4 --record before-idle
git apply --unidiff-zero bench/experiments/native-idle/change.patch
./bench/run --host docker@lab --compare bench/records/before-idle
git apply --reverse --unidiff-zero bench/experiments/native-idle/change.patch
```
