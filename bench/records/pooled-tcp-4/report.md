# Ingress benchmark

Run 20261225T205623.761442Z at `c2098e4301afc662644ee37c6ea36422d1df355b`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 4. Timed workloads run for 7 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. N/A marks raw TCP and UDP workloads unavailable in stock Caddy.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 86,347 | 96,745 | N/A | 92,561 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 0 | 0 | N/A | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 0.11 | 0.10 | N/A | 0.10 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 7.49 | 22.65 | N/A | 4.92 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 14.75 | 14.92 | N/A | 13.38 |

## Proxy images

- GoForj: `sha256:e6f3769e91c165172da1e8346abe907e2e62f52591d7cebb6214ac5d02826342`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| tcp | go | 4 | 86,347 | 0.04 | 0.11 |  | 7.5 | 0 |
| tcp | traefik | 4 | 96,745 | 0.04 | 0.10 |  | 22.6 | 0 |
| tcp | nginx | 4 | 92,561 | 0.03 | 0.10 |  | 4.9 | 0 |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tcp | go | 1.32 | 13.40 |
| tcp | traefik | 3.05 | 11.87 |
| tcp | nginx | 1.33 | 12.03 |
