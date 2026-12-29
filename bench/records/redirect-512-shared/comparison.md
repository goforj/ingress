# Ingress benchmark

Run 20261225T062416.110367Z at `ab12beb3dad4e8bb3950b0a971b946031e9b6fd4` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 4. Timed workloads run for 8 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 457,625 | 132,880 | 151,311 | 403,202 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 1.74 | 10.01 | 6.58 | 1.78 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 12.50 | 67.48 | 37.93 | 9.69 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 4.36 | 14.98 | 13.14 | 4.95 |

## Proxy images

- GoForj: `sha256:29e904d37537d1e0e22d049ab44a57dd3100d7d54f8deea7abac0d9708c4d3dc`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T061553.704874Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| http | go | 512 | 457,625 | 1.10 | 1.74 |  | 12.5 | 0 | +16.9% | -5.4% | -26.5% |
| http | traefik | 512 | 132,880 | 3.34 | 10.01 |  | 67.5 | 0 | +0.2% | -1.0% | +1.9% |
| http | caddy | 512 | 151,311 | 3.20 | 6.58 |  | 37.9 | 0 | +0.1% | -1.3% | -4.6% |
| http | nginx | 512 | 403,202 | 1.23 | 1.78 |  | 9.7 | 0 | +0.2% | +2.2% | +1.1% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 0.76 | 3.60 |
| http | traefik | 10.64 | 4.25 |
| http | caddy | 8.85 | 4.23 |
| http | nginx | 1.27 | 3.68 |
