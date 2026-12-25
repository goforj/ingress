# Ingress benchmark

Run 20261225T060256.838175Z at `9fc4a0abdfcaaae35a2921ca743f5980ce9bb1c2` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 6 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 385,953 | 146,488 | 150,832 | 410,107 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0.25 | 1.87 | 1.87 | 0.24 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 8.66 | 43.49 | 23.72 | 5.87 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 5.17 | 13.57 | 13.13 | 4.86 |

## Proxy images

- GoForj: `sha256:7420723076982805687334301202c6f2ebea2a3d9aa0673e62b990466e4d0588`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T054606.705940Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| http | go | 64 | 385,953 | 0.14 | 0.25 |  | 8.7 | 0 | -1.7% | -5.4% | -1.3% |
| http | traefik | 64 | 146,488 | 0.35 | 1.87 |  | 43.5 | 0 | -0.6% | +0.8% | +1.8% |
| http | caddy | 64 | 150,832 | 0.32 | 1.87 |  | 23.7 | 0 | +0.8% | -1.0% | -2.2% |
| http | nginx | 64 | 410,107 | 0.16 | 0.24 |  | 5.9 | 0 | -0.2% | +5.5% | -0.5% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 1.59 | 3.59 |
| http | traefik | 9.31 | 4.26 |
| http | caddy | 8.99 | 4.14 |
| http | nginx | 1.18 | 3.68 |
