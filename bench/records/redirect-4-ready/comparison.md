# Ingress benchmark

Run 20261225T073204.106677Z at `b1e2031bffb86708e77b74694a4bef6e08fa0a3d` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 4 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 209,635 | 130,414 | 138,927 | 238,062 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0.05 | 0.13 | 0.13 | 0.03 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 7.70 | 39.58 | 23.73 | 5.10 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 7.84 | 14.89 | 13.97 | 5.15 |

## Proxy images

- GoForj: `sha256:a6489c7e0c4dbe2bddd93494ed89d62adf423154fcdfaaa2d01c3bcbff692a99`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T060158.811272Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| http | go | 4 | 209,635 | 0.02 | 0.05 |  | 7.7 | 0 | -7.4% | +24.7% | +3.9% |
| http | traefik | 4 | 130,414 | 0.03 | 0.13 |  | 39.6 | 0 | -2.4% | +2.4% | -0.8% |
| http | caddy | 4 | 138,927 | 0.02 | 0.13 |  | 23.7 | 0 | +1.7% | -1.5% | -2.8% |
| http | nginx | 4 | 238,062 | 0.02 | 0.03 |  | 5.1 | 0 | -9.8% | -17.1% | +3.8% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 1.97 | 5.87 |
| http | traefik | 10.50 | 4.40 |
| http | caddy | 9.58 | 4.39 |
| http | nginx | 1.22 | 3.92 |
