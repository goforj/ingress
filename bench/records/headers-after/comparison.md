# Ingress benchmark

Run 20261225T042451.876727Z at `6299c230cf477bb4985e7ee61685f4d18aca14ff` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 5 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| api | 139,796 | 57,680 | 41,755 | 136,474 |
| tls | 112,685 | 50,431 | 38,054 | 114,987 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| api | 0 | 0 | 0 | 0 |
| tls | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| api | 2.09 | 7.62 | 7.82 | 1.86 |
| tls | 6.30 | 21.69 | 23.59 | 5.18 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| api | 19.36 | 104.61 | 46.72 | 13.46 |
| tls | 38.77 | 278.23 | 122.11 | 31.20 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| api | 14.20 | 34.52 | 47.50 | 14.62 |
| tls | 17.73 | 39.41 | 52.08 | 17.36 |

## Proxy images

- GoForj: `sha256:ec1c2751d7e61aff7306956ec0c2c5b0bd0e67258a89636925490f99dfa82f2e`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T042235.075245Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| api | go | 128 | 139,796 | 0.88 | 2.09 |  | 19.4 | 0 | +1.7% | +1.9% | +5.7% |
| api | traefik | 128 | 57,680 | 1.94 | 7.62 |  | 104.6 | 0 | -0.1% | +0.3% | -1.4% |
| api | caddy | 128 | 41,755 | 2.63 | 7.82 |  | 46.7 | 0 | +0.3% | -2.3% | +0.5% |
| api | nginx | 128 | 136,474 | 0.88 | 1.86 |  | 13.5 | 0 | -0.3% | +2.5% | +1.4% |
| tls | go | 512 | 112,685 | 4.51 | 6.30 |  | 38.8 | 0 | +1.0% | -2.5% | -0.5% |
| tls | traefik | 512 | 50,431 | 9.57 | 21.69 |  | 278.2 | 0 | +0.4% | +0.8% | -4.0% |
| tls | caddy | 512 | 38,054 | 12.12 | 23.59 |  | 122.1 | 0 | -1.2% | +4.0% | -2.2% |
| tls | nginx | 512 | 114,987 | 4.43 | 5.18 |  | 31.2 | 0 | -1.8% | -4.5% | +1.8% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| api | go | 5.23 | 8.97 |
| api | traefik | 23.84 | 10.68 |
| api | caddy | 36.08 | 11.42 |
| api | nginx | 5.79 | 8.83 |
| tls | go | 6.52 | 11.22 |
| tls | traefik | 26.90 | 12.51 |
| tls | caddy | 39.00 | 13.09 |
| tls | nginx | 6.76 | 10.60 |
