# Ingress benchmark

Run 20261225T055949.049640Z at `9fc4a0abdfcaaae35a2921ca743f5980ce9bb1c2` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 4 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 230,297 | 132,155 | 136,862 | 262,834 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0.04 | 0.13 | 0.13 | 0.04 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 7.66 | 37.71 | 21.43 | 4.88 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 7.06 | 14.74 | 14.16 | 5.62 |

## Proxy images

- GoForj: `sha256:4fff0bb75e6e1ea0f3f43c32ecc2545e5eee83c4f6cc9683c34e0ab5920b8c19`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T054504.505638Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| http | go | 4 | 230,297 | 0.01 | 0.04 |  | 7.7 | 0 | +1.5% | -5.0% | -0.4% |
| http | traefik | 4 | 132,155 | 0.03 | 0.13 |  | 37.7 | 0 | +0.3% | +0.8% | -4.3% |
| http | caddy | 4 | 136,862 | 0.02 | 0.13 |  | 21.4 | 0 | -1.4% | +1.5% | -6.7% |
| http | nginx | 4 | 262,834 | 0.01 | 0.04 |  | 4.9 | 0 | +2.4% | -2.6% | -4.8% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 2.22 | 4.84 |
| http | traefik | 10.08 | 4.66 |
| http | caddy | 9.69 | 4.47 |
| http | nginx | 1.38 | 4.24 |
