# Ingress benchmark

Run 20261225T042235.075245Z at `6299c230cf477bb4985e7ee61685f4d18aca14ff`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 5 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| api | 137,469 | 57,734 | 41,611 | 136,857 |
| tls | 111,528 | 50,219 | 38,511 | 117,057 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| api | 0 | 0 | 0 | 0 |
| tls | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| api | 2.05 | 7.60 | 8.01 | 1.82 |
| tls | 6.46 | 21.53 | 22.67 | 5.43 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| api | 18.32 | 106.05 | 46.48 | 13.27 |
| tls | 38.97 | 289.80 | 124.87 | 30.64 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| api | 14.50 | 34.42 | 47.48 | 14.58 |
| tls | 17.94 | 39.48 | 51.51 | 17.03 |

## Proxy images

- GoForj: `sha256:d5dcb0b20ef3237f661d9add3dcd1a6ee126f0e5352d0cc4fec2b0a3893c0ee8`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| api | go | 128 | 137,469 | 0.90 | 2.05 |  | 18.3 | 0 |
| api | traefik | 128 | 57,734 | 1.94 | 7.60 |  | 106.1 | 0 |
| api | caddy | 128 | 41,611 | 2.62 | 8.01 |  | 46.5 | 0 |
| api | nginx | 128 | 136,857 | 0.93 | 1.82 |  | 13.3 | 0 |
| tls | go | 512 | 111,528 | 4.55 | 6.46 |  | 39.0 | 0 |
| tls | traefik | 512 | 50,219 | 9.57 | 21.53 |  | 289.8 | 0 |
| tls | caddy | 512 | 38,511 | 11.92 | 22.67 |  | 124.9 | 0 |
| tls | nginx | 512 | 117,057 | 4.50 | 5.43 |  | 30.6 | 0 |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| api | go | 5.68 | 8.81 |
| api | traefik | 23.40 | 11.02 |
| api | caddy | 36.05 | 11.43 |
| api | nginx | 5.74 | 8.84 |
| tls | go | 6.99 | 10.95 |
| tls | traefik | 26.77 | 12.71 |
| tls | caddy | 38.69 | 12.82 |
| tls | nginx | 6.84 | 10.19 |
