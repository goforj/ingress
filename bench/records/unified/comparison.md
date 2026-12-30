# Ingress benchmark

Run 20261230T000933.837243Z at `4c26a142a9e734eea9223e0cb42a8b32bdb4e0f3`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 4. Timed workloads run for 7 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **default image**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 422,712 | 147,098 | 149,813 | 405,795 |
| tls | 112,104 | 50,309 | 38,327 | 116,646 |
| api | 138,047 | 57,337 | 41,999 | 136,550 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |
| tls | 0 | 0 | 0 | 0 |
| api | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0.31 | 1.85 | 1.88 | 0.23 |
| tls | 6.52 | 21.52 | 22.65 | 5.40 |
| api | 2.03 | 7.65 | 7.95 | 1.53 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 8.45 | 46.86 | 25.28 | 5.91 |
| tls | 46.67 | 311.33 | 132.36 | 31.10 |
| api | 23.96 | 98.57 | 50.05 | 13.59 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 4.71 | 13.51 | 13.20 | 4.91 |
| tls | 17.79 | 39.52 | 51.72 | 17.13 |
| api | 14.42 | 34.67 | 47.31 | 14.60 |

## Proxy images

- GoForj: `sha256:f508395bb4d8c5cd3e20523fedea81434df3bc1da3714b924cf468edfd6782c9`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261230T000212.041396Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| http | go | 64 | 422,712 | 0.14 | 0.31 |  | 8.5 | 0 | +94.6% | -65.0% | -47.3% |
| http | traefik | 64 | 147,098 | 0.34 | 1.85 |  | 46.9 | 0 | +0.6% | -0.2% | +8.3% |
| http | caddy | 64 | 149,813 | 0.32 | 1.88 |  | 25.3 | 0 | +0.1% | -0.2% | +2.9% |
| http | nginx | 64 | 405,795 | 0.16 | 0.23 |  | 5.9 | 0 | -0.1% | +6.7% | -3.5% |
| tls | go | 512 | 112,104 | 4.53 | 6.52 |  | 46.7 | 0 | +93.3% | -55.0% | -41.9% |
| tls | traefik | 512 | 50,309 | 9.59 | 21.52 |  | 311.3 | 0 | +0.4% | -0.8% | +6.6% |
| tls | caddy | 512 | 38,327 | 11.99 | 22.65 |  | 132.4 | 0 | -0.0% | -1.6% | +2.5% |
| tls | nginx | 512 | 116,646 | 4.33 | 5.40 |  | 31.1 | 0 | +1.2% | +2.0% | +0.1% |
| api | go | 128 | 138,047 | 0.89 | 2.03 |  | 24.0 | 0 | +114.9% | -59.0% | -23.4% |
| api | traefik | 128 | 57,337 | 1.94 | 7.65 |  | 98.6 | 0 | +0.0% | +1.1% | -10.6% |
| api | caddy | 128 | 41,999 | 2.61 | 7.95 |  | 50.1 | 0 | +0.8% | -1.1% | +0.2% |
| api | nginx | 128 | 136,550 | 0.91 | 1.53 |  | 13.6 | 0 | -0.3% | -2.6% | -0.4% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 0.89 | 3.82 |
| http | traefik | 9.45 | 4.09 |
| http | caddy | 8.98 | 4.24 |
| http | nginx | 1.18 | 3.73 |
| tls | go | 6.80 | 10.94 |
| tls | traefik | 27.07 | 12.65 |
| tls | caddy | 39.00 | 13.14 |
| tls | nginx | 6.65 | 10.46 |
| api | go | 5.49 | 8.94 |
| api | traefik | 23.98 | 10.69 |
| api | caddy | 36.14 | 11.38 |
| api | nginx | 5.89 | 8.70 |
