# Ingress benchmark

Run 20261225T051815.809585Z at `5c3a296713a09bf88ae628800682efcf79912366` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 1. Timed workloads run for 6 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 373,087 | 146,527 | 150,150 | 405,982 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0.45 | 1.86 | 1.87 | 0.22 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 13.45 | 40.44 | 24.04 | 5.90 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 5.35 | 13.57 | 13.16 | 4.90 |

## Proxy images

- GoForj: `sha256:a482e0f7c1263b01acff879c7a0151e4ecdfc07b0217b34863b038fea88d15f6`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| http | go | 64 | 373,087 | 0.15 | 0.45 |  | 13.4 | 0 |
| http | traefik | 64 | 146,527 | 0.35 | 1.86 |  | 40.4 | 0 |
| http | caddy | 64 | 150,150 | 0.32 | 1.87 |  | 24.0 | 0 |
| http | nginx | 64 | 405,982 | 0.15 | 0.22 |  | 5.9 | 0 |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 1.46 | 3.89 |
| http | traefik | 9.45 | 4.12 |
| http | caddy | 8.91 | 4.25 |
| http | nginx | 1.23 | 3.67 |

## Go proxy profiles

Counters cover the timed interval after warmup, including profiling overhead. Linux syscr and syscw count read and write calls and omit some socket operations. Only Go runs with CPU sampling, so use an unprofiled run for throughput comparisons.

| Case | Trial | Allocs/op | B/op | GC cycles | GC CPU ms | Pause ms | syscr/op | syscw/op |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| http | 1 | 0.00011 | 0.02 | 0 | 0.00 | 0.000 | 2.00 | 1.00 |
