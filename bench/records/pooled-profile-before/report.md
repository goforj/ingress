# Ingress benchmark

Run 20261225T020838.659962Z at `b1c64564b8efe20acec24fc1420cf54f7c7ef717` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 1. Timed workloads run for 7 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

Native Go image (pooled) `sha256:81ced77eb75b3d8026f4cbdd085c6580fc334c5f2e0c90361da77315624a12b2` against the pinned NGINX lab configuration. HTTP measures verified redirects to HTTPS.

## Go compared with NGINX

Rates count verified operations per second. Idle tests show connections verified after the wait. A positive rate difference favors Go.

| Workload | Go | NGINX | Rate difference | Go p99 ms | NGINX p99 ms | Go peak MiB | NGINX peak MiB |
|---|---:|---:|---:|---:|---:|---:|---:|
| tls | 111,463 | 116,770 | -4.5% | 6.52 | 5.38 | 47.5 | 30.9 |
| api | 129,806 | 138,129 | -6.0% | 2.20 | 1.42 | 21.8 | 13.1 |

## Trial medians

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| tls | go | 512 | 111,463 | 4.56 | 6.52 |  | 47.5 | 0 |
| tls | nginx | 512 | 116,770 | 4.35 | 5.38 |  | 30.9 | 0 |
| api | go | 128 | 129,806 | 0.95 | 2.20 |  | 21.8 | 0 |
| api | nginx | 128 | 138,129 | 0.93 | 1.42 |  | 13.1 | 0 |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tls | go | 7.03 | 10.88 |
| tls | nginx | 6.75 | 10.33 |
| api | go | 5.93 | 9.44 |
| api | nginx | 5.75 | 8.70 |

## Go proxy profiles

Counters cover the timed interval after warmup, including profiling overhead. Linux syscr and syscw count read and write calls and omit some socket operations. Only Go runs with CPU sampling, so use an unprofiled run for throughput comparisons.

| Case | Trial | Allocs/op | B/op | GC cycles | GC CPU ms | Pause ms | syscr/op | syscw/op |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| tls | 1 | 2.02104 | 35.85 | 3 | 16.58 | 0.240 | 4.00 | 2.00 |
| api | 1 | 2.75433 | 107.90 | 18 | 19.38 | 0.640 | 4.00 | 2.25 |
