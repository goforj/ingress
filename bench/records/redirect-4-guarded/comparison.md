# Ingress benchmark

Run 20261225T054504.505638Z at `3ccc1ce1734619fbb858dc4562ef5ab2f7deffc1` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 4 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 226,914 | 131,792 | 138,825 | 256,665 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0.04 | 0.13 | 0.13 | 0.04 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 7.69 | 39.40 | 22.97 | 5.12 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 7.13 | 14.81 | 13.98 | 5.75 |

## Proxy images

- GoForj: `sha256:178c435bba85bcfb9a17c030b75c34785e458d4c75094e480599e23d2e0b3b44`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T054103.422808Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| http | go | 4 | 226,914 | 0.01 | 0.04 |  | 7.7 | 0 | -2.7% | +14.3% | +35.7% |
| http | traefik | 4 | 131,792 | 0.03 | 0.13 |  | 39.4 | 0 | -0.5% | -1.2% | -5.6% |
| http | caddy | 4 | 138,825 | 0.02 | 0.13 |  | 23.0 | 0 | +0.9% | +0.0% | +1.2% |
| http | nginx | 4 | 256,665 | 0.01 | 0.04 |  | 5.1 | 0 | -7.2% | +55.1% | -0.5% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 2.34 | 4.79 |
| http | traefik | 10.42 | 4.39 |
| http | caddy | 9.65 | 4.33 |
| http | nginx | 1.41 | 4.34 |
