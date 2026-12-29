# Ingress benchmark

Run 20261225T053726.582704Z at `3ccc1ce1734619fbb858dc4562ef5ab2f7deffc1`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 6 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 375,075 | 147,201 | 150,029 | 411,202 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0.44 | 1.85 | 1.87 | 0.21 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 8.42 | 41.82 | 24.43 | 5.79 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 5.32 | 13.49 | 13.18 | 4.85 |

## Proxy images

- GoForj: `sha256:47d86a57e125938070008a3ba144fa175874c6491b4fdd0f06161e42266e6169`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| http | go | 64 | 375,075 | 0.15 | 0.44 |  | 8.4 | 0 |
| http | traefik | 64 | 147,201 | 0.34 | 1.85 |  | 41.8 | 0 |
| http | caddy | 64 | 150,029 | 0.32 | 1.87 |  | 24.4 | 0 |
| http | nginx | 64 | 411,202 | 0.16 | 0.21 |  | 5.8 | 0 |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 1.49 | 3.82 |
| http | traefik | 9.49 | 4.00 |
| http | caddy | 9.07 | 4.11 |
| http | nginx | 1.15 | 3.70 |
