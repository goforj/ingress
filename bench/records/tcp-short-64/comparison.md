# Ingress benchmark

Run 20261225T214154.323789Z at `256b5ebc7af4d9e31ac0e98da017476bb0681d6f`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 4. Timed workloads run for 7 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. N/A marks raw TCP and UDP workloads unavailable in stock Caddy.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 180,699 | 175,340 | N/A | 185,575 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 0 | 0 | N/A | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 0.86 | 0.90 | N/A | 0.82 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 8.55 | 30.05 | N/A | 7.08 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 10.95 | 11.31 | N/A | 10.62 |

## Proxy images

- GoForj: `sha256:716d5f5b9511124cb3ad6fa1b36709c0758e17a5785dc52649c9e30284b1138a`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T212542.507922Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| tcp | go | 64 | 180,699 | 0.28 | 0.86 |  | 8.6 | 0 | -1.5% | +2.7% | -3.1% |
| tcp | traefik | 64 | 175,340 | 0.34 | 0.90 |  | 30.1 | 0 | +0.6% | -1.7% | +9.9% |
| tcp | nginx | 64 | 185,575 | 0.31 | 0.82 |  | 7.1 | 0 | +1.7% | -0.9% | -0.1% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tcp | go | 0.67 | 10.26 |
| tcp | traefik | 1.52 | 9.83 |
| tcp | nginx | 0.74 | 9.88 |
