# Ingress benchmark

Run 20261225T054725.942473Z at `3ccc1ce1734619fbb858dc4562ef5ab2f7deffc1` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 4 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 390,470 | 132,624 | 150,444 | 397,802 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 1.94 | 10.04 | 6.67 | 1.78 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 19.10 | 63.50 | 38.20 | 9.57 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 5.11 | 14.99 | 13.20 | 5.01 |

## Proxy images

- GoForj: `sha256:178c435bba85bcfb9a17c030b75c34785e458d4c75094e480599e23d2e0b3b44`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T054202.995199Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| http | go | 512 | 390,470 | 1.30 | 1.94 |  | 19.1 | 0 | +9.9% | -10.2% | +37.1% |
| http | traefik | 512 | 132,624 | 3.34 | 10.04 |  | 63.5 | 0 | -0.7% | +0.6% | +0.6% |
| http | caddy | 512 | 150,444 | 3.22 | 6.67 |  | 38.2 | 0 | -1.5% | +1.1% | +0.6% |
| http | nginx | 512 | 397,802 | 1.28 | 1.78 |  | 9.6 | 0 | -0.9% | -1.9% | -1.2% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 1.61 | 3.50 |
| http | traefik | 10.56 | 4.43 |
| http | caddy | 9.06 | 4.14 |
| http | nginx | 1.23 | 3.78 |
