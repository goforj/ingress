# Ingress benchmark

Run 20261225T061030.791017Z at `b65876b8ef89b00d9bfd05a685bfa1ade3040f4d` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 4 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 389,822 | 132,653 | 150,345 | 400,073 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 1.84 | 10.16 | 6.66 | 1.77 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 18.78 | 64.66 | 38.39 | 9.59 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 5.13 | 14.99 | 13.20 | 4.99 |

## Proxy images

- GoForj: `sha256:442812da3447440b0d20bf13fc677b8767bd036d36b1670a42666987cc135d41`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T060050.449092Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| http | go | 512 | 389,822 | 1.31 | 1.84 |  | 18.8 | 0 | +0.2% | +0.6% | +11.9% |
| http | traefik | 512 | 132,653 | 3.33 | 10.16 |  | 64.7 | 0 | +0.3% | -0.4% | +2.4% |
| http | caddy | 512 | 150,345 | 3.22 | 6.66 |  | 38.4 | 0 | -0.7% | +0.0% | +1.5% |
| http | nginx | 512 | 400,073 | 1.26 | 1.77 |  | 9.6 | 0 | -0.4% | +1.3% | -0.8% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 1.64 | 3.49 |
| http | traefik | 10.52 | 4.47 |
| http | caddy | 8.99 | 4.21 |
| http | nginx | 1.20 | 3.80 |
