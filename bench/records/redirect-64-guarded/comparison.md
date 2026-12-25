# Ingress benchmark

Run 20261225T054606.705940Z at `3ccc1ce1734619fbb858dc4562ef5ab2f7deffc1` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 6 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 392,749 | 147,305 | 149,682 | 411,074 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0.27 | 1.85 | 1.89 | 0.23 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 8.78 | 42.70 | 24.25 | 5.90 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 5.07 | 13.49 | 13.22 | 4.84 |

## Proxy images

- GoForj: `sha256:178c435bba85bcfb9a17c030b75c34785e458d4c75094e480599e23d2e0b3b44`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T053726.582704Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| http | go | 64 | 392,749 | 0.14 | 0.27 |  | 8.8 | 0 | +4.7% | -39.5% | +4.3% |
| http | traefik | 64 | 147,305 | 0.34 | 1.85 |  | 42.7 | 0 | +0.1% | +0.4% | +2.1% |
| http | caddy | 64 | 149,682 | 0.32 | 1.89 |  | 24.2 | 0 | -0.2% | +0.8% | -0.7% |
| http | nginx | 64 | 411,074 | 0.16 | 0.23 |  | 5.9 | 0 | -0.0% | +7.8% | +1.9% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 1.52 | 3.55 |
| http | traefik | 9.54 | 3.94 |
| http | caddy | 9.15 | 4.07 |
| http | nginx | 1.15 | 3.70 |
