# Ingress benchmark

Run 20261225T072332.385789Z at `b1e2031bffb86708e77b74694a4bef6e08fa0a3d` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 5 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 116,008 | 49,621 | 38,308 | 114,721 |
| api | 140,855 | 56,826 | 41,303 | 138,125 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 0 | 0 | 0 | 0 |
| api | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 6.20 | 21.44 | 22.87 | 5.31 |
| api | 1.98 | 7.65 | 8.07 | 1.61 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 36.35 | 271.23 | 124.41 | 31.24 |
| api | 18.11 | 85.75 | 46.58 | 13.48 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 17.22 | 40.08 | 51.81 | 17.41 |
| api | 14.09 | 35.04 | 47.83 | 14.44 |

## Proxy images

- GoForj: `sha256:3d0b8a90be53cb95ffa372dba5a00e13eb15728a9ef7c1b5184ae10df33751b3`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T071231.656747Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| tls | go | 512 | 116,008 | 4.38 | 6.20 |  | 36.4 | 0 | +0.7% | +2.6% | +6.2% |
| tls | traefik | 512 | 49,621 | 9.72 | 21.44 |  | 271.2 | 0 | -1.1% | -2.3% | -5.7% |
| tls | caddy | 512 | 38,308 | 12.01 | 22.87 |  | 124.4 | 0 | +0.8% | -0.7% | +4.7% |
| tls | nginx | 512 | 114,721 | 4.38 | 5.31 |  | 31.2 | 0 | -0.7% | -10.3% | -0.6% |
| api | go | 128 | 140,855 | 0.87 | 1.98 |  | 18.1 | 0 | +0.3% | -1.1% | +1.5% |
| api | traefik | 128 | 56,826 | 1.97 | 7.65 |  | 85.7 | 0 | -0.2% | -0.7% | -8.3% |
| api | caddy | 128 | 41,303 | 2.64 | 8.07 |  | 46.6 | 0 | -0.1% | -1.2% | -2.1% |
| api | nginx | 128 | 138,125 | 0.92 | 1.61 |  | 13.5 | 0 | +0.9% | -0.7% | +0.3% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tls | go | 6.46 | 10.76 |
| tls | traefik | 27.19 | 12.89 |
| tls | caddy | 39.19 | 12.62 |
| tls | nginx | 6.91 | 10.50 |
| api | go | 5.38 | 8.72 |
| api | traefik | 24.08 | 10.95 |
| api | caddy | 36.01 | 11.82 |
| api | nginx | 5.85 | 8.60 |
