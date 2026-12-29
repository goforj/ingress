# Ingress benchmark

Run 20261225T080921.285885Z at `e263b5efb08165207f2d9b72443b25f7dad96755`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 4. Timed workloads run for 8 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 432,723 | 147,285 | 150,422 | 412,181 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0.30 | 1.85 | 1.87 | 0.20 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 6.73 | 44.18 | 25.00 | 5.96 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 4.61 | 13.48 | 13.15 | 4.84 |

## Proxy images

- GoForj: `sha256:f52692abdb27dabe78ed88c94bf7f4e7255ee3981e6a94474c572852d25fcfaa`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T061854.948524Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| http | go | 64 | 432,723 | 0.13 | 0.30 |  | 6.7 | 0 | +12.5% | +13.9% | -22.5% |
| http | traefik | 64 | 147,285 | 0.34 | 1.85 |  | 44.2 | 0 | +0.2% | -0.7% | -6.0% |
| http | caddy | 64 | 150,422 | 0.32 | 1.87 |  | 25.0 | 0 | +0.2% | -0.1% | +0.9% |
| http | nginx | 64 | 412,181 | 0.16 | 0.20 |  | 6.0 | 0 | -0.1% | -4.1% | -3.8% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 0.87 | 3.75 |
| http | traefik | 9.44 | 4.07 |
| http | caddy | 9.07 | 4.09 |
| http | nginx | 1.19 | 3.65 |
