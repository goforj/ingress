# Ingress benchmark

Run 20261225T195019.689942Z at `8902623e7de0d629e477063d4a2e1818574cb4f6`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 4. Timed workloads run for 7 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **standard**.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 55,734 | 47,894 | 36,945 | 105,646 |
| api | 61,031 | 54,532 | 39,908 | 123,853 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 0 | 0 | 0 | 0 |
| api | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 15.49 | 22.29 | 23.54 | 6.98 |
| api | 5.21 | 7.79 | 8.38 | 1.95 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 86.57 | 302.34 | 127.75 | 32.15 |
| api | 33.92 | 110.94 | 49.66 | 13.65 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 35.63 | 41.47 | 53.72 | 18.88 |
| api | 32.43 | 36.52 | 49.75 | 16.10 |

## Proxy images

- GoForj: `sha256:9cd7b64b1b7abf857c6efb0355aabc05750f4b799aaf01235ac9ae6ea75c5fd8`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T193114.016007Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| tls | go | 512 | 55,734 | 8.61 | 15.49 |  | 86.6 | 0 | +1.4% | -1.2% | +11.8% |
| tls | traefik | 512 | 47,894 | 10.10 | 22.29 |  | 302.3 | 0 | -0.0% | -0.8% | +4.4% |
| tls | caddy | 512 | 36,945 | 12.60 | 23.54 |  | 127.8 | 0 | +0.5% | -1.2% | +1.0% |
| tls | nginx | 512 | 105,646 | 4.71 | 6.98 |  | 32.1 | 0 | -0.4% | +9.1% | +2.1% |
| api | go | 128 | 61,031 | 1.89 | 5.21 |  | 33.9 | 0 | -0.2% | +1.9% | +8.8% |
| api | traefik | 128 | 54,532 | 2.06 | 7.79 |  | 110.9 | 0 | -0.5% | -0.2% | +0.3% |
| api | caddy | 128 | 39,908 | 2.76 | 8.38 |  | 49.7 | 0 | +0.3% | -0.9% | -1.0% |
| api | nginx | 128 | 123,853 | 1.01 | 1.95 |  | 13.6 | 0 | -0.6% | +11.1% | +0.3% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tls | go | 22.49 | 13.32 |
| tls | traefik | 27.58 | 13.86 |
| tls | caddy | 39.29 | 14.32 |
| tls | nginx | 7.03 | 11.85 |
| api | go | 20.29 | 12.10 |
| api | traefik | 24.40 | 12.18 |
| api | caddy | 37.14 | 12.89 |
| api | nginx | 6.16 | 9.93 |
