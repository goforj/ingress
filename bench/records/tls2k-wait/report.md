# Ingress benchmark

Run 20261225T051137.649802Z at `5c3a296713a09bf88ae628800682efcf79912366` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 15 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls2k | 89,643 | 40,745 | 32,911 | 88,030 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls2k | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls2k | 26.62 | 79.83 | 80.43 | 25.29 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls2k | 111.29 | 710.45 | 330.20 | 106.81 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls2k | 22.32 | 49.01 | 60.63 | 22.68 |

## Proxy images

- GoForj: `sha256:47d86a57e125938070008a3ba144fa175874c6491b4fdd0f06161e42266e6169`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| tls2k | go | 2000 | 89,643 | 22.21 | 26.62 |  | 111.3 | 0 |
| tls2k | traefik | 2000 | 40,745 | 46.91 | 79.83 |  | 710.4 | 0 |
| tls2k | caddy | 2000 | 32,911 | 55.63 | 80.43 |  | 330.2 | 0 |
| tls2k | nginx | 2000 | 88,030 | 22.66 | 25.29 |  | 106.8 | 0 |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tls2k | go | 8.59 | 13.73 |
| tls2k | traefik | 30.67 | 18.35 |
| tls2k | caddy | 42.78 | 17.86 |
| tls2k | nginx | 8.53 | 14.15 |
