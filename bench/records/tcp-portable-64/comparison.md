# Ingress benchmark

Run 20261225T213231.229474Z at `5c0c4156714396b7051aa98c7b67ac08f52547cd`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 4. Timed workloads run for 7 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. N/A marks raw TCP and UDP workloads unavailable in stock Caddy.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 178,210 | 174,183 | N/A | 184,632 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 0 | 0 | N/A | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 0.89 | 0.92 | N/A | 0.83 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 8.46 | 27.77 | N/A | 7.03 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tcp | 11.16 | 11.43 | N/A | 10.66 |

## Proxy images

- GoForj: `sha256:0cb40aaf913bd2519196671bf644fb95432bef4dd02ae8c3de87c5af3974a5df`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T212542.507922Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| tcp | go | 64 | 178,210 | 0.34 | 0.89 |  | 8.5 | 0 | -2.9% | +7.1% | -4.2% |
| tcp | traefik | 64 | 174,183 | 0.35 | 0.92 |  | 27.8 | 0 | -0.0% | +0.1% | +1.5% |
| tcp | nginx | 64 | 184,632 | 0.31 | 0.83 |  | 7.0 | 0 | +1.2% | +1.0% | -0.7% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tcp | go | 1.54 | 9.62 |
| tcp | traefik | 1.44 | 9.97 |
| tcp | nginx | 0.76 | 9.92 |
