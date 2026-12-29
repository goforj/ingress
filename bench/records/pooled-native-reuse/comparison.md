# Ingress benchmark

Run 20261225T021055.064788Z at `b1c64564b8efe20acec24fc1420cf54f7c7ef717` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 5 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

Native Go image (pooled) `sha256:252d84840ef7d1b1c57f0785c08a71e209a516a297c102a0d511e65b468525cb` against the pinned NGINX lab configuration. HTTP measures verified redirects to HTTPS.

## Go compared with NGINX

Rates count verified operations per second. Idle tests show connections verified after the wait. A positive rate difference favors Go.

| Workload | Go | NGINX | Rate difference | Go p99 ms | NGINX p99 ms | Go peak MiB | NGINX peak MiB |
|---|---:|---:|---:|---:|---:|---:|---:|
| tls | 112,509 | 115,761 | -2.8% | 6.45 | 5.66 | 36.9 | 31.1 |
| api | 131,351 | 136,622 | -3.9% | 2.15 | 1.55 | 19.7 | 13.3 |
| upload | 3,130 | 2,185 | +43.2% | 10.98 | 17.45 | 24.1 | 19.0 |
| download | 2,517 | 1,232 | +104.3% | 13.45 | 27.78 | 25.7 | 17.4 |
| events | 315 | 311 | +1.3% | 103.54 | 103.85 | 11.0 | 9.0 |
| churn | 8,540 | 5,851 | +46.0% | 3.61 | 3.28 | 14.2 | 8.3 |

## Trial medians

Changes compare each proxy to its own results from 20261225T020010.851983Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| tls | go | 512 | 112,509 | 4.52 | 6.45 |  | 36.9 | 0 | +2.5% | -5.4% | -19.3% |
| tls | nginx | 512 | 115,761 | 4.41 | 5.66 |  | 31.1 | 0 | +1.3% | +2.9% | -1.0% |
| api | go | 128 | 131,351 | 0.94 | 2.15 |  | 19.7 | 0 | +1.9% | -3.0% | -8.3% |
| api | nginx | 128 | 136,622 | 0.91 | 1.55 |  | 13.3 | 0 | -0.4% | +3.8% | -2.8% |
| upload | go | 16 | 3,130 | 4.87 | 10.98 |  | 24.1 | 0 | +2.2% | -1.9% | -5.3% |
| upload | nginx | 16 | 2,185 | 6.16 | 17.45 |  | 19.0 | 0 | +1.4% | +2.7% | -1.1% |
| download | go | 16 | 2,517 | 6.16 | 13.45 |  | 25.7 | 0 | +0.1% | -0.7% | +7.7% |
| download | nginx | 16 | 1,232 | 12.33 | 27.78 |  | 17.4 | 0 | -1.1% | -8.8% | -11.3% |
| events | go | 32 | 315 | 101.60 | 103.54 | 2.70 | 11.0 | 0 | +0.0% | +0.1% | -3.7% |
| events | nginx | 32 | 311 | 102.27 | 103.85 | 3.02 | 9.0 | 0 | +0.3% | +0.1% | +1.9% |
| churn | go | 16 | 8,540 | 1.78 | 3.61 |  | 14.2 | 0 | +2.4% | -6.5% | -13.0% |
| churn | nginx | 16 | 5,851 | 2.71 | 3.28 |  | 8.3 | 0 | +0.2% | -4.1% | +5.3% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tls | go | 6.72 | 11.00 |
| tls | nginx | 6.74 | 10.51 |
| api | go | 5.42 | 9.71 |
| api | nginx | 5.78 | 8.81 |
| upload | go | 222.40 | 413.55 |
| upload | nginx | 249.74 | 657.80 |
| download | go | 258.45 | 534.91 |
| download | nginx | 469.55 | 1146.28 |
| events | go | 63.42 | 144.81 |
| events | nginx | 57.94 | 149.87 |
| churn | go | 194.39 | 35.81 |
| churn | nginx | 284.04 | 56.16 |
