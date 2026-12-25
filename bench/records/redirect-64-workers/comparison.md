# Ingress benchmark

Run 20261225T065924.853267Z at `b1e2031bffb86708e77b74694a4bef6e08fa0a3d`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 4. Timed workloads run for 8 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 455,686 | 147,905 | 150,174 | 412,517 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0.28 | 1.84 | 1.87 | 0.22 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 8.69 | 45.56 | 24.85 | 5.97 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 4.38 | 13.46 | 13.17 | 4.84 |

## Proxy images

- GoForj: `sha256:c09793e5873e8d3fef44ccd07c01c400695d588b4519d3b107e82ee879ff2974`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T061854.948524Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| http | go | 64 | 455,686 | 0.13 | 0.28 |  | 8.7 | 0 | +18.5% | +6.0% | +0.2% |
| http | traefik | 64 | 147,905 | 0.34 | 1.84 |  | 45.6 | 0 | +0.6% | -1.0% | -3.1% |
| http | caddy | 64 | 150,174 | 0.32 | 1.87 |  | 24.8 | 0 | +0.1% | -0.4% | +0.3% |
| http | nginx | 64 | 412,517 | 0.16 | 0.22 |  | 6.0 | 0 | +0.0% | +5.0% | -3.7% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 0.74 | 3.63 |
| http | traefik | 9.33 | 4.16 |
| http | caddy | 9.15 | 4.04 |
| http | nginx | 1.17 | 3.67 |
