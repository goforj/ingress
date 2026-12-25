# Ingress benchmark

Run 20261225T071231.656747Z at `ab12beb3dad4e8bb3950b0a971b946031e9b6fd4`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 5 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 115,210 | 50,188 | 38,011 | 115,532 |
| api | 140,375 | 56,918 | 41,341 | 136,925 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 0 | 0 | 0 | 0 |
| api | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 6.05 | 21.95 | 23.03 | 5.92 |
| api | 2.00 | 7.71 | 8.17 | 1.62 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 34.21 | 287.75 | 118.84 | 31.43 |
| api | 17.84 | 93.55 | 47.58 | 13.44 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 17.37 | 39.51 | 52.22 | 17.25 |
| api | 14.15 | 34.84 | 47.93 | 14.57 |

## Proxy images

- GoForj: `sha256:7420723076982805687334301202c6f2ebea2a3d9aa0673e62b990466e4d0588`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| tls | go | 512 | 115,210 | 4.42 | 6.05 |  | 34.2 | 0 |
| tls | traefik | 512 | 50,188 | 9.58 | 21.95 |  | 287.8 | 0 |
| tls | caddy | 512 | 38,011 | 12.07 | 23.03 |  | 118.8 | 0 |
| tls | nginx | 512 | 115,532 | 4.47 | 5.92 |  | 31.4 | 0 |
| api | go | 128 | 140,375 | 0.88 | 2.00 |  | 17.8 | 0 |
| api | traefik | 128 | 56,918 | 1.96 | 7.71 |  | 93.6 | 0 |
| api | caddy | 128 | 41,341 | 2.65 | 8.17 |  | 47.6 | 0 |
| api | nginx | 128 | 136,925 | 0.90 | 1.62 |  | 13.4 | 0 |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tls | go | 6.63 | 10.74 |
| tls | traefik | 27.13 | 12.38 |
| tls | caddy | 38.76 | 13.46 |
| tls | nginx | 6.69 | 10.56 |
| api | go | 5.39 | 8.76 |
| api | traefik | 23.75 | 11.09 |
| api | caddy | 36.30 | 11.63 |
| api | nginx | 5.88 | 8.69 |
