# Ingress benchmark

Run 20261225T035710.626441Z at `27cd06928d8e8ac87eba856adbdf7f88a0c53239`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 5 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| api | 130,791 | 57,696 | 41,940 | 137,910 |
| tls | 113,299 | 49,987 | 37,716 | 115,080 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| api | 0 | 0 | 0 | 0 |
| tls | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| api | 2.16 | 7.65 | 8.08 | 1.43 |
| tls | 6.30 | 21.76 | 23.30 | 5.51 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| api | 20.12 | 112.49 | 47.08 | 13.38 |
| tls | 38.50 | 270.37 | 122.93 | 31.17 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| api | 15.18 | 34.33 | 47.17 | 14.45 |
| tls | 17.64 | 39.67 | 52.55 | 17.34 |

## Proxy images

- GoForj: `sha256:5290b78de02d86c1d7cc603a9a2a00e7c21d1953706a8bcc66259ce114f4dc2f`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| api | go | 128 | 130,791 | 0.94 | 2.16 |  | 20.1 | 0 |
| api | traefik | 128 | 57,696 | 1.93 | 7.65 |  | 112.5 | 0 |
| api | caddy | 128 | 41,940 | 2.59 | 8.08 |  | 47.1 | 0 |
| api | nginx | 128 | 137,910 | 0.93 | 1.43 |  | 13.4 | 0 |
| tls | go | 512 | 113,299 | 4.48 | 6.30 |  | 38.5 | 0 |
| tls | traefik | 512 | 49,987 | 9.62 | 21.76 |  | 270.4 | 0 |
| tls | caddy | 512 | 37,716 | 12.31 | 23.30 |  | 122.9 | 0 |
| tls | nginx | 512 | 115,080 | 4.37 | 5.51 |  | 31.2 | 0 |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| api | go | 5.69 | 9.50 |
| api | traefik | 23.65 | 10.69 |
| api | caddy | 35.57 | 11.60 |
| api | nginx | 5.54 | 8.91 |
| tls | go | 6.89 | 10.75 |
| tls | traefik | 27.38 | 12.29 |
| tls | caddy | 38.90 | 13.66 |
| tls | nginx | 6.71 | 10.63 |
