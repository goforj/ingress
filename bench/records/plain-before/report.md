# Ingress benchmark

Run 20261225T044434.450199Z at `c5bfea7731b878abf9f998e8c06b8b300c8f89d1`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 6 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 371,673 | 147,332 | 149,450 | 410,354 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0.45 | 1.84 | 1.88 | 0.23 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 12.22 | 44.08 | 24.07 | 5.90 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 5.38 | 13.48 | 13.24 | 4.86 |

## Proxy images

- GoForj: `sha256:6023d9b2eeab6c82fe02eb8d61156c24e5542d32496cf2ded31b0cbc687f2cde`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| http | go | 64 | 371,673 | 0.15 | 0.45 |  | 12.2 | 0 |
| http | traefik | 64 | 147,332 | 0.34 | 1.84 |  | 44.1 | 0 |
| http | caddy | 64 | 149,450 | 0.32 | 1.88 |  | 24.1 | 0 |
| http | nginx | 64 | 410,354 | 0.17 | 0.23 |  | 5.9 | 0 |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 1.53 | 3.85 |
| http | traefik | 9.46 | 4.02 |
| http | caddy | 9.09 | 4.16 |
| http | nginx | 1.17 | 3.69 |
