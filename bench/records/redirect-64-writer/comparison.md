# Ingress benchmark

Run 20261225T055830.523823Z at `9fc4a0abdfcaaae35a2921ca743f5980ce9bb1c2` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 6 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 394,647 | 147,225 | 149,033 | 409,204 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0.26 | 1.84 | 1.90 | 0.23 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 8.75 | 44.91 | 25.09 | 6.13 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 5.06 | 13.54 | 13.25 | 4.87 |

## Proxy images

- GoForj: `sha256:4fff0bb75e6e1ea0f3f43c32ecc2545e5eee83c4f6cc9683c34e0ab5920b8c19`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T054606.705940Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| http | go | 64 | 394,647 | 0.14 | 0.26 |  | 8.8 | 0 | +0.5% | -5.0% | -0.3% |
| http | traefik | 64 | 147,225 | 0.35 | 1.84 |  | 44.9 | 0 | -0.1% | -0.8% | +5.2% |
| http | caddy | 64 | 149,033 | 0.32 | 1.90 |  | 25.1 | 0 | -0.4% | +0.6% | +3.4% |
| http | nginx | 64 | 409,204 | 0.15 | 0.23 |  | 6.1 | 0 | -0.5% | -1.1% | +3.9% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 1.55 | 3.51 |
| http | traefik | 9.48 | 4.05 |
| http | caddy | 9.26 | 3.99 |
| http | nginx | 1.20 | 3.66 |
