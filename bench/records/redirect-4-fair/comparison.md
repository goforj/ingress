# Ingress benchmark

Run 20261225T073416.611354Z at `b1e2031bffb86708e77b74694a4bef6e08fa0a3d` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 4 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 217,119 | 132,544 | 138,210 | 260,902 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0.03 | 0.12 | 0.13 | 0.04 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 7.71 | 39.02 | 21.77 | 6.10 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 9.10 | 14.74 | 14.06 | 5.65 |

## Proxy images

- GoForj: `sha256:49f2585d7d4d5c826e556f2b9eacfc454a0c223c58a2f69e53719e63b98af72a`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T060158.811272Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| http | go | 4 | 217,119 | 0.02 | 0.03 |  | 7.7 | 0 | -4.1% | -10.4% | +4.0% |
| http | traefik | 4 | 132,544 | 0.03 | 0.12 |  | 39.0 | 0 | -0.9% | -1.2% | -2.2% |
| http | caddy | 4 | 138,210 | 0.02 | 0.13 |  | 21.8 | 0 | +1.2% | -1.1% | -10.8% |
| http | nginx | 4 | 260,902 | 0.01 | 0.04 |  | 6.1 | 0 | -1.2% | +4.3% | +24.3% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 2.40 | 6.70 |
| http | traefik | 10.36 | 4.38 |
| http | caddy | 9.53 | 4.53 |
| http | nginx | 1.43 | 4.22 |
