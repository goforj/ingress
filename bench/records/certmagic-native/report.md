# Ingress benchmark

Run 20261229T023137.860510Z at `5e4b50079f418e4969d5f5e1b693a10bdd039f21`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 5 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **standard**.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 57,570 | 50,093 | 38,166 | 115,717 |
| churn | 7,516 | 6,621 | 6,442 | 5,887 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 0 | 0 | 0 | 0 |
| churn | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 14.59 | 21.78 | 22.96 | 5.54 |
| churn | 4.19 | 5.33 | 4.95 | 3.34 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 75.64 | 278.69 | 119.03 | 31.16 |
| churn | 14.98 | 42.49 | 23.87 | 8.10 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 34.41 | 39.67 | 51.77 | 17.26 |
| churn | 261.12 | 298.78 | 307.80 | 338.01 |

## Proxy images

- GoForj: `sha256:18b52f2e6c0ab06ec300e4d93ca32073e07323de8510d4a2b5dad283ebf411fe`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| tls | go | 512 | 57,570 | 8.31 | 14.59 |  | 75.6 | 0 |
| tls | traefik | 512 | 50,093 | 9.63 | 21.78 |  | 278.7 | 0 |
| tls | caddy | 512 | 38,166 | 11.99 | 22.96 |  | 119.0 | 0 |
| tls | nginx | 512 | 115,717 | 4.40 | 5.54 |  | 31.2 | 0 |
| churn | go | 16 | 7,516 | 2.03 | 4.19 |  | 15.0 | 0 |
| churn | traefik | 16 | 6,621 | 2.21 | 5.33 |  | 42.5 | 0 |
| churn | caddy | 16 | 6,442 | 2.32 | 4.95 |  | 23.9 | 0 |
| churn | nginx | 16 | 5,887 | 2.69 | 3.34 |  | 8.1 | 0 |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tls | go | 21.91 | 12.50 |
| tls | traefik | 27.06 | 12.61 |
| tls | caddy | 39.67 | 12.10 |
| tls | nginx | 6.76 | 10.49 |
| churn | go | 223.63 | 37.49 |
| churn | traefik | 258.57 | 40.21 |
| churn | caddy | 263.53 | 44.27 |
| churn | nginx | 284.13 | 53.88 |
