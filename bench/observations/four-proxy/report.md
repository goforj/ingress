# Ingress benchmark

Run 20261225T024709.497765Z at `3422a0f47bfa373d2e7ac0c716872bb18c899dd6`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 3 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others). Idle rows show verified connections after the wait. N/A marks raw TCP and UDP workloads unavailable in stock Caddy. **FAIL** marks failed verification. See the trial medians for counts and observed rates.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 110,722 | 48,917 | 37,665 | 113,015 |
| api | 122,144 | 56,846 | 41,991 | 131,582 |
| upload | 3,126 | 3,021 | 2,881 | 2,204 |
| download | 2,513 | 2,460 | 2,450 | 1,186 |
| events | 314 | 313 | 314 | 313 |
| churn | 8,430 | 6,964 | 6,524 | 5,817 |
| http | 220,290 | 147,243 | 148,884 | 407,300 |
| tcp | 177,899 | 136,155 | N/A | 163,478 |
| hold | 10,000 | 10,000 | N/A | 10,000 |
| udp | 240,643 | FAIL | N/A | 219,577 |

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
| hold | 0 | 0 | N/A | 0 |
| udp | 0 | 334 | N/A | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 6.57 | 23.12 | 23.53 | 5.93 |
| api | 2.72 | 7.79 | 7.99 | 2.07 |
| upload | 10.97 | 11.19 | 11.78 | 16.07 |
| download | 13.58 | 12.50 | 12.64 | 40.21 |
| events | 103.34 | 105.26 | 106.96 | 103.97 |
| churn | 3.82 | 4.91 | 4.80 | 3.46 |
| http | 0.86 | 1.86 | 1.89 | 0.30 |
| tcp | 8.80 | 9.32 | N/A | 8.39 |
| hold | 67.74 | 70.36 | N/A | 63.06 |
| udp | 2.96 | FAIL | N/A | 4.14 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 38.43 | 275.08 | 113.99 | 30.82 |
| api | 20.16 | 102.02 | 46.61 | 13.94 |
| upload | 23.99 | 53.36 | 35.81 | 18.46 |
| download | 22.27 | 46.19 | 34.09 | 18.48 |
| events | 13.31 | 37.73 | 23.29 | 8.91 |
| churn | 15.12 | 42.30 | 24.86 | 8.20 |
| http | 16.39 | 41.66 | 24.59 | 5.65 |
| tcp | 31.84 | 114.39 | N/A | 31.82 |
| hold | 221.25 | 929.89 | N/A | 249.89 |
| udp | 16.23 | FAIL | N/A | 12.39 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 18.06 | 40.33 | 52.41 | 17.68 |
| api | 16.29 | 34.73 | 47.21 | 15.13 |
| upload | 636.91 | 660.46 | 690.92 | 901.63 |
| download | 793.42 | 809.87 | 813.71 | 1,664.27 |
| events | 202.25 | 337.52 | 410.07 | 200.53 |
| churn | 233.42 | 285.60 | 304.11 | 341.71 |
| http | 8.99 | 13.49 | 13.29 | 4.89 |
| tcp | 11.30 | 14.73 | N/A | 12.23 |
| hold | 45.59 | 41.11 | N/A | 35.02 |
| udp | 8.29 | FAIL | N/A | 9.07 |

## Proxy images

- GoForj: `sha256:f2d2679e2da0df609467c49bbc61f497be9482d461a7c86a46d53be3cdbab425`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| tls | go | 512 | 110,722 | 4.59 | 6.57 |  | 38.4 | 0 |
| tls | traefik | 512 | 48,917 | 9.70 | 23.12 |  | 275.1 | 0 |
| tls | caddy | 512 | 37,665 | 12.13 | 23.53 |  | 114.0 | 0 |
| tls | nginx | 512 | 113,015 | 4.46 | 5.93 |  | 30.8 | 0 |
| api | go | 128 | 122,144 | 0.99 | 2.72 |  | 20.2 | 0 |
| api | traefik | 128 | 56,846 | 1.95 | 7.79 |  | 102.0 | 0 |
| api | caddy | 128 | 41,991 | 2.58 | 7.99 |  | 46.6 | 0 |
| api | nginx | 128 | 131,582 | 0.92 | 2.07 |  | 13.9 | 0 |
| upload | go | 16 | 3,126 | 4.89 | 10.97 |  | 24.0 | 0 |
| upload | traefik | 16 | 3,021 | 5.03 | 11.19 |  | 53.4 | 0 |
| upload | caddy | 16 | 2,881 | 5.28 | 11.78 |  | 35.8 | 0 |
| upload | nginx | 16 | 2,204 | 6.28 | 16.07 |  | 18.5 | 0 |
| download | go | 16 | 2,513 | 6.11 | 13.58 |  | 22.3 | 0 |
| download | traefik | 16 | 2,460 | 6.36 | 12.50 |  | 46.2 | 0 |
| download | caddy | 16 | 2,450 | 6.39 | 12.64 |  | 34.1 | 0 |
| download | nginx | 16 | 1,186 | 14.16 | 40.21 |  | 18.5 | 0 |
| events | go | 32 | 314 | 101.71 | 103.34 | 2.35 | 13.3 | 0 |
| events | traefik | 32 | 313 | 101.84 | 105.26 | 4.13 | 37.7 | 0 |
| events | caddy | 32 | 314 | 101.58 | 106.96 | 6.15 | 23.3 | 0 |
| events | nginx | 32 | 313 | 102.19 | 103.97 | 3.35 | 8.9 | 0 |
| churn | go | 16 | 8,430 | 1.80 | 3.82 |  | 15.1 | 0 |
| churn | traefik | 16 | 6,964 | 2.11 | 4.91 |  | 42.3 | 0 |
| churn | caddy | 16 | 6,524 | 2.27 | 4.80 |  | 24.9 | 0 |
| churn | nginx | 16 | 5,817 | 2.71 | 3.46 |  | 8.2 | 0 |
| http | go | 64 | 220,290 | 0.25 | 0.86 |  | 16.4 | 0 |
| http | traefik | 64 | 147,243 | 0.34 | 1.86 |  | 41.7 | 0 |
| http | caddy | 64 | 148,884 | 0.32 | 1.89 |  | 24.6 | 0 |
| http | nginx | 64 | 407,300 | 0.16 | 0.30 |  | 5.6 | 0 |
| tcp | go | 1000 | 177,899 | 5.48 | 8.80 |  | 31.8 | 0 |
| tcp | traefik | 1000 | 136,155 | 7.34 | 9.32 |  | 114.4 | 0 |
| tcp | nginx | 1000 | 163,478 | 6.05 | 8.39 |  | 31.8 | 0 |
| hold | go | 10000 | idle | 55.86 | 67.74 |  | 221.2 | 0 |
| hold | traefik | 10000 | idle | 56.65 | 70.36 |  | 929.9 | 0 |
| hold | nginx | 10000 | idle | 48.22 | 63.06 |  | 249.9 | 0 |
| udp | go | 256 | 240,643 | 0.99 | 2.96 |  | 16.2 | 0 |
| udp | traefik | 256 | 210,976 | 1.07 | 2.39 |  | 92.1 | 334 FAIL |
| udp | nginx | 256 | 219,577 | 1.00 | 4.14 |  | 12.4 | 0 |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tls | go | 6.74 | 11.32 |
| tls | traefik | 26.77 | 13.57 |
| tls | caddy | 39.09 | 13.31 |
| tls | nginx | 6.71 | 10.96 |
| api | go | 6.31 | 9.98 |
| api | traefik | 24.19 | 10.54 |
| api | caddy | 35.86 | 11.35 |
| api | nginx | 6.03 | 9.11 |
| upload | go | 223.55 | 413.37 |
| upload | traefik | 240.85 | 419.61 |
| upload | caddy | 276.32 | 414.60 |
| upload | nginx | 244.82 | 656.81 |
| download | go | 257.83 | 535.58 |
| download | traefik | 267.35 | 542.52 |
| download | caddy | 260.47 | 553.24 |
| download | nginx | 500.54 | 1163.74 |
| events | go | 82.29 | 119.95 |
| events | traefik | 200.07 | 137.45 |
| events | caddy | 258.03 | 152.04 |
| events | nginx | 72.51 | 128.02 |
| churn | go | 192.11 | 41.31 |
| churn | traefik | 246.89 | 38.71 |
| churn | caddy | 262.86 | 41.25 |
| churn | nginx | 288.09 | 53.62 |
| http | go | 5.06 | 3.94 |
| http | traefik | 9.35 | 4.14 |
| http | caddy | 9.15 | 4.14 |
| http | nginx | 1.23 | 3.66 |
| tcp | go | 0.69 | 10.61 |
| tcp | traefik | 2.25 | 12.48 |
| tcp | nginx | 1.25 | 10.98 |
| hold | go | 9.08 | 36.51 |
| hold | traefik | 7.35 | 33.76 |
| hold | nginx | 2.50 | 32.53 |
| udp | go | 1.69 | 6.60 |
| udp | traefik | FAIL | FAIL |
| udp | nginx | 1.28 | 7.78 |
