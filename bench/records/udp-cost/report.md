# Ingress benchmark

Run 20261225T210602.183960Z at `1bc39cd8a8c87efaa964a9d9d95c55a41c8b11ce`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 12 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. N/A marks raw TCP and UDP workloads unavailable in stock Caddy.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| udp | 124,266 | 118,895 | N/A | 127,890 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| udp | 0 | 0 | N/A | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| udp | 0.08 | 0.09 | N/A | 0.07 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| udp | 12.29 | 31.29 | N/A | 5.16 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| udp | 14.64 | 14.91 | N/A | 11.09 |

## Proxy images

- GoForj: `sha256:5d4b75ccb27127ab2582d99f780b43fe887d9777ba72b5f47b61ff688deb5631`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| udp | go | 4 | 124,266 | 0.02 | 0.08 |  | 12.3 | 0 |
| udp | traefik | 4 | 118,895 | 0.03 | 0.09 |  | 31.3 | 0 |
| udp | nginx | 4 | 127,890 | 0.03 | 0.07 |  | 5.2 | 0 |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| udp | go | 3.49 | 11.15 |
| udp | traefik | 4.78 | 10.14 |
| udp | nginx | 1.35 | 9.74 |

## Go proxy profiles

Counters cover the timed interval after warmup, including profiling overhead. Linux syscr and syscw count read and write calls and omit some socket operations. Only Go runs with CPU sampling, so use an unprofiled run for throughput comparisons.

| Case | Trial | Allocs/op | B/op | GC cycles | GC CPU ms | Pause ms | syscr/op | syscw/op |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| udp | 1 | 0.00034 | 0.12 | 0 | 0.00 | 0.000 | 2.00 | 1.00 |
| udp | 2 | 0.00042 | 0.20 | 0 | 0.00 | 0.000 | 2.00 | 1.00 |
