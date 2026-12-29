# Ingress benchmark

Run 20261225T060050.449092Z at `9fc4a0abdfcaaae35a2921ca743f5980ce9bb1c2` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 4 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 388,929 | 132,239 | 151,449 | 401,541 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 1.83 | 10.20 | 6.66 | 1.75 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 16.79 | 63.15 | 37.82 | 9.67 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 5.14 | 15.03 | 13.11 | 4.97 |

## Proxy images

- GoForj: `sha256:7420723076982805687334301202c6f2ebea2a3d9aa0673e62b990466e4d0588`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T054725.942473Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| http | go | 512 | 388,929 | 1.31 | 1.83 |  | 16.8 | 0 | -0.4% | -5.5% | -12.1% |
| http | traefik | 512 | 132,239 | 3.34 | 10.20 |  | 63.1 | 0 | -0.3% | +1.6% | -0.6% |
| http | caddy | 512 | 151,449 | 3.19 | 6.66 |  | 37.8 | 0 | +0.7% | -0.2% | -1.0% |
| http | nginx | 512 | 401,541 | 1.26 | 1.75 |  | 9.7 | 0 | +0.9% | -1.9% | +1.0% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 1.59 | 3.55 |
| http | traefik | 10.76 | 4.27 |
| http | caddy | 8.84 | 4.26 |
| http | nginx | 1.29 | 3.68 |
