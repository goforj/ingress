# Ingress benchmark

Run 20261225T075025.650785Z at `b1e2031bffb86708e77b74694a4bef6e08fa0a3d` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 5 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 116,469 | 50,169 | 37,914 | 116,394 |
| api | 141,527 | 57,397 | 42,085 | 137,685 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 0 | 0 | 0 | 0 |
| api | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 6.12 | 21.40 | 23.16 | 5.33 |
| api | 2.00 | 7.69 | 7.91 | 1.47 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 34.50 | 283.23 | 126.45 | 30.80 |
| api | 19.74 | 93.72 | 47.42 | 12.99 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 17.13 | 39.48 | 52.17 | 17.14 |
| api | 14.05 | 34.57 | 47.23 | 14.49 |

## Proxy images

- GoForj: `sha256:f52692abdb27dabe78ed88c94bf7f4e7255ee3981e6a94474c572852d25fcfaa`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T071231.656747Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| tls | go | 512 | 116,469 | 4.36 | 6.12 |  | 34.5 | 0 | +1.1% | +1.2% | +0.8% |
| tls | traefik | 512 | 50,169 | 9.59 | 21.40 |  | 283.2 | 0 | -0.0% | -2.5% | -1.6% |
| tls | caddy | 512 | 37,914 | 12.13 | 23.16 |  | 126.5 | 0 | -0.3% | +0.6% | +6.4% |
| tls | nginx | 512 | 116,394 | 4.43 | 5.33 |  | 30.8 | 0 | +0.7% | -10.0% | -2.0% |
| api | go | 128 | 141,527 | 0.87 | 2.00 |  | 19.7 | 0 | +0.8% | -0.1% | +10.6% |
| api | traefik | 128 | 57,397 | 1.94 | 7.69 |  | 93.7 | 0 | +0.8% | -0.2% | +0.2% |
| api | caddy | 128 | 42,085 | 2.61 | 7.91 |  | 47.4 | 0 | +1.8% | -3.1% | -0.3% |
| api | nginx | 128 | 137,685 | 0.90 | 1.47 |  | 13.0 | 0 | +0.6% | -9.0% | -3.3% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tls | go | 6.53 | 10.61 |
| tls | traefik | 26.58 | 12.90 |
| tls | caddy | 38.79 | 13.38 |
| tls | nginx | 7.14 | 10.00 |
| api | go | 5.31 | 8.74 |
| api | traefik | 24.03 | 10.54 |
| api | caddy | 35.45 | 11.77 |
| api | nginx | 5.81 | 8.68 |
