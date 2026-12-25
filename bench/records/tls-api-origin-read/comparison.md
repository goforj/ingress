# Ingress benchmark

Run 20261225T075250.754229Z at `b1e2031bffb86708e77b74694a4bef6e08fa0a3d` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 5 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 113,121 | 50,194 | 38,221 | 115,875 |
| api | 130,189 | 57,269 | 41,581 | 137,526 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 0 | 0 | 0 | 0 |
| api | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 8.26 | 21.54 | 22.90 | 5.56 |
| api | 2.27 | 7.61 | 8.09 | 1.44 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 36.37 | 264.80 | 121.32 | 31.06 |
| api | 19.32 | 87.71 | 48.19 | 13.57 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 17.63 | 39.64 | 51.87 | 17.22 |
| api | 15.22 | 34.81 | 47.79 | 14.50 |

## Proxy images

- GoForj: `sha256:a66dc56bbadd23f3fc8d93a136598db4e9eb68902a3a90ac2d2c8f321890af52`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T075025.650785Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| tls | go | 512 | 113,121 | 4.37 | 8.26 |  | 36.4 | 0 | -2.9% | +34.9% | +5.4% |
| tls | traefik | 512 | 50,194 | 9.63 | 21.54 |  | 264.8 | 0 | +0.0% | +0.7% | -6.5% |
| tls | caddy | 512 | 38,221 | 11.99 | 22.90 |  | 121.3 | 0 | +0.8% | -1.1% | -4.1% |
| tls | nginx | 512 | 115,875 | 4.37 | 5.56 |  | 31.1 | 0 | -0.4% | +4.3% | +0.8% |
| api | go | 128 | 130,189 | 0.94 | 2.27 |  | 19.3 | 0 | -8.0% | +13.1% | -2.1% |
| api | traefik | 128 | 57,269 | 1.95 | 7.61 |  | 87.7 | 0 | -0.2% | -1.1% | -6.4% |
| api | caddy | 128 | 41,581 | 2.63 | 8.09 |  | 48.2 | 0 | -1.2% | +2.2% | +1.6% |
| api | nginx | 128 | 137,526 | 0.93 | 1.44 |  | 13.6 | 0 | -0.1% | -2.5% | +4.4% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tls | go | 6.50 | 11.12 |
| tls | traefik | 27.31 | 12.32 |
| tls | caddy | 38.84 | 13.03 |
| tls | nginx | 6.83 | 10.39 |
| api | go | 5.61 | 9.61 |
| api | traefik | 23.80 | 11.01 |
| api | caddy | 36.79 | 11.00 |
| api | nginx | 5.65 | 8.85 |
