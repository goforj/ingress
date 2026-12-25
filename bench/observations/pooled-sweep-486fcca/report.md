# Ingress benchmark

Run 20261225T203056.044749Z at `486fccaabb65c4ecd4469b97a4a3f2bd06413183`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 4. Timed workloads run for 7 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others). Idle rows show verified connections after the wait. N/A marks raw TCP and UDP workloads unavailable in stock Caddy. **FAIL** marks failed verification. See the trial medians for counts and observed rates.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 105,679 | 47,838 | 36,625 | 100,784 |
| api | 123,542 | 54,338 | 40,082 | 121,122 |
| upload | 2,867 | 2,815 | 2,685 | 1,897 |
| download | 2,300 | 2,284 | 2,283 | 1,160 |
| events | 315 | 315 | 315 | 314 |
| churn | 8,262 | 6,718 | 6,324 | 5,653 |
| http | 390,760 | 139,569 | 142,700 | 365,952 |
| tcp | 160,349 | 125,598 | N/A | 148,705 |
| udp | 211,941 | FAIL | N/A | 193,821 |
| hold | 10,000 | 10,000 | N/A | 10,000 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 0 | 0 | 0 | 0 |
| api | 0 | 0 | 0 | 0 |
| upload | 0 | 0 | 0 | 0 |
| download | 0 | 0 | 0 | 0 |
| events | 0 | 0 | 0 | 0 |
| churn | 0 | 0 | 0 | 0 |
| http | 0 | 0 | 0 | 0 |
| tcp | 0 | 0 | N/A | 0 |
| udp | 0 | 1,373 | N/A | 0 |
| hold | 0 | 0 | N/A | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 7.07 | 22.29 | 24.02 | 8.41 |
| api | 2.58 | 7.87 | 8.27 | 2.45 |
| upload | 11.96 | 11.99 | 12.64 | 22.00 |
| download | 14.67 | 13.52 | 13.40 | 33.76 |
| events | 103.22 | 104.58 | 106.59 | 103.72 |
| churn | 3.89 | 5.14 | 4.99 | 3.76 |
| http | 0.33 | 1.94 | 1.95 | 0.30 |
| tcp | 9.59 | 10.38 | N/A | 9.09 |
| udp | 3.98 | FAIL | N/A | 5.07 |
| hold | 79.55 | 88.02 | N/A | 66.24 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 34.61 | 309.29 | 128.57 | 31.65 |
| api | 19.89 | 100.09 | 48.55 | 13.67 |
| upload | 26.68 | 52.79 | 35.08 | 20.90 |
| download | 25.39 | 53.08 | 35.42 | 20.56 |
| events | 11.28 | 40.87 | 25.96 | 8.56 |
| churn | 16.29 | 43.87 | 24.36 | 8.04 |
| http | 8.22 | 42.54 | 24.11 | 5.74 |
| tcp | 31.63 | 114.45 | N/A | 31.57 |
| udp | 19.85 | FAIL | N/A | 12.45 |
| hold | 222.83 | 937.32 | N/A | 259.89 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 18.89 | 41.53 | 54.21 | 19.78 |
| api | 16.06 | 36.58 | 49.59 | 16.45 |
| upload | 694.15 | 709.06 | 741.49 | 1,041.41 |
| download | 867.40 | 872.27 | 873.46 | 1,716.31 |
| events | 180.83 | 299.38 | 353.01 | 182.42 |
| churn | 237.65 | 295.23 | 313.45 | 351.96 |
| http | 5.10 | 14.23 | 13.86 | 5.44 |
| tcp | 12.49 | 15.95 | N/A | 13.43 |
| udp | 9.39 | FAIL | N/A | 10.25 |
| hold | 55.76 | 48.87 | N/A | 37.91 |

## Proxy images

- GoForj: `sha256:e6f3769e91c165172da1e8346abe907e2e62f52591d7cebb6214ac5d02826342`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| tls | go | 512 | 105,679 | 4.80 | 7.07 |  | 34.6 | 0 |
| tls | traefik | 512 | 47,838 | 10.12 | 22.29 |  | 309.3 | 0 |
| tls | caddy | 512 | 36,625 | 12.71 | 24.02 |  | 128.6 | 0 |
| tls | nginx | 512 | 100,784 | 4.97 | 8.41 |  | 31.6 | 0 |
| api | go | 128 | 123,542 | 0.98 | 2.58 |  | 19.9 | 0 |
| api | traefik | 128 | 54,338 | 2.06 | 7.87 |  | 100.1 | 0 |
| api | caddy | 128 | 40,082 | 2.76 | 8.27 |  | 48.6 | 0 |
| api | nginx | 128 | 121,122 | 1.01 | 2.45 |  | 13.7 | 0 |
| upload | go | 16 | 2,867 | 5.32 | 11.96 |  | 26.7 | 0 |
| upload | traefik | 16 | 2,815 | 5.40 | 11.99 |  | 52.8 | 0 |
| upload | caddy | 16 | 2,685 | 5.66 | 12.64 |  | 35.1 | 0 |
| upload | nginx | 16 | 1,897 | 7.80 | 22.00 |  | 20.9 | 0 |
| download | go | 16 | 2,300 | 6.68 | 14.67 |  | 25.4 | 0 |
| download | traefik | 16 | 2,284 | 6.84 | 13.52 |  | 53.1 | 0 |
| download | caddy | 16 | 2,283 | 6.85 | 13.40 |  | 35.4 | 0 |
| download | nginx | 16 | 1,160 | 13.11 | 33.76 |  | 20.6 | 0 |
| events | go | 32 | 315 | 101.37 | 103.22 | 2.41 | 11.3 | 0 |
| events | traefik | 32 | 315 | 101.58 | 104.58 | 4.04 | 40.9 | 0 |
| events | caddy | 32 | 315 | 101.48 | 106.59 | 6.12 | 26.0 | 0 |
| events | nginx | 32 | 314 | 101.77 | 103.72 | 3.56 | 8.6 | 0 |
| churn | go | 16 | 8,262 | 1.83 | 3.89 |  | 16.3 | 0 |
| churn | traefik | 16 | 6,718 | 2.18 | 5.14 |  | 43.9 | 0 |
| churn | caddy | 16 | 6,324 | 2.35 | 4.99 |  | 24.4 | 0 |
| churn | nginx | 16 | 5,653 | 2.77 | 3.76 |  | 8.0 | 0 |
| http | go | 64 | 390,760 | 0.15 | 0.33 |  | 8.2 | 0 |
| http | traefik | 64 | 139,569 | 0.36 | 1.94 |  | 42.5 | 0 |
| http | caddy | 64 | 142,700 | 0.34 | 1.95 |  | 24.1 | 0 |
| http | nginx | 64 | 365,952 | 0.18 | 0.30 |  | 5.7 | 0 |
| tcp | go | 1000 | 160,349 | 5.98 | 9.59 |  | 31.6 | 0 |
| tcp | traefik | 1000 | 125,598 | 7.90 | 10.38 |  | 114.4 | 0 |
| tcp | nginx | 1000 | 148,705 | 6.74 | 9.09 |  | 31.6 | 0 |
| udp | go | 256 | 211,941 | 1.11 | 3.98 |  | 19.9 | 0 |
| udp | traefik | 256 | 192,160 | 1.18 | 3.26 |  | 104.8 | 1373 FAIL |
| udp | nginx | 256 | 193,821 | 1.09 | 5.07 |  | 12.4 | 0 |
| hold | go | 10000 | idle | 66.67 | 79.55 |  | 222.8 | 0 |
| hold | traefik | 10000 | idle | 78.64 | 88.02 |  | 937.3 | 0 |
| hold | nginx | 10000 | idle | 51.82 | 66.24 |  | 259.9 | 0 |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tls | go | 6.68 | 12.19 |
| tls | traefik | 27.60 | 14.03 |
| tls | caddy | 40.01 | 14.31 |
| tls | nginx | 7.18 | 12.43 |
| api | go | 5.69 | 10.29 |
| api | traefik | 24.42 | 11.85 |
| api | caddy | 36.80 | 12.79 |
| api | nginx | 6.19 | 10.23 |
| upload | go | 226.62 | 467.68 |
| upload | traefik | 252.77 | 455.61 |
| upload | caddy | 281.81 | 463.11 |
| upload | nginx | 259.52 | 781.75 |
| download | go | 269.92 | 599.81 |
| download | traefik | 273.89 | 600.98 |
| download | caddy | 273.00 | 602.09 |
| download | nginx | 472.65 | 1268.57 |
| events | go | 57.06 | 123.77 |
| events | traefik | 166.14 | 130.78 |
| events | caddy | 230.28 | 132.08 |
| events | nginx | 62.98 | 124.84 |
| churn | go | 195.77 | 41.77 |
| churn | traefik | 251.97 | 41.55 |
| churn | caddy | 272.13 | 41.32 |
| churn | nginx | 292.73 | 59.74 |
| http | go | 0.81 | 4.29 |
| http | traefik | 9.51 | 4.70 |
| http | caddy | 9.24 | 4.60 |
| http | nginx | 1.23 | 4.17 |
| tcp | go | 0.59 | 11.85 |
| tcp | traefik | 2.45 | 13.49 |
| tcp | nginx | 1.33 | 12.14 |
| udp | go | 1.69 | 7.65 |
| udp | traefik | FAIL | FAIL |
| udp | nginx | 1.25 | 8.99 |
| hold | go | 7.27 | 47.05 |
| hold | traefik | 8.43 | 38.87 |
| hold | nginx | 4.15 | 33.84 |
