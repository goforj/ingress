# Ingress benchmark

Run 20261230T000212.041396Z at `f6a7c7898d3345dbc597dcea3116f8f473b2b90f`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 4. Timed workloads run for 7 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **default image**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 217,185 | 146,270 | 149,638 | 406,306 |
| tls | 57,986 | 50,119 | 38,346 | 115,221 |
| api | 64,239 | 57,334 | 41,659 | 136,939 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |
| tls | 0 | 0 | 0 | 0 |
| api | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0.89 | 1.86 | 1.88 | 0.22 |
| tls | 14.49 | 21.70 | 23.01 | 5.29 |
| api | 4.96 | 7.56 | 8.03 | 1.57 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 16.05 | 43.28 | 24.57 | 6.12 |
| tls | 80.29 | 292.01 | 129.16 | 31.06 |
| api | 31.26 | 110.30 | 49.97 | 13.65 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 9.13 | 13.56 | 13.23 | 4.90 |
| tls | 34.19 | 39.70 | 51.83 | 17.35 |
| api | 30.88 | 34.72 | 47.63 | 14.55 |

## Proxy images

- GoForj: `sha256:18b52f2e6c0ab06ec300e4d93ca32073e07323de8510d4a2b5dad283ebf411fe`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| http | go | 64 | 217,185 | 0.25 | 0.89 |  | 16.1 | 0 |
| http | traefik | 64 | 146,270 | 0.35 | 1.86 |  | 43.3 | 0 |
| http | caddy | 64 | 149,638 | 0.32 | 1.88 |  | 24.6 | 0 |
| http | nginx | 64 | 406,306 | 0.16 | 0.22 |  | 6.1 | 0 |
| tls | go | 512 | 57,986 | 8.29 | 14.49 |  | 80.3 | 0 |
| tls | traefik | 512 | 50,119 | 9.66 | 21.70 |  | 292.0 | 0 |
| tls | caddy | 512 | 38,346 | 12.10 | 23.01 |  | 129.2 | 0 |
| tls | nginx | 512 | 115,221 | 4.39 | 5.29 |  | 31.1 | 0 |
| api | go | 128 | 64,239 | 1.79 | 4.96 |  | 31.3 | 0 |
| api | traefik | 128 | 57,334 | 1.95 | 7.56 |  | 110.3 | 0 |
| api | caddy | 128 | 41,659 | 2.62 | 8.03 |  | 50.0 | 0 |
| api | nginx | 128 | 136,939 | 0.93 | 1.57 |  | 13.6 | 0 |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 5.03 | 4.09 |
| http | traefik | 9.42 | 4.07 |
| http | caddy | 9.19 | 4.12 |
| http | nginx | 1.13 | 3.77 |
| tls | go | 22.01 | 12.30 |
| tls | traefik | 27.25 | 12.45 |
| tls | caddy | 38.60 | 13.60 |
| tls | nginx | 6.75 | 10.48 |
| api | go | 20.11 | 10.88 |
| api | traefik | 23.89 | 10.68 |
| api | caddy | 35.89 | 11.73 |
| api | nginx | 5.76 | 8.77 |
