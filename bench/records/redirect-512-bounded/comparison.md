# Ingress benchmark

Run 20261225T060728.250076Z at `b65876b8ef89b00d9bfd05a685bfa1ade3040f4d` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 4 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 375,242 | 132,872 | 151,221 | 401,790 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 33.98 | 10.09 | 6.69 | 1.77 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 13.89 | 63.33 | 40.91 | 9.57 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 5.33 | 14.95 | 13.11 | 4.97 |

## Proxy images

- GoForj: `sha256:96840b6df2295ea55d786e8c98f71605eb37c929fb1a63fa5e1d118b6365af5b`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T060050.449092Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| http | go | 512 | 375,242 | 0.08 | 33.98 |  | 13.9 | 0 | -3.5% | +1752.9% | -17.2% |
| http | traefik | 512 | 132,872 | 3.34 | 10.09 |  | 63.3 | 0 | +0.5% | -1.1% | +0.3% |
| http | caddy | 512 | 151,221 | 3.19 | 6.69 |  | 40.9 | 0 | -0.2% | +0.5% | +8.2% |
| http | nginx | 512 | 401,790 | 1.25 | 1.77 |  | 9.6 | 0 | +0.1% | +1.4% | -1.0% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 1.61 | 3.72 |
| http | traefik | 10.49 | 4.46 |
| http | caddy | 8.84 | 4.27 |
| http | nginx | 1.28 | 3.69 |
