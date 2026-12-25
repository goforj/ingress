# Ingress benchmark

Run 20261225T062802.245507Z at `ab12beb3dad4e8bb3950b0a971b946031e9b6fd4` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 4. Timed workloads run for 8 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 451,306 | 148,445 | 150,330 | 410,667 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0.28 | 1.83 | 1.87 | 0.21 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 8.88 | 42.99 | 24.62 | 5.89 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 4.42 | 13.43 | 13.16 | 4.85 |

## Proxy images

- GoForj: `sha256:55819f1ec86f4d355584c23cfd9160754824d8ba2a74659fdb0cfea42df7980d`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T061854.948524Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| http | go | 64 | 451,306 | 0.13 | 0.28 |  | 8.9 | 0 | +17.3% | +6.4% | +2.3% |
| http | traefik | 64 | 148,445 | 0.34 | 1.83 |  | 43.0 | 0 | +1.0% | -1.6% | -8.5% |
| http | caddy | 64 | 150,330 | 0.32 | 1.87 |  | 24.6 | 0 | +0.2% | -0.2% | -0.6% |
| http | nginx | 64 | 410,667 | 0.15 | 0.21 |  | 5.9 | 0 | -0.4% | +2.2% | -4.9% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 0.80 | 3.65 |
| http | traefik | 9.40 | 4.01 |
| http | caddy | 9.01 | 4.13 |
| http | nginx | 1.16 | 3.69 |
