# Ingress benchmark

Run 20261225T043533.637631Z at `4809a39142f063ace0b3aa52e808d76f06d5d811` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 6 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 114,752 | 50,528 | 38,353 | 114,365 |
| api | 139,664 | 57,887 | 41,584 | 138,934 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 0 | 0 | 0 | 0 |
| api | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 6.18 | 21.96 | 22.70 | 5.60 |
| api | 2.00 | 7.62 | 8.15 | 1.59 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 32.99 | 290.06 | 130.47 | 30.80 |
| api | 18.32 | 94.37 | 49.15 | 13.28 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 17.42 | 39.32 | 51.74 | 17.44 |
| api | 14.25 | 34.39 | 47.47 | 14.36 |

## Proxy images

- GoForj: `sha256:6023d9b2eeab6c82fe02eb8d61156c24e5542d32496cf2ded31b0cbc687f2cde`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T043306.276918Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| tls | go | 512 | 114,752 | 4.43 | 6.18 |  | 33.0 | 0 | +1.6% | -2.0% | -19.2% |
| tls | traefik | 512 | 50,528 | 9.55 | 21.96 |  | 290.1 | 0 | -0.0% | +2.6% | -1.1% |
| tls | caddy | 512 | 38,353 | 12.01 | 22.70 |  | 130.5 | 0 | +0.6% | -0.8% | +7.7% |
| tls | nginx | 512 | 114,365 | 4.46 | 5.60 |  | 30.8 | 0 | -0.3% | +2.2% | -1.6% |
| api | go | 128 | 139,664 | 0.88 | 2.00 |  | 18.3 | 0 | -1.8% | +2.0% | +4.1% |
| api | traefik | 128 | 57,887 | 1.94 | 7.62 |  | 94.4 | 0 | +0.4% | -0.1% | -7.1% |
| api | caddy | 128 | 41,584 | 2.61 | 8.15 |  | 49.2 | 0 | +0.1% | +1.3% | +2.9% |
| api | nginx | 128 | 138,934 | 0.88 | 1.59 |  | 13.3 | 0 | +1.4% | +1.8% | -1.0% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tls | go | 6.72 | 10.70 |
| tls | traefik | 27.20 | 12.12 |
| tls | caddy | 38.80 | 12.93 |
| tls | nginx | 6.70 | 10.74 |
| api | go | 5.31 | 8.94 |
| api | traefik | 23.51 | 10.89 |
| api | caddy | 35.88 | 11.59 |
| api | nginx | 5.89 | 8.46 |
