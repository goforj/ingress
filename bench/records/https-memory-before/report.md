# Ingress benchmark

Run 20261225T043306.276918Z at `4809a39142f063ace0b3aa52e808d76f06d5d811`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 6 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 112,988 | 50,549 | 38,129 | 114,692 |
| api | 142,152 | 57,683 | 41,535 | 137,006 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 0 | 0 | 0 | 0 |
| api | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 6.31 | 21.41 | 22.89 | 5.48 |
| api | 1.96 | 7.63 | 8.05 | 1.56 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 40.82 | 293.27 | 121.18 | 31.29 |
| api | 17.60 | 101.61 | 47.76 | 13.41 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 17.67 | 39.29 | 51.95 | 17.40 |
| api | 14.00 | 34.49 | 47.75 | 14.55 |

## Proxy images

- GoForj: `sha256:ec1c2751d7e61aff7306956ec0c2c5b0bd0e67258a89636925490f99dfa82f2e`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| tls | go | 512 | 112,988 | 4.50 | 6.31 |  | 40.8 | 0 |
| tls | traefik | 512 | 50,549 | 9.54 | 21.41 |  | 293.3 | 0 |
| tls | caddy | 512 | 38,129 | 12.08 | 22.89 |  | 121.2 | 0 |
| tls | nginx | 512 | 114,692 | 4.42 | 5.48 |  | 31.3 | 0 |
| api | go | 128 | 142,152 | 0.87 | 1.96 |  | 17.6 | 0 |
| api | traefik | 128 | 57,683 | 1.94 | 7.63 |  | 101.6 | 0 |
| api | caddy | 128 | 41,535 | 2.62 | 8.05 |  | 47.8 | 0 |
| api | nginx | 128 | 137,006 | 0.90 | 1.56 |  | 13.4 | 0 |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tls | go | 6.79 | 10.88 |
| tls | traefik | 26.30 | 12.99 |
| tls | caddy | 38.45 | 13.50 |
| tls | nginx | 6.65 | 10.75 |
| api | go | 5.26 | 8.74 |
| api | traefik | 23.76 | 10.73 |
| api | caddy | 36.15 | 11.60 |
| api | nginx | 5.79 | 8.77 |
