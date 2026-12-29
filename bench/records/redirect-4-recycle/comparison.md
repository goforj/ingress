# Ingress benchmark

Run 20261225T060158.811272Z at `9fc4a0abdfcaaae35a2921ca743f5980ce9bb1c2` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 4 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 226,293 | 133,682 | 136,580 | 264,062 |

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
| http | 7.41 | 39.88 | 24.40 | 4.91 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 7.20 | 14.62 | 14.18 | 5.59 |

## Proxy images

- GoForj: `sha256:7420723076982805687334301202c6f2ebea2a3d9aa0673e62b990466e4d0588`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T054504.505638Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| http | go | 4 | 226,293 | 0.01 | 0.04 |  | 7.4 | 0 | -0.3% | -3.7% | -3.6% |
| http | traefik | 4 | 133,682 | 0.03 | 0.13 |  | 39.9 | 0 | +1.4% | -0.8% | +1.2% |
| http | caddy | 4 | 136,580 | 0.02 | 0.13 |  | 24.4 | 0 | -1.6% | +1.5% | +6.2% |
| http | nginx | 4 | 264,062 | 0.01 | 0.04 |  | 4.9 | 0 | +2.9% | -7.9% | -4.2% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 2.43 | 4.77 |
| http | traefik | 10.28 | 4.34 |
| http | caddy | 9.58 | 4.60 |
| http | nginx | 1.29 | 4.30 |
