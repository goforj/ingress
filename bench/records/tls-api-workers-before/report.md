# Ingress benchmark

Run 20261225T070316.535296Z at `b1e2031bffb86708e77b74694a4bef6e08fa0a3d`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 5 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 107,638 | 50,341 | 38,412 | 114,760 |
| api | 130,847 | 57,053 | 41,551 | 137,508 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 0 | 0 | 0 | 0 |
| api | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 12.10 | 21.61 | 22.80 | 6.00 |
| api | 2.17 | 7.58 | 8.03 | 1.49 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 36.38 | 274.62 | 131.12 | 31.31 |
| api | 18.11 | 87.41 | 47.59 | 13.59 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 17.08 | 39.38 | 51.49 | 17.38 |
| api | 14.02 | 34.92 | 47.64 | 14.50 |

## Proxy images

- GoForj: `sha256:c09793e5873e8d3fef44ccd07c01c400695d588b4519d3b107e82ee879ff2974`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| tls | go | 512 | 107,638 | 4.45 | 12.10 |  | 36.4 | 0 |
| tls | traefik | 512 | 50,341 | 9.56 | 21.61 |  | 274.6 | 0 |
| tls | caddy | 512 | 38,412 | 11.93 | 22.80 |  | 131.1 | 0 |
| tls | nginx | 512 | 114,760 | 4.41 | 6.00 |  | 31.3 | 0 |
| api | go | 128 | 130,847 | 0.91 | 2.17 |  | 18.1 | 0 |
| api | traefik | 128 | 57,053 | 1.96 | 7.58 |  | 87.4 | 0 |
| api | caddy | 128 | 41,551 | 2.64 | 8.03 |  | 47.6 | 0 |
| api | nginx | 128 | 137,508 | 0.93 | 1.49 |  | 13.6 | 0 |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tls | go | 6.49 | 10.58 |
| tls | traefik | 26.52 | 12.86 |
| tls | caddy | 38.47 | 13.02 |
| tls | nginx | 6.83 | 10.54 |
| api | go | 5.25 | 8.77 |
| api | traefik | 23.84 | 11.08 |
| api | caddy | 35.53 | 12.11 |
| api | nginx | 5.80 | 8.70 |
