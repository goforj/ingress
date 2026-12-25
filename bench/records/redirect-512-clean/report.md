# Ingress benchmark

Run 20261225T061553.704874Z at `ab12beb3dad4e8bb3950b0a971b946031e9b6fd4`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 4. Timed workloads run for 8 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 391,319 | 132,596 | 151,167 | 402,533 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 1.84 | 10.11 | 6.66 | 1.75 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 17.00 | 66.20 | 39.75 | 9.59 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 5.10 | 14.98 | 13.12 | 4.96 |

## Proxy images

- GoForj: `sha256:7420723076982805687334301202c6f2ebea2a3d9aa0673e62b990466e4d0588`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| http | go | 512 | 391,319 | 1.30 | 1.84 |  | 17.0 | 0 |
| http | traefik | 512 | 132,596 | 3.34 | 10.11 |  | 66.2 | 0 |
| http | caddy | 512 | 151,167 | 3.20 | 6.66 |  | 39.8 | 0 |
| http | nginx | 512 | 402,533 | 1.22 | 1.75 |  | 9.6 | 0 |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 1.58 | 3.53 |
| http | traefik | 10.57 | 4.40 |
| http | caddy | 8.91 | 4.21 |
| http | nginx | 1.25 | 3.72 |
