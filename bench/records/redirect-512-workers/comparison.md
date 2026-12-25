# Ingress benchmark

Run 20261225T065626.752759Z at `b1e2031bffb86708e77b74694a4bef6e08fa0a3d`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 4. Timed workloads run for 8 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 458,299 | 132,642 | 151,251 | 402,503 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 1.68 | 10.04 | 6.62 | 1.72 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 12.74 | 65.27 | 38.71 | 9.45 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 4.36 | 14.98 | 13.11 | 4.96 |

## Proxy images

- GoForj: `sha256:c09793e5873e8d3fef44ccd07c01c400695d588b4519d3b107e82ee879ff2974`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T061553.704874Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| http | go | 512 | 458,299 | 1.11 | 1.68 |  | 12.7 | 0 | +17.1% | -8.6% | -25.0% |
| http | traefik | 512 | 132,642 | 3.35 | 10.04 |  | 65.3 | 0 | +0.0% | -0.7% | -1.4% |
| http | caddy | 512 | 151,251 | 3.20 | 6.62 |  | 38.7 | 0 | +0.1% | -0.7% | -2.6% |
| http | nginx | 512 | 402,503 | 1.25 | 1.72 |  | 9.4 | 0 | -0.0% | -1.3% | -1.4% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 0.80 | 3.54 |
| http | traefik | 10.71 | 4.28 |
| http | caddy | 8.93 | 4.13 |
| http | nginx | 1.20 | 3.76 |
