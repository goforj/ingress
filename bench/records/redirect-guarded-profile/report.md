# Ingress benchmark

Run 20261225T054825.266174Z at `3ccc1ce1734619fbb858dc4562ef5ab2f7deffc1` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 1. Timed workloads run for 6 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 393,805 | 147,700 | 149,243 | 412,737 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0.28 | 1.83 | 1.88 | 0.21 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 12.91 | 42.33 | 24.76 | 5.71 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 5.07 | 13.49 | 13.24 | 4.83 |

## Proxy images

- GoForj: `sha256:27e4223baeb1d4552a8b4dac11f202d9119d3b771b9c13049f7f3cf78ba374b2`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| http | go | 64 | 393,805 | 0.14 | 0.28 |  | 12.9 | 0 |
| http | traefik | 64 | 147,700 | 0.34 | 1.83 |  | 42.3 | 0 |
| http | caddy | 64 | 149,243 | 0.32 | 1.88 |  | 24.8 | 0 |
| http | nginx | 64 | 412,737 | 0.15 | 0.21 |  | 5.7 | 0 |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 1.52 | 3.55 |
| http | traefik | 9.63 | 3.86 |
| http | caddy | 9.05 | 4.19 |
| http | nginx | 1.17 | 3.66 |

## Go proxy profiles

Counters cover the timed interval after warmup, including profiling overhead. Linux syscr and syscw count read and write calls and omit some socket operations. Only Go runs with CPU sampling, so use an unprofiled run for throughput comparisons.

| Case | Trial | Allocs/op | B/op | GC cycles | GC CPU ms | Pause ms | syscr/op | syscw/op |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| http | 1 | 0.00011 | 0.02 | 0 | 0.00 | 0.000 | 1.01 | 1.00 |
