# Ingress benchmark

Run 20261225T035621.611958Z at `27cd06928d8e8ac87eba856adbdf7f88a0c53239`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 1. Timed workloads run for 5 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| api | 128,939 | 59,137 | 42,030 | 138,804 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| api | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| api | 2.24 | 7.40 | 7.90 | 1.50 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| api | 23.75 | 108.96 | 44.05 | 12.90 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| api | 15.37 | 33.64 | 47.31 | 14.37 |

## Proxy images

- GoForj: `sha256:2c0a90c9abab1f62274c31056a543fe51bd0287a3477185740b0b8b2c0b00209`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| api | go | 128 | 128,939 | 0.95 | 2.24 |  | 23.7 | 0 |
| api | traefik | 128 | 59,137 | 1.90 | 7.40 |  | 109.0 | 0 |
| api | caddy | 128 | 42,030 | 2.61 | 7.90 |  | 44.1 | 0 |
| api | nginx | 128 | 138,804 | 0.89 | 1.50 |  | 12.9 | 0 |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| api | go | 6.02 | 9.34 |
| api | traefik | 22.61 | 11.03 |
| api | caddy | 35.44 | 11.87 |
| api | nginx | 5.80 | 8.56 |

## Go proxy profiles

Counters cover the timed interval after warmup, including profiling overhead. Linux syscr and syscw count read and write calls and omit some socket operations. Only Go runs with CPU sampling, so use an unprofiled run for throughput comparisons.

| Case | Trial | Allocs/op | B/op | GC cycles | GC CPU ms | Pause ms | syscr/op | syscw/op |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| api | 1 | 0.75542 | 76.60 | 9 | 9.03 | 0.293 | 4.00 | 2.25 |
