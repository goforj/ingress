# Ingress benchmark

Run 20261225T215351.076601Z at `256b5ebc7af4d9e31ac0e98da017476bb0681d6f`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 4. Timed workloads run for 7 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. N/A marks raw TCP and UDP workloads unavailable in stock Caddy.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 18,146 | 19,536 | N/A | 15,442 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 0 | 0 | N/A | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 0.16 | 0.15 | N/A | 0.17 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 7.40 | 22.55 | N/A | 5.04 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 29.71 | 27.34 | N/A | 26.16 |

## Proxy images

- GoForj: `sha256:716d5f5b9511124cb3ad6fa1b36709c0758e17a5785dc52649c9e30284b1138a`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| tcp | go | 1 | 18,146 | 0.04 | 0.16 |  | 7.4 | 0 |
| tcp | traefik | 1 | 19,536 | 0.04 | 0.15 |  | 22.6 | 0 |
| tcp | nginx | 1 | 15,442 | 0.06 | 0.17 |  | 5.0 | 0 |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tcp | go | 6.59 | 22.94 |
| tcp | traefik | 5.82 | 21.31 |
| tcp | nginx | 2.48 | 23.81 |
