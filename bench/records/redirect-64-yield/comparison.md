# Ingress benchmark

Run 20261225T053848.420951Z at `3ccc1ce1734619fbb858dc4562ef5ab2f7deffc1` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 6 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 394,528 | 147,563 | 150,494 | 411,944 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0.26 | 1.84 | 1.87 | 0.21 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 6.92 | 42.95 | 24.01 | 5.88 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 5.06 | 13.50 | 13.15 | 4.84 |

## Proxy images

- GoForj: `sha256:d7671d6bee8a276ab75c12daf109726204fa03fb58d8ff770d68ce27ccfd356c`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T053726.582704Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| http | go | 64 | 394,528 | 0.14 | 0.26 |  | 6.9 | 0 | +5.2% | -40.4% | -17.9% |
| http | traefik | 64 | 147,563 | 0.34 | 1.84 |  | 42.9 | 0 | +0.2% | -0.1% | +2.7% |
| http | caddy | 64 | 150,494 | 0.32 | 1.87 |  | 24.0 | 0 | +0.3% | -0.1% | -1.7% |
| http | nginx | 64 | 411,944 | 0.15 | 0.21 |  | 5.9 | 0 | +0.2% | +1.7% | +1.6% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 1.54 | 3.52 |
| http | traefik | 9.38 | 4.11 |
| http | caddy | 9.06 | 4.10 |
| http | nginx | 1.16 | 3.68 |
