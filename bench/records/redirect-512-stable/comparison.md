# Ingress benchmark

Run 20261225T081210.654728Z at `e263b5efb08165207f2d9b72443b25f7dad96755`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 4. Timed workloads run for 8 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 449,360 | 133,623 | 151,975 | 402,276 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 1.71 | 9.96 | 6.52 | 1.72 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 12.25 | 64.01 | 38.27 | 9.60 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 4.44 | 14.89 | 13.07 | 4.96 |

## Proxy images

- GoForj: `sha256:f52692abdb27dabe78ed88c94bf7f4e7255ee3981e6a94474c572852d25fcfaa`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T061553.704874Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| http | go | 512 | 449,360 | 1.12 | 1.71 |  | 12.3 | 0 | +14.8% | -6.8% | -27.9% |
| http | traefik | 512 | 133,623 | 3.33 | 9.96 |  | 64.0 | 0 | +0.8% | -1.5% | -3.3% |
| http | caddy | 512 | 151,975 | 3.19 | 6.52 |  | 38.3 | 0 | +0.5% | -2.1% | -3.7% |
| http | nginx | 512 | 402,276 | 1.27 | 1.72 |  | 9.6 | 0 | -0.1% | -1.5% | +0.2% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 0.81 | 3.63 |
| http | traefik | 10.71 | 4.17 |
| http | caddy | 8.82 | 4.23 |
| http | nginx | 1.22 | 3.71 |
