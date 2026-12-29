# Ingress benchmark

Run 20261225T200801.603861Z at `27334d531b4590d6ef9f60afb9055c7c8360ddc8`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 4. Timed workloads run for 7 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 106,605 | 47,957 | 36,529 | 104,769 |
| api | 128,583 | 54,432 | 39,751 | 125,047 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 0 | 0 | 0 | 0 |
| api | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 6.95 | 22.32 | 24.08 | 7.14 |
| api | 2.24 | 7.80 | 8.35 | 1.80 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 36.54 | 308.24 | 132.28 | 31.58 |
| api | 18.59 | 95.55 | 48.95 | 13.74 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 18.74 | 41.43 | 54.32 | 19.04 |
| api | 15.49 | 36.63 | 49.72 | 15.94 |

## Proxy images

- GoForj: `sha256:e6f3769e91c165172da1e8346abe907e2e62f52591d7cebb6214ac5d02826342`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T193114.016007Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| tls | go | 512 | 106,605 | 4.76 | 6.95 |  | 36.5 | 0 | +93.9% | -55.7% | -52.8% |
| tls | traefik | 512 | 47,957 | 10.06 | 22.32 |  | 308.2 | 0 | +0.1% | -0.6% | +6.4% |
| tls | caddy | 512 | 36,529 | 12.77 | 24.08 |  | 132.3 | 0 | -0.6% | +1.1% | +4.5% |
| tls | nginx | 512 | 104,769 | 4.76 | 7.14 |  | 31.6 | 0 | -1.3% | +11.7% | +0.3% |
| api | go | 128 | 128,583 | 0.96 | 2.24 |  | 18.6 | 0 | +110.3% | -56.2% | -40.4% |
| api | traefik | 128 | 54,432 | 2.06 | 7.80 |  | 95.6 | 0 | -0.7% | -0.0% | -13.6% |
| api | caddy | 128 | 39,751 | 2.74 | 8.35 |  | 49.0 | 0 | -0.1% | -1.3% | -2.4% |
| api | nginx | 128 | 125,047 | 1.00 | 1.80 |  | 13.7 | 0 | +0.4% | +2.6% | +1.0% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tls | go | 6.77 | 12.05 |
| tls | traefik | 27.78 | 13.68 |
| tls | caddy | 40.12 | 14.42 |
| tls | nginx | 6.99 | 11.98 |
| api | go | 5.40 | 10.11 |
| api | traefik | 24.54 | 12.14 |
| api | caddy | 37.09 | 12.38 |
| api | nginx | 6.05 | 9.88 |
