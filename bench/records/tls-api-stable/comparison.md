# Ingress benchmark

Run 20261225T081502.072818Z at `e263b5efb08165207f2d9b72443b25f7dad96755`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 5 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 114,310 | 49,847 | 37,941 | 114,710 |
| api | 141,712 | 58,028 | 42,195 | 137,956 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 0 | 0 | 0 | 0 |
| api | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 6.31 | 21.62 | 22.99 | 5.47 |
| api | 1.98 | 7.55 | 7.85 | 1.49 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 36.62 | 269.89 | 122.04 | 31.10 |
| api | 18.11 | 106.01 | 43.54 | 13.22 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 17.46 | 39.77 | 52.33 | 17.39 |
| api | 14.03 | 34.27 | 47.10 | 14.44 |

## Proxy images

- GoForj: `sha256:f52692abdb27dabe78ed88c94bf7f4e7255ee3981e6a94474c572852d25fcfaa`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T071231.656747Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| tls | go | 512 | 114,310 | 4.45 | 6.31 |  | 36.6 | 0 | -0.8% | +4.4% | +7.0% |
| tls | traefik | 512 | 49,847 | 9.62 | 21.62 |  | 269.9 | 0 | -0.7% | -1.5% | -6.2% |
| tls | caddy | 512 | 37,941 | 12.16 | 22.99 |  | 122.0 | 0 | -0.2% | -0.1% | +2.7% |
| tls | nginx | 512 | 114,710 | 4.36 | 5.47 |  | 31.1 | 0 | -0.7% | -7.7% | -1.0% |
| api | go | 128 | 141,712 | 0.87 | 1.98 |  | 18.1 | 0 | +1.0% | -1.2% | +1.5% |
| api | traefik | 128 | 58,028 | 1.93 | 7.55 |  | 106.0 | 0 | +1.9% | -2.0% | +13.3% |
| api | caddy | 128 | 42,195 | 2.60 | 7.85 |  | 43.5 | 0 | +2.1% | -3.9% | -8.5% |
| api | nginx | 128 | 137,956 | 0.90 | 1.49 |  | 13.2 | 0 | +0.8% | -8.3% | -1.6% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tls | go | 6.58 | 10.88 |
| tls | traefik | 27.39 | 12.38 |
| tls | caddy | 39.49 | 12.84 |
| tls | nginx | 6.82 | 10.57 |
| api | go | 5.17 | 8.86 |
| api | traefik | 23.45 | 10.81 |
| api | caddy | 35.50 | 11.60 |
| api | nginx | 5.76 | 8.68 |
