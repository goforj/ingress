# Ingress benchmark

Run 20261225T211138.866072Z at `971e023d20534dd3142c78091c83df5f54746c7a`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 4. Timed workloads run for 7 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. N/A marks raw TCP and UDP workloads unavailable in stock Caddy.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| udp | 126,341 | 125,918 | N/A | 129,789 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| udp | 0 | 0 | N/A | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| udp | 0.07 | 0.09 | N/A | 0.07 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| udp | 7.70 | 31.74 | N/A | 5.15 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| udp | 11.22 | 14.33 | N/A | 10.93 |

## Proxy images

- GoForj: `sha256:634c3cc03e5fd76b21235a6cda4eb45656035545d16c480089e9fd2c582b98f4`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T210831.279727Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| udp | go | 4 | 126,341 | 0.03 | 0.07 |  | 7.7 | 0 | -20.7% | -10.9% | +4.1% |
| udp | traefik | 4 | 125,918 | 0.03 | 0.09 |  | 31.7 | 0 | +9.0% | -12.5% | -0.6% |
| udp | nginx | 4 | 129,789 | 0.03 | 0.07 |  | 5.2 | 0 | -18.4% | +24.3% | -4.3% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| udp | go | 1.37 | 9.85 |
| udp | traefik | 4.68 | 9.65 |
| udp | nginx | 1.27 | 9.67 |
