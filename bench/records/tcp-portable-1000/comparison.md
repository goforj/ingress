# Ingress benchmark

Run 20261225T213020.298685Z at `5c0c4156714396b7051aa98c7b67ac08f52547cd`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 4. Timed workloads run for 7 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. N/A marks raw TCP and UDP workloads unavailable in stock Caddy.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 127,283 | 124,257 | N/A | 146,308 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 0 | 0 | N/A | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 10.10 | 10.30 | N/A | 9.72 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 30.94 | 114.56 | N/A | 31.80 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 15.73 | 16.11 | N/A | 13.63 |

## Proxy images

- GoForj: `sha256:0cb40aaf913bd2519196671bf644fb95432bef4dd02ae8c3de87c5af3974a5df`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T212740.829029Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| tcp | go | 1000 | 127,283 | 7.80 | 10.10 |  | 30.9 | 0 | -20.2% | +8.5% | -3.0% |
| tcp | traefik | 1000 | 124,257 | 8.01 | 10.30 |  | 114.6 | 0 | -0.4% | -1.1% | +0.1% |
| tcp | nginx | 1000 | 146,308 | 6.70 | 9.72 |  | 31.8 | 0 | -0.2% | +5.8% | +0.0% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tcp | go | 2.34 | 13.46 |
| tcp | traefik | 2.50 | 13.64 |
| tcp | nginx | 1.30 | 12.38 |
