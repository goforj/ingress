# Ingress benchmark

Run 20261225T044727.428981Z at `c5bfea7731b878abf9f998e8c06b8b300c8f89d1` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 6 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 373,931 | 147,271 | 150,636 | 411,885 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0.45 | 1.85 | 1.87 | 0.21 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 8.39 | 44.59 | 23.53 | 5.88 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 5.34 | 13.54 | 13.14 | 4.84 |

## Proxy images

- GoForj: `sha256:f77583bcb40e8ca7fbc9009b3c22f841ec713d2fd210daf374b2f75fd2ebb787`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T044434.450199Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| http | go | 64 | 373,931 | 0.15 | 0.45 |  | 8.4 | 0 | +0.6% | -0.9% | -31.3% |
| http | traefik | 64 | 147,271 | 0.34 | 1.85 |  | 44.6 | 0 | -0.0% | +0.4% | +1.2% |
| http | caddy | 64 | 150,636 | 0.32 | 1.87 |  | 23.5 | 0 | +0.8% | -0.7% | -2.3% |
| http | nginx | 64 | 411,885 | 0.16 | 0.21 |  | 5.9 | 0 | +0.4% | -6.9% | -0.4% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 1.49 | 3.85 |
| http | traefik | 9.38 | 4.16 |
| http | caddy | 9.06 | 4.08 |
| http | nginx | 1.17 | 3.67 |
