# Ingress benchmark

Run 20261225T040141.616635Z at `27cd06928d8e8ac87eba856adbdf7f88a0c53239` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 1. Timed workloads run for 5 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| api | 136,838 | 58,300 | 41,932 | 136,072 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| api | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| api | 2.12 | 7.37 | 7.90 | 1.68 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| api | 19.93 | 114.00 | 48.37 | 12.96 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| api | 14.50 | 33.86 | 47.38 | 14.67 |

## Proxy images

- GoForj: `sha256:c9d5e623c32f2fd541e5b8414d35847094b105d2b95f75ec44f3e1df63567ff6`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T035621.611958Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| api | go | 128 | 136,838 | 0.90 | 2.12 |  | 19.9 | 0 | +6.1% | -5.4% | -16.1% |
| api | traefik | 128 | 58,300 | 1.92 | 7.37 |  | 114.0 | 0 | -1.4% | -0.4% | +4.6% |
| api | caddy | 128 | 41,932 | 2.63 | 7.90 |  | 48.4 | 0 | -0.2% | +0.0% | +9.8% |
| api | nginx | 128 | 136,072 | 0.92 | 1.68 |  | 13.0 | 0 | -2.0% | +12.2% | +0.5% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| api | go | 5.61 | 8.89 |
| api | traefik | 23.00 | 10.86 |
| api | caddy | 35.79 | 11.59 |
| api | nginx | 6.00 | 8.67 |

## Go proxy profiles

Counters cover the timed interval after warmup, including profiling overhead. Linux syscr and syscw count read and write calls and omit some socket operations. Only Go runs with CPU sampling, so use an unprofiled run for throughput comparisons.

| Run | Case | Trial | Allocs/op | B/op | GC cycles | GC CPU ms | Pause ms | syscr/op | syscw/op |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Baseline | api | 1 | 0.75542 | 76.60 | 9 | 9.03 | 0.293 | 4.00 | 2.25 |
| Current | api | 1 | 0.25662 | 8.40 | 2 | 1.96 | 0.043 | 4.00 | 2.00 |
