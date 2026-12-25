# Ingress benchmark

Run 20261225T050042.639597Z at `5c3a296713a09bf88ae628800682efcf79912366`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 5 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 112,662 | 50,366 | 37,804 | 115,935 |
| api | 140,944 | 57,931 | 42,001 | 138,124 |
| download | 2,500 | 2,469 | 2,460 | 1,171 |
| events | 314 | 312 | 314 | 311 |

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
| tls | 6.67 | 21.62 | 23.47 | 5.36 |
| api | 2.00 | 7.51 | 7.96 | 1.48 |
| download | 13.50 | 12.31 | 12.46 | 33.78 |
| events | 103.40 | 104.87 | 105.63 | 103.90 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 34.73 | 289.61 | 116.13 | 31.26 |
| api | 17.91 | 125.00 | 52.69 | 13.09 |
| download | 24.58 | 50.05 | 34.43 | 18.94 |
| events | 11.46 | 38.89 | 24.09 | 8.96 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 17.70 | 39.52 | 52.41 | 17.21 |
| api | 14.11 | 34.31 | 47.22 | 14.45 |
| download | 797.01 | 808.55 | 811.27 | 1,706.17 |
| events | 201.23 | 329.58 | 380.84 | 216.40 |

## Proxy images

- GoForj: `sha256:f77583bcb40e8ca7fbc9009b3c22f841ec713d2fd210daf374b2f75fd2ebb787`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| tls | go | 512 | 112,662 | 4.47 | 6.67 |  | 34.7 | 0 |
| tls | traefik | 512 | 50,366 | 9.58 | 21.62 |  | 289.6 | 0 |
| tls | caddy | 512 | 37,804 | 12.17 | 23.47 |  | 116.1 | 0 |
| tls | nginx | 512 | 115,935 | 4.44 | 5.36 |  | 31.3 | 0 |
| api | go | 128 | 140,944 | 0.87 | 2.00 |  | 17.9 | 0 |
| api | traefik | 128 | 57,931 | 1.94 | 7.51 |  | 125.0 | 0 |
| api | caddy | 128 | 42,001 | 2.59 | 7.96 |  | 52.7 | 0 |
| api | nginx | 128 | 138,124 | 0.93 | 1.48 |  | 13.1 | 0 |
| download | go | 16 | 2,500 | 6.18 | 13.50 |  | 24.6 | 0 |
| download | traefik | 16 | 2,469 | 6.36 | 12.31 |  | 50.1 | 0 |
| download | caddy | 16 | 2,460 | 6.37 | 12.46 |  | 34.4 | 0 |
| download | nginx | 16 | 1,171 | 14.46 | 33.78 |  | 18.9 | 0 |
| events | go | 32 | 314 | 101.66 | 103.40 | 2.60 | 11.5 | 0 |
| events | traefik | 32 | 312 | 101.84 | 104.87 | 3.82 | 38.9 | 0 |
| events | caddy | 32 | 314 | 101.83 | 105.63 | 4.62 | 24.1 | 0 |
| events | nginx | 32 | 311 | 102.09 | 103.90 | 3.04 | 9.0 | 0 |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tls | go | 6.78 | 10.92 |
| tls | traefik | 27.13 | 12.39 |
| tls | caddy | 39.45 | 12.96 |
| tls | nginx | 6.67 | 10.54 |
| api | go | 5.42 | 8.69 |
| api | traefik | 23.54 | 10.77 |
| api | caddy | 35.57 | 11.66 |
| api | nginx | 5.83 | 8.62 |
| download | go | 256.06 | 540.95 |
| download | traefik | 274.27 | 534.28 |
| download | caddy | 277.09 | 534.18 |
| download | nginx | 514.98 | 1191.19 |
| events | go | 58.36 | 142.88 |
| events | traefik | 194.31 | 135.27 |
| events | caddy | 252.37 | 128.47 |
| events | nginx | 54.76 | 161.65 |
