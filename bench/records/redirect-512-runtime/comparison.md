# Ingress benchmark

Run 20261225T072638.888652Z at `b1e2031bffb86708e77b74694a4bef6e08fa0a3d` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 4. Timed workloads run for 8 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 459,494 | 133,071 | 151,619 | 401,664 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 1.71 | 10.07 | 6.61 | 1.70 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 13.00 | 65.68 | 38.84 | 9.83 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 4.34 | 14.93 | 13.09 | 4.97 |

## Proxy images

- GoForj: `sha256:3d0b8a90be53cb95ffa372dba5a00e13eb15728a9ef7c1b5184ae10df33751b3`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T061553.704874Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| http | go | 512 | 459,494 | 1.10 | 1.71 |  | 13.0 | 0 | +17.4% | -6.8% | -23.6% |
| http | traefik | 512 | 133,071 | 3.33 | 10.07 |  | 65.7 | 0 | +0.4% | -0.4% | -0.8% |
| http | caddy | 512 | 151,619 | 3.19 | 6.61 |  | 38.8 | 0 | +0.3% | -0.8% | -2.3% |
| http | nginx | 512 | 401,664 | 1.27 | 1.70 |  | 9.8 | 0 | -0.2% | -2.5% | +2.5% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 0.79 | 3.57 |
| http | traefik | 10.59 | 4.35 |
| http | caddy | 8.90 | 4.19 |
| http | nginx | 1.25 | 3.73 |
