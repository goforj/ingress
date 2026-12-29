# Ingress benchmark

Run 20261225T022010.988327Z at `d739ff8fbb121d8fcdd8d3e15c489257c4467973`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 5 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

Native Go image (pooled) `sha256:f2d2679e2da0df609467c49bbc61f497be9482d461a7c86a46d53be3cdbab425` against the pinned NGINX lab configuration. HTTP measures verified redirects to HTTPS.

## Go compared with NGINX

Rates count verified operations per second. Idle tests show connections verified after the wait. A positive rate difference favors Go.

| Workload | Go | NGINX | Rate difference | Go p99 ms | NGINX p99 ms | Go peak MiB | NGINX peak MiB |
|---|---:|---:|---:|---:|---:|---:|---:|
| tls | 113,828 | 115,327 | -1.3% | 6.12 | 5.52 | 38.7 | 30.9 |
| api | 131,474 | 138,745 | -5.2% | 2.16 | 1.54 | 20.0 | 13.1 |
| upload | 3,103 | 2,110 | +47.1% | 11.05 | 17.80 | 25.2 | 19.5 |
| download | 2,513 | 1,226 | +104.9% | 13.42 | 31.54 | 24.6 | 17.0 |
| events | 314 | 313 | +0.4% | 103.44 | 104.44 | 11.2 | 8.8 |
| churn | 8,280 | 5,856 | +41.4% | 3.85 | 3.29 | 14.7 | 8.0 |

## Trial medians

Changes compare each proxy to its own results from 20261225T021055.064788Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| tls | go | 512 | 113,828 | 4.47 | 6.12 |  | 38.7 | 0 | +1.2% | -5.1% | +5.0% |
| tls | nginx | 512 | 115,327 | 4.37 | 5.52 |  | 30.9 | 0 | -0.4% | -2.5% | -0.6% |
| api | go | 128 | 131,474 | 0.94 | 2.16 |  | 20.0 | 0 | +0.1% | +0.8% | +1.6% |
| api | nginx | 128 | 138,745 | 0.89 | 1.54 |  | 13.1 | 0 | +1.6% | -1.2% | -1.2% |
| upload | go | 16 | 3,103 | 4.91 | 11.05 |  | 25.2 | 0 | -0.9% | +0.6% | +4.6% |
| upload | nginx | 16 | 2,110 | 7.05 | 17.80 |  | 19.5 | 0 | -3.5% | +2.0% | +2.6% |
| download | go | 16 | 2,513 | 6.15 | 13.42 |  | 24.6 | 0 | -0.1% | -0.2% | -4.0% |
| download | nginx | 16 | 1,226 | 12.34 | 31.54 |  | 17.0 | 0 | -0.4% | +13.5% | -2.3% |
| events | go | 32 | 314 | 101.67 | 103.44 | 2.44 | 11.2 | 0 | -0.0% | -0.1% | +1.2% |
| events | nginx | 32 | 313 | 102.04 | 104.44 | 3.30 | 8.8 | 0 | +0.8% | +0.6% | -2.3% |
| churn | go | 16 | 8,280 | 1.81 | 3.85 |  | 14.7 | 0 | -3.0% | +6.7% | +3.0% |
| churn | nginx | 16 | 5,856 | 2.70 | 3.29 |  | 8.0 | 0 | +0.1% | +0.1% | -3.2% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tls | go | 6.70 | 10.88 |
| tls | nginx | 6.83 | 10.46 |
| api | go | 5.60 | 9.53 |
| api | nginx | 5.63 | 8.75 |
| upload | go | 228.62 | 413.43 |
| upload | nginx | 269.49 | 668.63 |
| download | go | 253.20 | 540.03 |
| download | nginx | 471.40 | 1150.49 |
| events | go | 62.53 | 134.46 |
| events | nginx | 73.26 | 140.85 |
| churn | go | 198.97 | 37.75 |
| churn | nginx | 289.44 | 50.32 |
