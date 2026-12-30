# Ingress benchmark

Run 20261230T001659.403974Z at `4c26a142a9e734eea9223e0cb42a8b32bdb4e0f3`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 5 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **default image**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others). Idle rows show verified connections after the wait. N/A marks raw TCP and UDP workloads unavailable in stock Caddy. **FAIL** marks failed verification. See the trial medians for counts and observed rates.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 111,375 | 49,409 | 37,976 | 111,219 |
| http | 423,800 | 146,853 | 149,355 | 405,668 |
| api | 132,670 | 57,292 | 41,526 | 132,028 |
| upload | 2,979 | 3,023 | 2,889 | 2,074 |
| download | 2,475 | 2,441 | 2,451 | 1,245 |
| events | 315 | 312 | 311 | 311 |
| churn | 8,487 | 7,093 | 6,627 | 5,858 |
| tcp | 174,996 | 134,400 | N/A | 162,082 |
| udp | 236,526 | FAIL | N/A | 206,730 |
| hold | 10,000 | 10,000 | N/A | 10,000 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 0 | 0 | 0 | 0 |
| http | 0 | 0 | 0 | 0 |
| api | 0 | 0 | 0 | 0 |
| upload | 0 | 0 | 0 | 0 |
| download | 0 | 0 | 0 | 0 |
| events | 0 | 0 | 0 | 0 |
| churn | 0 | 0 | 0 | 0 |
| tcp | 0 | 0 | N/A | 0 |
| udp | 0 | 465 | N/A | 0 |
| hold | 0 | 0 | N/A | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 6.40 | 21.69 | 23.03 | 5.69 |
| http | 0.32 | 1.85 | 1.89 | 0.25 |
| api | 2.31 | 7.63 | 8.07 | 2.04 |
| upload | 11.00 | 11.10 | 11.55 | 18.05 |
| download | 13.81 | 12.64 | 12.52 | 30.58 |
| events | 103.35 | 105.02 | 106.64 | 104.22 |
| churn | 3.61 | 4.79 | 4.70 | 3.42 |
| tcp | 8.57 | 9.48 | N/A | 7.91 |
| udp | 2.86 | FAIL | N/A | 4.82 |
| hold | 73.62 | 78.95 | N/A | 66.15 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 44.46 | 282.20 | 119.90 | 31.45 |
| http | 6.25 | 41.37 | 24.19 | 5.88 |
| api | 23.96 | 81.83 | 47.07 | 13.99 |
| upload | 27.11 | 52.64 | 35.38 | 18.94 |
| download | 24.47 | 49.90 | 35.09 | 18.53 |
| events | 13.41 | 40.17 | 23.47 | 9.23 |
| churn | 14.55 | 41.45 | 25.39 | 7.79 |
| tcp | 31.65 | 113.91 | N/A | 31.55 |
| udp | 18.35 | FAIL | N/A | 12.47 |
| hold | 226.37 | 939.60 | N/A | 259.74 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 17.95 | 40.07 | 52.20 | 17.99 |
| http | 4.70 | 13.57 | 13.24 | 4.91 |
| api | 15.00 | 34.79 | 47.71 | 15.12 |
| upload | 668.47 | 660.05 | 689.07 | 953.67 |
| download | 806.67 | 815.68 | 813.58 | 1,597.62 |
| events | 204.05 | 324.18 | 373.18 | 215.73 |
| churn | 231.72 | 280.23 | 299.08 | 339.75 |
| tcp | 11.45 | 14.91 | N/A | 12.34 |
| udp | 8.45 | FAIL | N/A | 9.59 |
| hold | 50.95 | 44.26 | N/A | 35.61 |

## Proxy images

- GoForj: `sha256:f508395bb4d8c5cd3e20523fedea81434df3bc1da3714b924cf468edfd6782c9`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| tls | go | 512 | 111,375 | 4.57 | 6.40 |  | 44.5 | 0 |
| tls | traefik | 512 | 49,409 | 9.74 | 21.69 |  | 282.2 | 0 |
| tls | caddy | 512 | 37,976 | 12.12 | 23.03 |  | 119.9 | 0 |
| tls | nginx | 512 | 111,219 | 4.51 | 5.69 |  | 31.4 | 0 |
| http | go | 64 | 423,800 | 0.13 | 0.32 |  | 6.2 | 0 |
| http | traefik | 64 | 146,853 | 0.35 | 1.85 |  | 41.4 | 0 |
| http | caddy | 64 | 149,355 | 0.32 | 1.89 |  | 24.2 | 0 |
| http | nginx | 64 | 405,668 | 0.16 | 0.25 |  | 5.9 | 0 |
| api | go | 128 | 132,670 | 0.92 | 2.31 |  | 24.0 | 0 |
| api | traefik | 128 | 57,292 | 1.95 | 7.63 |  | 81.8 | 0 |
| api | caddy | 128 | 41,526 | 2.63 | 8.07 |  | 47.1 | 0 |
| api | nginx | 128 | 132,028 | 0.94 | 2.04 |  | 14.0 | 0 |
| upload | go | 16 | 2,979 | 5.29 | 11.00 |  | 27.1 | 0 |
| upload | traefik | 16 | 3,023 | 5.01 | 11.10 |  | 52.6 | 0 |
| upload | caddy | 16 | 2,889 | 5.27 | 11.55 |  | 35.4 | 0 |
| upload | nginx | 16 | 2,074 | 7.07 | 18.05 |  | 18.9 | 0 |
| download | go | 16 | 2,475 | 6.22 | 13.81 |  | 24.5 | 0 |
| download | traefik | 16 | 2,441 | 6.40 | 12.64 |  | 49.9 | 0 |
| download | caddy | 16 | 2,451 | 6.39 | 12.52 |  | 35.1 | 0 |
| download | nginx | 16 | 1,245 | 11.86 | 30.58 |  | 18.5 | 0 |
| events | go | 32 | 315 | 101.64 | 103.35 | 2.45 | 13.4 | 0 |
| events | traefik | 32 | 312 | 101.85 | 105.02 | 3.76 | 40.2 | 0 |
| events | caddy | 32 | 311 | 101.78 | 106.64 | 5.10 | 23.5 | 0 |
| events | nginx | 32 | 311 | 102.07 | 104.22 | 3.41 | 9.2 | 0 |
| churn | go | 16 | 8,487 | 1.79 | 3.61 |  | 14.5 | 0 |
| churn | traefik | 16 | 7,093 | 2.07 | 4.79 |  | 41.5 | 0 |
| churn | caddy | 16 | 6,627 | 2.26 | 4.70 |  | 25.4 | 0 |
| churn | nginx | 16 | 5,858 | 2.70 | 3.42 |  | 7.8 | 0 |
| tcp | go | 1000 | 174,996 | 5.57 | 8.57 |  | 31.7 | 0 |
| tcp | traefik | 1000 | 134,400 | 7.43 | 9.48 |  | 113.9 | 0 |
| tcp | nginx | 1000 | 162,082 | 6.14 | 7.91 |  | 31.5 | 0 |
| udp | go | 256 | 236,526 | 1.01 | 2.86 |  | 18.4 | 0 |
| udp | traefik | 256 | 210,405 | 1.08 | 2.56 |  | 101.4 | 465 FAIL |
| udp | nginx | 256 | 206,730 | 0.99 | 4.82 |  | 12.5 | 0 |
| hold | go | 10000 | idle | 63.04 | 73.62 |  | 226.4 | 0 |
| hold | traefik | 10000 | idle | 67.22 | 78.95 |  | 939.6 | 0 |
| hold | nginx | 10000 | idle | 51.52 | 66.15 |  | 259.7 | 0 |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tls | go | 6.90 | 11.05 |
| tls | traefik | 27.55 | 12.52 |
| tls | caddy | 39.46 | 12.74 |
| tls | nginx | 6.58 | 11.41 |
| http | go | 0.91 | 3.79 |
| http | traefik | 9.37 | 4.20 |
| http | caddy | 9.25 | 3.99 |
| http | nginx | 1.14 | 3.77 |
| api | go | 5.70 | 9.30 |
| api | traefik | 24.02 | 10.77 |
| api | caddy | 36.22 | 11.48 |
| api | nginx | 6.04 | 9.08 |
| upload | go | 246.70 | 421.77 |
| upload | traefik | 244.85 | 415.20 |
| upload | caddy | 272.82 | 416.25 |
| upload | nginx | 257.26 | 696.41 |
| download | go | 256.41 | 550.26 |
| download | traefik | 274.06 | 541.62 |
| download | caddy | 273.02 | 540.57 |
| download | nginx | 463.07 | 1134.56 |
| events | go | 58.20 | 145.86 |
| events | traefik | 187.30 | 136.88 |
| events | caddy | 229.51 | 143.67 |
| events | nginx | 75.27 | 140.46 |
| churn | go | 195.19 | 36.52 |
| churn | traefik | 239.86 | 40.37 |
| churn | caddy | 259.77 | 39.31 |
| churn | nginx | 285.58 | 54.17 |
| tcp | go | 0.60 | 10.85 |
| tcp | traefik | 2.40 | 12.50 |
| tcp | nginx | 1.20 | 11.13 |
| udp | go | 1.63 | 6.82 |
| udp | traefik | FAIL | FAIL |
| udp | nginx | 1.28 | 8.31 |
| hold | go | 6.24 | 44.71 |
| hold | traefik | 9.55 | 34.71 |
| hold | nginx | 2.77 | 32.85 |
