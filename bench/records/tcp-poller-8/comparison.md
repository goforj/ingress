# Ingress benchmark

Run 20261225T220749.380879Z at `c4b82b41192aa294e06d7836eec20671f8aa55ad`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 4. Timed workloads run for 7 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. N/A marks raw TCP and UDP workloads unavailable in stock Caddy.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 113,504 | 122,484 | N/A | 115,166 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 0 | 0 | N/A | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 0.16 | 0.15 | N/A | 0.14 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 5.78 | 22.70 | N/A | 5.29 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 16.74 | 15.33 | N/A | 15.36 |

## Proxy images

- GoForj: `sha256:12eb33f326e6701f8bdbe5ce318d4dcb3c48e1beb8bc32d9c37139bc1e12bc6c`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T220152.573269Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| tcp | go | 8 | 113,504 | 0.07 | 0.16 |  | 5.8 | 0 | -4.8% | +18.8% | -23.1% |
| tcp | traefik | 8 | 122,484 | 0.06 | 0.15 |  | 22.7 | 0 | -1.3% | -1.3% | -7.4% |
| tcp | nginx | 8 | 115,166 | 0.07 | 0.14 |  | 5.3 | 0 | +3.0% | -2.8% | +0.1% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tcp | go | 2.98 | 13.83 |
| tcp | traefik | 2.59 | 12.81 |
| tcp | nginx | 1.46 | 13.90 |
