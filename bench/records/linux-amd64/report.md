# Ingress benchmark

Run 20261224T234919.822673Z at `f0bbdf27f180317364ac88141a11798f57d5f51b`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 10 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

## Go compared with NGINX

Rates count verified operations per second. Idle tests show connections verified after the wait. A positive rate difference favors Go.

| Workload | Go | NGINX | Rate difference | Go p99 ms | NGINX p99 ms | Go peak MiB | NGINX peak MiB |
|---|---:|---:|---:|---:|---:|---:|---:|
| tls | 119,590 | 111,530 | +7.2% | 6.02 | 5.95 | 45.1 | 32.0 |
| http | 160,699 | 170,474 | -5.7% | 1.03 | 1.00 | 15.9 | 7.9 |
| api | 131,718 | 128,715 | +2.3% | 2.41 | 2.21 | 23.9 | 14.4 |
| upload | 3,145 | 2,078 | +51.4% | 10.74 | 20.59 | 28.0 | 20.3 |
| download | 908 | 1,291 | -29.7% | 36.07 | 28.58 | 23.7 | 19.2 |
| events | 315 | 314 | +0.3% | 103.48 | 103.98 | 13.4 | 9.4 |
| churn | 8,434 | 5,828 | +44.7% | 3.75 | 3.35 | 16.3 | 7.8 |
| tcp | 138,973 | 162,481 | -14.5% | 9.13 | 8.20 | 36.8 | 31.8 |
| udp | 246,036 | 201,987 | +21.8% | 4.10 | 4.48 | 27.7 | 13.1 |
| hold | 10,000 | 10,000 |  | 68.64 | 62.39 | 264.2 | 279.5 |

## Trial medians

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| tls | go | 512 | 119,590 | 4.25 | 6.02 |  | 45.1 | 0 |
| tls | nginx | 512 | 111,530 | 4.56 | 5.95 |  | 32.0 | 0 |
| http | go | 64 | 160,699 | 0.38 | 1.03 |  | 15.9 | 0 |
| http | nginx | 64 | 170,474 | 0.37 | 1.00 |  | 7.9 | 0 |
| api | go | 128 | 131,718 | 0.92 | 2.41 |  | 23.9 | 0 |
| api | nginx | 128 | 128,715 | 0.94 | 2.21 |  | 14.4 | 0 |
| upload | go | 16 | 3,145 | 4.87 | 10.74 |  | 28.0 | 0 |
| upload | nginx | 16 | 2,078 | 6.70 | 20.59 |  | 20.3 | 0 |
| download | go | 16 | 908 | 17.37 | 36.07 |  | 23.7 | 0 |
| download | nginx | 16 | 1,291 | 11.32 | 28.58 |  | 19.2 | 0 |
| events | go | 32 | 315 | 101.62 | 103.48 | 2.38 | 13.4 | 0 |
| events | nginx | 32 | 314 | 101.89 | 103.98 | 3.96 | 9.4 | 0 |
| churn | go | 16 | 8,434 | 1.80 | 3.75 |  | 16.3 | 0 |
| churn | nginx | 16 | 5,828 | 2.72 | 3.35 |  | 7.8 | 0 |
| tcp | go | 1000 | 138,973 | 7.19 | 9.13 |  | 36.8 | 0 |
| tcp | nginx | 1000 | 162,481 | 5.99 | 8.20 |  | 31.8 | 0 |
| udp | go | 256 | 246,036 | 0.84 | 4.10 |  | 27.7 | 0 |
| udp | nginx | 256 | 201,987 | 1.02 | 4.48 |  | 13.1 | 0 |
| hold | go | 10000 | idle | 56.08 | 68.64 |  | 264.2 | 0 |
| hold | nginx | 10000 | idle | 50.21 | 62.39 |  | 279.5 | 0 |
