# Ingress benchmark

Run 20261225T220547.643460Z at `be7f644f498bbdaae8f93d1c2aaf340c054c5111`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 4. Timed workloads run for 7 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. N/A marks raw TCP and UDP workloads unavailable in stock Caddy.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 86,659 | 97,663 | N/A | 88,228 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 0 | 0 | N/A | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 0.10 | 0.10 | N/A | 0.11 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 7.45 | 22.67 | N/A | 4.94 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 14.71 | 14.78 | N/A | 14.37 |

## Proxy images

- GoForj: `sha256:e6f3769e91c165172da1e8346abe907e2e62f52591d7cebb6214ac5d02826342`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T214357.558385Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| tcp | go | 4 | 86,659 | 0.04 | 0.10 |  | 7.5 | 0 | -10.7% | +5.6% | -2.8% |
| tcp | traefik | 4 | 97,663 | 0.04 | 0.10 |  | 22.7 | 0 | +0.9% | -3.0% | +0.6% |
| tcp | nginx | 4 | 88,228 | 0.04 | 0.11 |  | 4.9 | 0 | -2.7% | +3.3% | -0.1% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tcp | go | 1.36 | 13.40 |
| tcp | traefik | 3.00 | 11.79 |
| tcp | nginx | 1.40 | 12.95 |
