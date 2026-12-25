# Ingress benchmark

Run 20261225T020957.788041Z at `b1c64564b8efe20acec24fc1420cf54f7c7ef717` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 1. Timed workloads run for 7 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

Native Go image (pooled) `sha256:772f0b5469cb4ebbd125d75f9fc9aec8d2605fa04bb5ce1035d04c62cadfccbb` against the pinned NGINX lab configuration. HTTP measures verified redirects to HTTPS.

## Go compared with NGINX

Rates count verified operations per second. Idle tests show connections verified after the wait. A positive rate difference favors Go.

| Workload | Go | NGINX | Rate difference | Go p99 ms | NGINX p99 ms | Go peak MiB | NGINX peak MiB |
|---|---:|---:|---:|---:|---:|---:|---:|
| tls | 110,215 | 115,266 | -4.4% | 6.98 | 5.56 | 39.2 | 31.1 |
| api | 130,354 | 136,769 | -4.7% | 2.22 | 1.51 | 24.0 | 13.7 |

## Trial medians

Changes compare each proxy to its own results from 20261225T020838.659962Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| tls | go | 512 | 110,215 | 4.57 | 6.98 |  | 39.2 | 0 | -1.1% | +7.0% | -17.5% |
| tls | nginx | 512 | 115,266 | 4.40 | 5.56 |  | 31.1 | 0 | -1.3% | +3.3% | +0.4% |
| api | go | 128 | 130,354 | 0.94 | 2.22 |  | 24.0 | 0 | +0.4% | +0.9% | +10.3% |
| api | nginx | 128 | 136,769 | 0.93 | 1.51 |  | 13.7 | 0 | -1.0% | +6.6% | +4.3% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tls | go | 7.03 | 11.05 |
| tls | nginx | 6.61 | 10.68 |
| api | go | 5.70 | 9.55 |
| api | nginx | 5.80 | 8.75 |

## Go proxy profiles

Counters cover the timed interval after warmup, including profiling overhead. Linux syscr and syscw count read and write calls and omit some socket operations. Only Go runs with CPU sampling, so use an unprofiled run for throughput comparisons.

| Run | Case | Trial | Allocs/op | B/op | GC cycles | GC CPU ms | Pause ms | syscr/op | syscw/op |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Baseline | tls | 1 | 2.02104 | 35.85 | 3 | 16.58 | 0.240 | 4.00 | 2.00 |
| Baseline | api | 1 | 2.75433 | 107.90 | 18 | 19.38 | 0.640 | 4.00 | 2.25 |
| Current | tls | 1 | 0.02392 | 4.38 | 0 | 0.00 | 0.000 | 4.00 | 2.00 |
| Current | api | 1 | 0.75433 | 76.00 | 13 | 13.17 | 0.407 | 4.00 | 2.25 |
