# Ingress benchmark

Run 20261225T071020.470585Z at `b1e2031bffb86708e77b74694a4bef6e08fa0a3d` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 5 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 113,389 | 49,820 | 37,528 | 114,293 |
| api | 140,778 | 57,040 | 41,788 | 138,381 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 0 | 0 | 0 | 0 |
| api | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 6.37 | 21.88 | 23.12 | 5.60 |
| api | 1.98 | 7.69 | 7.93 | 1.41 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 34.59 | 269.45 | 126.95 | 31.20 |
| api | 17.89 | 84.86 | 46.76 | 13.26 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 17.63 | 39.88 | 52.78 | 17.47 |
| api | 14.16 | 34.85 | 47.59 | 14.40 |

## Proxy images

- GoForj: `sha256:0a1f972a677a50277baffc77129ea0b95cca7024af37aef158a032de76226773`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T070316.535296Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| tls | go | 512 | 113,389 | 4.48 | 6.37 |  | 34.6 | 0 | +5.3% | -47.3% | -4.9% |
| tls | traefik | 512 | 49,820 | 9.65 | 21.88 |  | 269.4 | 0 | -1.0% | +1.2% | -1.9% |
| tls | caddy | 512 | 37,528 | 12.36 | 23.12 |  | 127.0 | 0 | -2.3% | +1.4% | -3.2% |
| tls | nginx | 512 | 114,293 | 4.45 | 5.60 |  | 31.2 | 0 | -0.4% | -6.8% | -0.3% |
| api | go | 128 | 140,778 | 0.88 | 1.98 |  | 17.9 | 0 | +7.6% | -8.8% | -1.2% |
| api | traefik | 128 | 57,040 | 1.96 | 7.69 |  | 84.9 | 0 | -0.0% | +1.5% | -2.9% |
| api | caddy | 128 | 41,788 | 2.63 | 7.93 |  | 46.8 | 0 | +0.6% | -1.2% | -1.7% |
| api | nginx | 128 | 138,381 | 0.93 | 1.41 |  | 13.3 | 0 | +0.6% | -5.8% | -2.5% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tls | go | 6.85 | 10.78 |
| tls | traefik | 27.24 | 12.64 |
| tls | caddy | 39.36 | 13.43 |
| tls | nginx | 6.60 | 10.87 |
| api | go | 5.34 | 8.83 |
| api | traefik | 24.07 | 10.79 |
| api | caddy | 35.74 | 11.85 |
| api | nginx | 5.64 | 8.76 |
