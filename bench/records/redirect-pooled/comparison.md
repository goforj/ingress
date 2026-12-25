# Ingress benchmark

Run 20261225T034959.819486Z at `e5705c3a349973533a5f38f27054d02b190aba00` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 5 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 369,698 | 147,254 | 149,196 | 411,181 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0.45 | 1.86 | 1.88 | 0.21 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 11.91 | 40.84 | 24.11 | 6.11 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 5.39 | 13.53 | 13.26 | 4.85 |

## Proxy images

- GoForj: `sha256:5290b78de02d86c1d7cc603a9a2a00e7c21d1953706a8bcc66259ce114f4dc2f`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T034822.898070Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| http | go | 64 | 369,698 | 0.15 | 0.45 |  | 11.9 | 0 | +69.3% | -48.4% | -17.9% |
| http | traefik | 64 | 147,254 | 0.34 | 1.86 |  | 40.8 | 0 | +0.1% | +0.9% | -4.8% |
| http | caddy | 64 | 149,196 | 0.32 | 1.88 |  | 24.1 | 0 | -0.7% | +0.3% | +3.8% |
| http | nginx | 64 | 411,181 | 0.15 | 0.21 |  | 6.1 | 0 | +0.2% | +2.7% | -2.0% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 1.61 | 3.78 |
| http | traefik | 9.38 | 4.14 |
| http | caddy | 9.17 | 4.09 |
| http | nginx | 1.15 | 3.70 |
