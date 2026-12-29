# Ingress benchmark

Run 20261229T023325.810147Z at `5e4b50079f418e4969d5f5e1b693a10bdd039f21`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 5 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 114,714 | 49,823 | 37,681 | 114,676 |
| churn | 8,066 | 6,654 | 6,446 | 5,901 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 0 | 0 | 0 | 0 |
| churn | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 6.35 | 21.59 | 24.04 | 5.52 |
| churn | 3.82 | 5.12 | 4.89 | 3.21 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 38.86 | 285.64 | 126.45 | 31.20 |
| churn | 16.64 | 44.89 | 22.68 | 7.76 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 17.39 | 39.83 | 52.54 | 17.42 |
| churn | 239.37 | 297.97 | 307.06 | 337.52 |

## Proxy images

- GoForj: `sha256:d88704ec0540855cd139790765c12ca9341da22d6ca9db104e96d8aa7a6e7ad1`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261229T023137.860510Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| tls | go | 512 | 114,714 | 4.43 | 6.35 |  | 38.9 | 0 | +99.3% | -56.4% | -48.6% |
| tls | traefik | 512 | 49,823 | 9.68 | 21.59 |  | 285.6 | 0 | -0.5% | -0.9% | +2.5% |
| tls | caddy | 512 | 37,681 | 12.19 | 24.04 |  | 126.4 | 0 | -1.3% | +4.7% | +6.2% |
| tls | nginx | 512 | 114,676 | 4.41 | 5.52 |  | 31.2 | 0 | -0.9% | -0.3% | +0.1% |
| churn | go | 16 | 8,066 | 1.86 | 3.82 |  | 16.6 | 0 | +7.3% | -8.7% | +11.1% |
| churn | traefik | 16 | 6,654 | 2.20 | 5.12 |  | 44.9 | 0 | +0.5% | -3.9% | +5.6% |
| churn | caddy | 16 | 6,446 | 2.31 | 4.89 |  | 22.7 | 0 | +0.1% | -1.2% | -5.0% |
| churn | nginx | 16 | 5,901 | 2.69 | 3.21 |  | 7.8 | 0 | +0.2% | -3.9% | -4.2% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tls | go | 6.38 | 11.01 |
| tls | traefik | 27.17 | 12.66 |
| tls | caddy | 39.14 | 13.40 |
| tls | nginx | 6.78 | 10.64 |
| churn | go | 200.96 | 38.41 |
| churn | traefik | 260.02 | 37.95 |
| churn | caddy | 268.08 | 38.98 |
| churn | nginx | 279.77 | 57.75 |
