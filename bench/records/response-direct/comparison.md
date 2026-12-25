# Ingress benchmark

Run 20261225T050457.877312Z at `5c3a296713a09bf88ae628800682efcf79912366` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 5 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 118,041 | 50,505 | 37,884 | 115,789 |
| api | 143,262 | 58,293 | 41,827 | 137,602 |
| download | 1,463 | 2,462 | 2,443 | 1,231 |
| events | 315 | 314 | 314 | 311 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 0 | 0 | 0 | 0 |
| api | 0 | 0 | 0 | 0 |
| download | 0 | 0 | 0 | 0 |
| events | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 6.28 | 21.49 | 23.15 | 5.35 |
| api | 1.95 | 7.55 | 8.05 | 1.54 |
| download | 22.73 | 12.56 | 12.58 | 32.86 |
| events | 103.29 | 104.31 | 106.49 | 104.19 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 34.60 | 304.19 | 126.05 | 31.10 |
| api | 17.73 | 107.88 | 47.18 | 13.25 |
| download | 24.02 | 51.04 | 34.16 | 18.00 |
| events | 11.30 | 38.77 | 24.34 | 8.88 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 16.90 | 39.30 | 52.29 | 17.25 |
| api | 13.91 | 33.97 | 47.14 | 14.48 |
| download | 1,364.43 | 810.52 | 816.12 | 1,617.68 |
| events | 198.81 | 325.10 | 374.59 | 198.92 |

## Proxy images

- GoForj: `sha256:dd7482a51d83557dcadc50b8487f1929ed2eef1236f7e3b899f4e58f10e53866`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T050042.639597Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| tls | go | 512 | 118,041 | 4.29 | 6.28 |  | 34.6 | 0 | +4.8% | -5.9% | -0.4% |
| tls | traefik | 512 | 50,505 | 9.53 | 21.49 |  | 304.2 | 0 | +0.3% | -0.6% | +5.0% |
| tls | caddy | 512 | 37,884 | 12.10 | 23.15 |  | 126.0 | 0 | +0.2% | -1.3% | +8.5% |
| tls | nginx | 512 | 115,789 | 4.37 | 5.35 |  | 31.1 | 0 | -0.1% | -0.2% | -0.5% |
| api | go | 128 | 143,262 | 0.86 | 1.95 |  | 17.7 | 0 | +1.6% | -2.5% | -1.0% |
| api | traefik | 128 | 58,293 | 1.92 | 7.55 |  | 107.9 | 0 | +0.6% | +0.5% | -13.7% |
| api | caddy | 128 | 41,827 | 2.58 | 8.05 |  | 47.2 | 0 | -0.4% | +1.2% | -10.4% |
| api | nginx | 128 | 137,602 | 0.90 | 1.54 |  | 13.2 | 0 | -0.4% | +4.1% | +1.2% |
| download | go | 16 | 1,463 | 10.46 | 22.73 |  | 24.0 | 0 | -41.5% | +68.4% | -2.3% |
| download | traefik | 16 | 2,462 | 6.34 | 12.56 |  | 51.0 | 0 | -0.3% | +2.1% | +2.0% |
| download | caddy | 16 | 2,443 | 6.39 | 12.58 |  | 34.2 | 0 | -0.7% | +1.0% | -0.8% |
| download | nginx | 16 | 1,231 | 12.04 | 32.86 |  | 18.0 | 0 | +5.1% | -2.7% | -5.0% |
| events | go | 32 | 315 | 101.57 | 103.29 | 2.44 | 11.3 | 0 | +0.1% | -0.1% | -1.4% |
| events | traefik | 32 | 314 | 101.81 | 104.31 | 3.56 | 38.8 | 0 | +0.7% | -0.5% | -0.3% |
| events | caddy | 32 | 314 | 101.73 | 106.49 | 5.62 | 24.3 | 0 | +0.1% | +0.8% | +1.0% |
| events | nginx | 32 | 311 | 102.19 | 104.19 | 3.50 | 8.9 | 0 | +0.1% | +0.3% | -0.9% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tls | go | 6.06 | 10.85 |
| tls | traefik | 26.70 | 12.61 |
| tls | caddy | 39.45 | 12.85 |
| tls | nginx | 6.78 | 10.48 |
| api | go | 5.15 | 8.76 |
| api | traefik | 23.34 | 10.63 |
| api | caddy | 35.63 | 11.52 |
| api | nginx | 5.83 | 8.66 |
| download | go | 304.34 | 1060.08 |
| download | traefik | 277.88 | 532.64 |
| download | caddy | 267.51 | 548.61 |
| download | nginx | 471.31 | 1146.37 |
| events | go | 54.37 | 144.44 |
| events | traefik | 193.88 | 131.22 |
| events | caddy | 235.37 | 139.22 |
| events | nginx | 70.29 | 128.63 |
