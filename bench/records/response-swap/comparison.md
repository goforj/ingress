# Ingress benchmark

Run 20261225T051413.379039Z at `5c3a296713a09bf88ae628800682efcf79912366` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 5 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 114,095 | 50,002 | 38,311 | 116,766 |
| api | 140,007 | 58,373 | 42,169 | 135,065 |
| download | 2,513 | 2,461 | 2,464 | 1,256 |
| events | 314 | 313 | 312 | 311 |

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
| tls | 6.44 | 21.61 | 22.88 | 5.22 |
| api | 2.01 | 7.44 | 7.87 | 1.69 |
| download | 13.47 | 12.56 | 12.59 | 28.89 |
| events | 103.41 | 104.31 | 107.19 | 103.84 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 36.59 | 273.39 | 128.44 | 31.14 |
| api | 17.15 | 108.16 | 47.26 | 13.27 |
| download | 24.36 | 51.30 | 35.12 | 18.07 |
| events | 10.98 | 38.25 | 24.20 | 8.71 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 17.54 | 39.85 | 51.88 | 17.11 |
| api | 14.20 | 33.95 | 47.12 | 14.75 |
| download | 794.75 | 810.64 | 809.04 | 1,585.91 |
| events | 200.94 | 302.40 | 390.25 | 196.76 |

## Proxy images

- GoForj: `sha256:47d86a57e125938070008a3ba144fa175874c6491b4fdd0f06161e42266e6169`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T050042.639597Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| tls | go | 512 | 114,095 | 4.44 | 6.44 |  | 36.6 | 0 | +1.3% | -3.5% | +5.4% |
| tls | traefik | 512 | 50,002 | 9.67 | 21.61 |  | 273.4 | 0 | -0.7% | -0.0% | -5.6% |
| tls | caddy | 512 | 38,311 | 12.02 | 22.88 |  | 128.4 | 0 | +1.3% | -2.5% | +10.6% |
| tls | nginx | 512 | 116,766 | 4.36 | 5.22 |  | 31.1 | 0 | +0.7% | -2.7% | -0.4% |
| api | go | 128 | 140,007 | 0.88 | 2.01 |  | 17.2 | 0 | -0.7% | +0.6% | -4.2% |
| api | traefik | 128 | 58,373 | 1.93 | 7.44 |  | 108.2 | 0 | +0.8% | -1.0% | -13.5% |
| api | caddy | 128 | 42,169 | 2.59 | 7.87 |  | 47.3 | 0 | +0.4% | -1.2% | -10.3% |
| api | nginx | 128 | 135,065 | 0.93 | 1.69 |  | 13.3 | 0 | -2.2% | +14.4% | +1.3% |
| download | go | 16 | 2,513 | 6.13 | 13.47 |  | 24.4 | 0 | +0.5% | -0.2% | -0.9% |
| download | traefik | 16 | 2,461 | 6.36 | 12.56 |  | 51.3 | 0 | -0.3% | +2.1% | +2.5% |
| download | caddy | 16 | 2,464 | 6.34 | 12.59 |  | 35.1 | 0 | +0.1% | +1.0% | +2.0% |
| download | nginx | 16 | 1,256 | 12.22 | 28.89 |  | 18.1 | 0 | +7.2% | -14.5% | -4.6% |
| events | go | 32 | 314 | 101.64 | 103.41 | 2.51 | 11.0 | 0 | +0.0% | +0.0% | -4.2% |
| events | traefik | 32 | 313 | 101.97 | 104.31 | 3.65 | 38.3 | 0 | +0.5% | -0.5% | -1.6% |
| events | caddy | 32 | 312 | 101.75 | 107.19 | 6.88 | 24.2 | 0 | -0.4% | +1.5% | +0.5% |
| events | nginx | 32 | 311 | 102.09 | 103.84 | 2.87 | 8.7 | 0 | +0.2% | -0.1% | -2.7% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tls | go | 6.70 | 10.83 |
| tls | traefik | 26.93 | 12.92 |
| tls | caddy | 39.18 | 12.70 |
| tls | nginx | 6.92 | 10.19 |
| api | go | 5.29 | 8.92 |
| api | traefik | 23.38 | 10.57 |
| api | caddy | 35.21 | 11.91 |
| api | nginx | 5.70 | 9.05 |
| download | go | 253.20 | 541.55 |
| download | traefik | 270.38 | 540.26 |
| download | caddy | 269.25 | 539.79 |
| download | nginx | 462.55 | 1123.37 |
| events | go | 58.45 | 142.49 |
| events | traefik | 169.00 | 133.40 |
| events | caddy | 232.25 | 157.99 |
| events | nginx | 67.94 | 128.82 |
