# Ingress benchmark

Run 20261225T054401.050983Z at `3ccc1ce1734619fbb858dc4562ef5ab2f7deffc1` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 4 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 392,240 | 132,747 | 151,182 | 402,105 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 1.89 | 10.09 | 6.68 | 1.84 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 19.17 | 65.09 | 38.29 | 9.35 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 5.10 | 14.99 | 13.12 | 4.97 |

## Proxy images

- GoForj: `sha256:d7671d6bee8a276ab75c12daf109726204fa03fb58d8ff770d68ce27ccfd356c`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T054202.995199Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| http | go | 512 | 392,240 | 1.29 | 1.89 |  | 19.2 | 0 | +10.4% | -12.6% | +37.6% |
| http | traefik | 512 | 132,747 | 3.33 | 10.09 |  | 65.1 | 0 | -0.6% | +1.2% | +3.1% |
| http | caddy | 512 | 151,182 | 3.19 | 6.68 |  | 38.3 | 0 | -1.0% | +1.3% | +0.8% |
| http | nginx | 512 | 402,105 | 1.25 | 1.84 |  | 9.4 | 0 | +0.2% | +1.2% | -3.5% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 1.44 | 3.66 |
| http | traefik | 10.80 | 4.19 |
| http | caddy | 8.90 | 4.21 |
| http | nginx | 1.20 | 3.77 |
