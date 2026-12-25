# Ingress benchmark

Run 20261225T055726.486987Z at `9fc4a0abdfcaaae35a2921ca743f5980ce9bb1c2` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 4 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 392,958 | 131,600 | 149,681 | 400,463 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 1.91 | 10.23 | 6.85 | 1.74 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 18.79 | 63.52 | 38.54 | 9.58 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 5.08 | 15.08 | 13.26 | 4.99 |

## Proxy images

- GoForj: `sha256:4fff0bb75e6e1ea0f3f43c32ecc2545e5eee83c4f6cc9683c34e0ab5920b8c19`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T054725.942473Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| http | go | 512 | 392,958 | 1.29 | 1.91 |  | 18.8 | 0 | +0.6% | -1.5% | -1.6% |
| http | traefik | 512 | 131,600 | 3.36 | 10.23 |  | 63.5 | 0 | -0.8% | +2.0% | +0.0% |
| http | caddy | 512 | 149,681 | 3.23 | 6.85 |  | 38.5 | 0 | -0.5% | +2.8% | +0.9% |
| http | nginx | 512 | 400,463 | 1.28 | 1.74 |  | 9.6 | 0 | +0.7% | -2.3% | +0.0% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 1.52 | 3.56 |
| http | traefik | 10.61 | 4.47 |
| http | caddy | 9.01 | 4.26 |
| http | nginx | 1.20 | 3.79 |
