# Ingress benchmark

Run 20261225T193114.016007Z at `22fb5203a633a1e00021420bfe44403616680dcd`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 4. Timed workloads run for 7 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **standard**.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 54,992 | 47,899 | 36,746 | 106,098 |
| api | 61,134 | 54,797 | 39,792 | 124,561 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 0 | 0 | 0 | 0 |
| api | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 15.68 | 22.47 | 23.82 | 6.39 |
| api | 5.11 | 7.81 | 8.46 | 1.76 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 77.44 | 289.66 | 126.54 | 31.49 |
| api | 31.18 | 110.57 | 50.14 | 13.60 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 36.17 | 41.44 | 54.05 | 18.84 |
| api | 32.52 | 36.31 | 49.86 | 16.01 |

## Proxy images

- GoForj: `sha256:4162dd4c382ff4e440f34ab9581061f232468c3b1aa0c7471138b4a0692402ee`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| tls | go | 512 | 54,992 | 8.76 | 15.68 |  | 77.4 | 0 |
| tls | traefik | 512 | 47,899 | 10.08 | 22.47 |  | 289.7 | 0 |
| tls | caddy | 512 | 36,746 | 12.62 | 23.82 |  | 126.5 | 0 |
| tls | nginx | 512 | 106,098 | 4.80 | 6.39 |  | 31.5 | 0 |
| api | go | 128 | 61,134 | 1.90 | 5.11 |  | 31.2 | 0 |
| api | traefik | 128 | 54,797 | 2.04 | 7.81 |  | 110.6 | 0 |
| api | caddy | 128 | 39,792 | 2.77 | 8.46 |  | 50.1 | 0 |
| api | nginx | 128 | 124,561 | 1.00 | 1.76 |  | 13.6 | 0 |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tls | go | 22.91 | 13.23 |
| tls | traefik | 27.64 | 13.71 |
| tls | caddy | 40.05 | 14.23 |
| tls | nginx | 6.87 | 12.02 |
| api | go | 20.37 | 12.21 |
| api | traefik | 24.49 | 11.97 |
| api | caddy | 36.36 | 13.17 |
| api | nginx | 6.00 | 10.04 |
