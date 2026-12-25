# Ingress benchmark

Run 20261225T050857.666219Z at `5c3a296713a09bf88ae628800682efcf79912366` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 15 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. **FAIL** marks failed verification. See the trial medians for counts and observed rates.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls2k | FAIL | 40,611 | 32,979 | 88,947 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls2k | 1,753 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls2k | FAIL | 79.76 | 80.98 | 25.31 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls2k | FAIL | 721.12 | 338.56 | 107.80 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls2k | FAIL | 49.10 | 60.44 | 22.45 |

## Proxy images

- GoForj: `sha256:8ddf571631b0c317c2130ab1ee9b5d7a5cb4f648ecd4d62decb8e5b5d48d9f6f`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| tls2k | go | 2000 | 90,878 | 12.36 | 15.07 |  | 103.9 | 1753 FAIL |
| tls2k | traefik | 2000 | 40,611 | 47.01 | 79.76 |  | 721.1 | 0 |
| tls2k | caddy | 2000 | 32,979 | 55.64 | 80.98 |  | 338.6 | 0 |
| tls2k | nginx | 2000 | 88,947 | 22.24 | 25.31 |  | 107.8 | 0 |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tls2k | go | FAIL | FAIL |
| tls2k | traefik | 31.38 | 17.72 |
| tls2k | caddy | 43.07 | 17.38 |
| tls2k | nginx | 8.57 | 13.88 |
