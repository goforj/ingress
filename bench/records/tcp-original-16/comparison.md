# Ingress benchmark

Run 20261225T215953.194978Z at `be7f644f498bbdaae8f93d1c2aaf340c054c5111`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 4. Timed workloads run for 7 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. N/A marks raw TCP and UDP workloads unavailable in stock Caddy.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 154,639 | 145,941 | N/A | 148,093 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 0 | 0 | N/A | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 0.25 | 0.29 | N/A | 0.26 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 8.10 | 22.81 | N/A | 5.28 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 12.66 | 13.46 | N/A | 13.14 |

## Proxy images

- GoForj: `sha256:e6f3769e91c165172da1e8346abe907e2e62f52591d7cebb6214ac5d02826342`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T214952.903522Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| tcp | go | 16 | 154,639 | 0.09 | 0.25 |  | 8.1 | 0 | +16.1% | +18.9% | +6.1% |
| tcp | traefik | 16 | 145,941 | 0.10 | 0.29 |  | 22.8 | 0 | -0.5% | +2.0% | -1.1% |
| tcp | nginx | 16 | 148,093 | 0.09 | 0.26 |  | 5.3 | 0 | +0.0% | +6.6% | -4.1% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tcp | go | 0.81 | 11.87 |
| tcp | traefik | 1.89 | 11.57 |
| tcp | nginx | 0.99 | 12.16 |
