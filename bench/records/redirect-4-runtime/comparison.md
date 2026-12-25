# Ingress benchmark

Run 20261225T072540.936292Z at `b1e2031bffb86708e77b74694a4bef6e08fa0a3d` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 4 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 215,449 | 133,005 | 139,101 | 266,566 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0.04 | 0.13 | 0.13 | 0.03 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 7.94 | 39.70 | 24.09 | 5.14 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 7.72 | 14.68 | 13.94 | 5.53 |

## Proxy images

- GoForj: `sha256:3d0b8a90be53cb95ffa372dba5a00e13eb15728a9ef7c1b5184ae10df33751b3`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T060158.811272Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| http | go | 4 | 215,449 | 0.02 | 0.04 |  | 7.9 | 0 | -4.8% | +6.5% | +7.1% |
| http | traefik | 4 | 133,005 | 0.03 | 0.13 |  | 39.7 | 0 | -0.5% | +1.2% | -0.5% |
| http | caddy | 4 | 139,101 | 0.02 | 0.13 |  | 24.1 | 0 | +1.8% | -1.5% | -1.3% |
| http | nginx | 4 | 266,566 | 0.01 | 0.03 |  | 5.1 | 0 | +0.9% | -11.4% | +4.6% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 1.85 | 5.87 |
| http | traefik | 10.16 | 4.52 |
| http | caddy | 9.75 | 4.19 |
| http | nginx | 1.34 | 4.19 |
