# Ingress benchmark

Run 20261225T035933.379640Z at `27cd06928d8e8ac87eba856adbdf7f88a0c53239` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 5 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| api | 139,483 | 58,009 | 41,396 | 135,592 |
| tls | 112,361 | 49,847 | 38,039 | 115,549 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| api | 0 | 0 | 0 | 0 |
| tls | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| api | 1.99 | 7.51 | 8.02 | 1.62 |
| tls | 6.22 | 22.07 | 23.07 | 5.72 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| api | 20.04 | 117.43 | 47.45 | 13.49 |
| tls | 38.63 | 278.29 | 114.05 | 30.97 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| api | 14.25 | 34.20 | 47.66 | 14.71 |
| tls | 17.80 | 39.96 | 52.08 | 17.25 |

## Proxy images

- GoForj: `sha256:d5dcb0b20ef3237f661d9add3dcd1a6ee126f0e5352d0cc4fec2b0a3893c0ee8`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T035710.626441Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| api | go | 128 | 139,483 | 0.89 | 1.99 |  | 20.0 | 0 | +6.6% | -7.7% | -0.4% |
| api | traefik | 128 | 58,009 | 1.93 | 7.51 |  | 117.4 | 0 | +0.5% | -1.8% | +4.4% |
| api | caddy | 128 | 41,396 | 2.63 | 8.02 |  | 47.4 | 0 | -1.3% | -0.8% | +0.8% |
| api | nginx | 128 | 135,592 | 0.98 | 1.62 |  | 13.5 | 0 | -1.7% | +13.4% | +0.8% |
| tls | go | 512 | 112,361 | 4.53 | 6.22 |  | 38.6 | 0 | -0.8% | -1.2% | +0.3% |
| tls | traefik | 512 | 49,847 | 9.68 | 22.07 |  | 278.3 | 0 | -0.3% | +1.4% | +2.9% |
| tls | caddy | 512 | 38,039 | 12.10 | 23.07 |  | 114.0 | 0 | +0.9% | -1.0% | -7.2% |
| tls | nginx | 512 | 115,549 | 4.40 | 5.72 |  | 31.0 | 0 | +0.4% | +3.8% | -0.6% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| api | go | 5.36 | 8.88 |
| api | traefik | 23.49 | 10.71 |
| api | caddy | 36.06 | 11.61 |
| api | nginx | 6.02 | 8.69 |
| tls | go | 7.02 | 10.78 |
| tls | traefik | 26.71 | 13.25 |
| tls | caddy | 39.31 | 12.78 |
| tls | nginx | 6.97 | 10.29 |
