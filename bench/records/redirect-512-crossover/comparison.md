# Ingress benchmark

Run 20261225T074411.730833Z at `b1e2031bffb86708e77b74694a4bef6e08fa0a3d` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 4. Timed workloads run for 8 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 453,439 | 132,805 | 151,292 | 401,114 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 1.70 | 10.12 | 6.61 | 1.72 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 12.50 | 67.96 | 39.48 | 9.81 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 4.40 | 14.96 | 13.11 | 4.98 |

## Proxy images

- GoForj: `sha256:f52692abdb27dabe78ed88c94bf7f4e7255ee3981e6a94474c572852d25fcfaa`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T061553.704874Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| http | go | 512 | 453,439 | 1.11 | 1.70 |  | 12.5 | 0 | +15.9% | -7.3% | -26.5% |
| http | traefik | 512 | 132,805 | 3.33 | 10.12 |  | 68.0 | 0 | +0.2% | +0.1% | +2.7% |
| http | caddy | 512 | 151,292 | 3.20 | 6.61 |  | 39.5 | 0 | +0.1% | -0.9% | -0.7% |
| http | nginx | 512 | 401,114 | 1.26 | 1.72 |  | 9.8 | 0 | -0.4% | -1.6% | +2.4% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 0.77 | 3.65 |
| http | traefik | 10.60 | 4.37 |
| http | caddy | 8.89 | 4.23 |
| http | nginx | 1.26 | 3.72 |
