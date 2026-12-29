# Ingress benchmark

Run 20261225T080822.694130Z at `e263b5efb08165207f2d9b72443b25f7dad96755`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 4 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 227,886 | 133,122 | 138,854 | 271,614 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0.04 | 0.13 | 0.13 | 0.03 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 7.44 | 38.57 | 23.72 | 5.14 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 7.16 | 14.67 | 13.99 | 5.74 |

## Proxy images

- GoForj: `sha256:f52692abdb27dabe78ed88c94bf7f4e7255ee3981e6a94474c572852d25fcfaa`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T060158.811272Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| http | go | 4 | 227,886 | 0.01 | 0.04 |  | 7.4 | 0 | +0.7% | -2.6% | +0.3% |
| http | traefik | 4 | 133,122 | 0.03 | 0.13 |  | 38.6 | 0 | -0.4% | +0.0% | -3.3% |
| http | caddy | 4 | 138,854 | 0.02 | 0.13 |  | 23.7 | 0 | +1.7% | -0.8% | -2.8% |
| http | nginx | 4 | 271,614 | 0.01 | 0.03 |  | 5.1 | 0 | +2.9% | -12.9% | +4.7% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 2.38 | 4.77 |
| http | traefik | 10.33 | 4.34 |
| http | caddy | 9.48 | 4.51 |
| http | nginx | 1.38 | 4.35 |
