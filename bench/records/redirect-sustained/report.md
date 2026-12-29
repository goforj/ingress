# Ingress benchmark

Run 20261225T040225.173536Z at `27cd06928d8e8ac87eba856adbdf7f88a0c53239` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 20 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 371,339 | 147,314 | 150,471 | 412,309 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0.45 | 1.85 | 1.87 | 0.20 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 13.08 | 43.95 | 24.36 | 6.12 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 5.38 | 13.51 | 13.15 | 4.84 |

## Proxy images

- GoForj: `sha256:d5dcb0b20ef3237f661d9add3dcd1a6ee126f0e5352d0cc4fec2b0a3893c0ee8`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| http | go | 64 | 371,339 | 0.15 | 0.45 |  | 13.1 | 0 |
| http | traefik | 64 | 147,314 | 0.34 | 1.85 |  | 43.9 | 0 |
| http | caddy | 64 | 150,471 | 0.32 | 1.87 |  | 24.4 | 0 |
| http | nginx | 64 | 412,309 | 0.15 | 0.20 |  | 6.1 | 0 |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 1.54 | 3.84 |
| http | traefik | 9.35 | 4.16 |
| http | caddy | 9.11 | 4.04 |
| http | nginx | 1.17 | 3.67 |
