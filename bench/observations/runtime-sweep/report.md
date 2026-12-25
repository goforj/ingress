# Ingress benchmark

Run 20261225T075544.835154Z at `b1e2031bffb86708e77b74694a4bef6e08fa0a3d` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 5 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others). Idle rows show verified connections after the wait. N/A marks raw TCP and UDP workloads unavailable in stock Caddy. **FAIL** marks failed verification. See the trial medians for counts and observed rates.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 114,208 | 49,876 | 37,738 | 114,331 |
| api | 135,861 | 57,406 | 41,991 | 134,223 |
| upload | 3,110 | 3,024 | 2,896 | 2,171 |
| download | 2,512 | 2,454 | 2,444 | 1,209 |
| events | 314 | 314 | 313 | 310 |
| churn | 8,296 | 6,948 | 6,553 | 5,833 |
| http | 429,032 | 147,353 | 148,203 | 408,355 |
| tcp | 178,606 | 135,229 | N/A | 164,481 |
| udp | 235,955 | FAIL | N/A | 203,456 |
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
| udp | 0 | 541 | N/A | 0 |
| hold | 0 | 0 | N/A | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 6.28 | 21.53 | 23.42 | 5.67 |
| api | 2.27 | 7.66 | 8.09 | 1.86 |
| upload | 10.92 | 11.05 | 11.57 | 15.26 |
| download | 13.50 | 12.32 | 12.51 | 35.88 |
| events | 103.53 | 104.88 | 105.47 | 103.87 |
| churn | 3.95 | 5.04 | 4.79 | 3.50 |
| http | 0.32 | 1.86 | 1.90 | 0.23 |
| tcp | 7.98 | 9.57 | N/A | 7.74 |
| udp | 3.69 | FAIL | N/A | 4.59 |
| hold | 52.22 | 83.59 | N/A | 58.31 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 34.70 | 277.37 | 132.89 | 31.40 |
| api | 17.28 | 109.04 | 50.58 | 14.19 |
| upload | 25.48 | 53.16 | 37.55 | 20.43 |
| download | 24.71 | 48.42 | 33.78 | 17.50 |
| events | 13.01 | 40.87 | 24.18 | 9.11 |
| churn | 14.92 | 45.27 | 23.76 | 8.03 |
| http | 8.80 | 44.09 | 25.27 | 5.77 |
| tcp | 31.61 | 114.24 | N/A | 31.79 |
| udp | 18.49 | FAIL | N/A | 12.84 |
| hold | 199.80 | 941.91 | N/A | 262.63 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 17.48 | 39.65 | 52.43 | 17.45 |
| api | 14.58 | 34.57 | 47.04 | 14.86 |
| upload | 640.71 | 659.89 | 689.23 | 915.87 |
| download | 795.29 | 813.80 | 815.52 | 1,645.71 |
| events | 201.51 | 317.72 | 378.78 | 213.45 |
| churn | 237.47 | 285.46 | 302.83 | 340.92 |
| http | 4.64 | 13.49 | 13.34 | 4.87 |
| tcp | 11.23 | 14.81 | N/A | 12.16 |
| udp | 8.45 | FAIL | N/A | 9.92 |
| hold | 41.38 | 46.58 | N/A | 34.05 |

## Proxy images

- GoForj: `sha256:f52692abdb27dabe78ed88c94bf7f4e7255ee3981e6a94474c572852d25fcfaa`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| tls | go | 512 | 114,208 | 4.45 | 6.28 |  | 34.7 | 0 |
| tls | traefik | 512 | 49,876 | 9.59 | 21.53 |  | 277.4 | 0 |
| tls | caddy | 512 | 37,738 | 12.19 | 23.42 |  | 132.9 | 0 |
| tls | nginx | 512 | 114,331 | 4.40 | 5.67 |  | 31.4 | 0 |
| api | go | 128 | 135,861 | 0.89 | 2.27 |  | 17.3 | 0 |
| api | traefik | 128 | 57,406 | 1.94 | 7.66 |  | 109.0 | 0 |
| api | caddy | 128 | 41,991 | 2.57 | 8.09 |  | 50.6 | 0 |
| api | nginx | 128 | 134,223 | 0.93 | 1.86 |  | 14.2 | 0 |
| upload | go | 16 | 3,110 | 4.93 | 10.92 |  | 25.5 | 0 |
| upload | traefik | 16 | 3,024 | 5.01 | 11.05 |  | 53.2 | 0 |
| upload | caddy | 16 | 2,896 | 5.27 | 11.57 |  | 37.6 | 0 |
| upload | nginx | 16 | 2,171 | 6.62 | 15.26 |  | 20.4 | 0 |
| download | go | 16 | 2,512 | 6.10 | 13.50 |  | 24.7 | 0 |
| download | traefik | 16 | 2,454 | 6.38 | 12.32 |  | 48.4 | 0 |
| download | caddy | 16 | 2,444 | 6.41 | 12.51 |  | 33.8 | 0 |
| download | nginx | 16 | 1,209 | 13.47 | 35.88 |  | 17.5 | 0 |
| events | go | 32 | 314 | 101.66 | 103.53 | 2.51 | 13.0 | 0 |
| events | traefik | 32 | 314 | 101.79 | 104.88 | 4.42 | 40.9 | 0 |
| events | caddy | 32 | 313 | 101.84 | 105.47 | 5.96 | 24.2 | 0 |
| events | nginx | 32 | 310 | 101.99 | 103.87 | 3.55 | 9.1 | 0 |
| churn | go | 16 | 8,296 | 1.82 | 3.95 |  | 14.9 | 0 |
| churn | traefik | 16 | 6,948 | 2.11 | 5.04 |  | 45.3 | 0 |
| churn | caddy | 16 | 6,553 | 2.27 | 4.79 |  | 23.8 | 0 |
| churn | nginx | 16 | 5,833 | 2.71 | 3.50 |  | 8.0 | 0 |
| http | go | 64 | 429,032 | 0.13 | 0.32 |  | 8.8 | 0 |
| http | traefik | 64 | 147,353 | 0.34 | 1.86 |  | 44.1 | 0 |
| http | caddy | 64 | 148,203 | 0.32 | 1.90 |  | 25.3 | 0 |
| http | nginx | 64 | 408,355 | 0.16 | 0.23 |  | 5.8 | 0 |
| tcp | go | 1000 | 178,606 | 5.45 | 7.98 |  | 31.6 | 0 |
| tcp | traefik | 1000 | 135,229 | 7.37 | 9.57 |  | 114.2 | 0 |
| tcp | nginx | 1000 | 164,481 | 6.17 | 7.74 |  | 31.8 | 0 |
| udp | go | 256 | 235,955 | 0.99 | 3.69 |  | 18.5 | 0 |
| udp | traefik | 256 | 214,695 | 1.07 | 2.30 |  | 104.2 | 541 FAIL |
| udp | nginx | 256 | 203,456 | 1.05 | 4.59 |  | 12.8 | 0 |
| hold | go | 10000 | idle | 40.87 | 52.22 |  | 199.8 | 0 |
| hold | traefik | 10000 | idle | 74.42 | 83.59 |  | 941.9 | 0 |
| hold | nginx | 10000 | idle | 47.59 | 58.31 |  | 262.6 | 0 |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tls | go | 6.66 | 10.82 |
| tls | traefik | 26.93 | 12.73 |
| tls | caddy | 39.07 | 13.36 |
| tls | nginx | 7.02 | 10.43 |
| api | go | 5.66 | 8.92 |
| api | traefik | 24.05 | 10.51 |
| api | caddy | 35.50 | 11.54 |
| api | nginx | 5.88 | 8.98 |
| upload | go | 222.68 | 418.03 |
| upload | traefik | 248.53 | 411.36 |
| upload | caddy | 278.52 | 410.71 |
| upload | nginx | 248.61 | 667.25 |
| download | go | 260.84 | 534.45 |
| download | traefik | 264.40 | 549.40 |
| download | caddy | 279.82 | 535.70 |
| download | nginx | 464.92 | 1180.79 |
| events | go | 54.84 | 146.68 |
| events | traefik | 184.91 | 132.81 |
| events | caddy | 223.13 | 155.65 |
| events | nginx | 74.14 | 139.31 |
| churn | go | 197.12 | 40.35 |
| churn | traefik | 245.03 | 40.44 |
| churn | caddy | 263.42 | 39.40 |
| churn | nginx | 285.20 | 55.72 |
| http | go | 0.87 | 3.77 |
| http | traefik | 9.29 | 4.20 |
| http | caddy | 9.31 | 4.03 |
| http | nginx | 1.22 | 3.65 |
| tcp | go | 0.70 | 10.53 |
| tcp | traefik | 2.55 | 12.26 |
| tcp | nginx | 1.29 | 10.86 |
| udp | go | 1.63 | 6.82 |
| udp | traefik | FAIL | FAIL |
| udp | nginx | 1.39 | 8.53 |
| hold | go | 9.21 | 32.17 |
| hold | traefik | 8.00 | 38.58 |
| hold | nginx | 3.41 | 30.64 |
