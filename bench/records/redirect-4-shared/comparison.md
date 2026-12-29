# Ingress benchmark

Run 20261225T065312.898790Z at `ab12beb3dad4e8bb3950b0a971b946031e9b6fd4` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 4 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 287,614 | 134,021 | 138,516 | 266,705 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0.03 | 0.12 | 0.13 | 0.03 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 7.70 | 40.44 | 24.89 | 5.12 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 5.50 | 14.61 | 14.03 | 5.55 |

## Proxy images

- GoForj: `sha256:c09793e5873e8d3fef44ccd07c01c400695d588b4519d3b107e82ee879ff2974`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T060158.811272Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| http | go | 4 | 287,614 | 0.01 | 0.03 |  | 7.7 | 0 | +27.1% | -24.7% | +3.8% |
| http | traefik | 4 | 134,021 | 0.02 | 0.12 |  | 40.4 | 0 | +0.3% | -1.6% | +1.4% |
| http | caddy | 4 | 138,516 | 0.02 | 0.13 |  | 24.9 | 0 | +1.4% | -1.5% | +2.0% |
| http | nginx | 4 | 266,705 | 0.01 | 0.03 |  | 5.1 | 0 | +1.0% | -12.9% | +4.2% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 0.93 | 4.57 |
| http | traefik | 10.29 | 4.32 |
| http | caddy | 9.35 | 4.68 |
| http | nginx | 1.26 | 4.29 |
