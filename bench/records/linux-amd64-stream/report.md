# Ingress benchmark

Run 20261224T235900.420895Z at `4f71053fdaab3ee3e70b5abd46841f32622e9d30`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 10 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

## Go compared with NGINX

Rates count verified operations per second. Idle tests show connections verified after the wait. A positive rate difference favors Go.

| Workload | Go | NGINX | Rate difference | Go p99 ms | NGINX p99 ms | Go peak MiB | NGINX peak MiB |
|---|---:|---:|---:|---:|---:|---:|---:|
| tls | 116,317 | 111,610 | +4.2% | 6.25 | 5.88 | 45.2 | 31.6 |
| http | 158,621 | 171,325 | -7.4% | 1.03 | 0.99 | 17.0 | 7.7 |
| api | 132,168 | 129,877 | +1.8% | 2.29 | 1.95 | 23.9 | 14.1 |
| upload | 3,158 | 2,192 | +44.0% | 10.71 | 13.61 | 27.9 | 20.0 |
| download | 2,520 | 1,302 | +93.5% | 13.48 | 29.95 | 27.5 | 19.9 |
| events | 315 | 313 | +0.4% | 103.50 | 103.80 | 12.4 | 9.0 |
| churn | 8,395 | 5,877 | +42.9% | 3.80 | 3.26 | 16.3 | 8.0 |
| tcp | 138,235 | 162,507 | -14.9% | 9.28 | 7.98 | 36.7 | 32.0 |
| udp | 231,779 | 203,417 | +13.9% | 4.63 | 4.58 | 27.7 | 12.5 |
| hold | 10,000 | 10,000 |  | 76.08 | 63.71 | 263.4 | 284.7 |

## Trial medians

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| tls | go | 512 | 116,317 | 4.36 | 6.25 |  | 45.2 | 0 |
| tls | nginx | 512 | 111,610 | 4.52 | 5.88 |  | 31.6 | 0 |
| http | go | 64 | 158,621 | 0.38 | 1.03 |  | 17.0 | 0 |
| http | nginx | 64 | 171,325 | 0.35 | 0.99 |  | 7.7 | 0 |
| api | go | 128 | 132,168 | 0.93 | 2.29 |  | 23.9 | 0 |
| api | nginx | 128 | 129,877 | 0.97 | 1.95 |  | 14.1 | 0 |
| upload | go | 16 | 3,158 | 4.84 | 10.71 |  | 27.9 | 0 |
| upload | nginx | 16 | 2,192 | 6.87 | 13.61 |  | 20.0 | 0 |
| download | go | 16 | 2,520 | 6.13 | 13.48 |  | 27.5 | 0 |
| download | nginx | 16 | 1,302 | 11.75 | 29.95 |  | 19.9 | 0 |
| events | go | 32 | 315 | 101.61 | 103.50 | 2.56 | 12.4 | 0 |
| events | nginx | 32 | 313 | 102.01 | 103.80 | 3.59 | 9.0 | 0 |
| churn | go | 16 | 8,395 | 1.81 | 3.80 |  | 16.3 | 0 |
| churn | nginx | 16 | 5,877 | 2.70 | 3.26 |  | 8.0 | 0 |
| tcp | go | 1000 | 138,235 | 7.22 | 9.28 |  | 36.7 | 0 |
| tcp | nginx | 1000 | 162,507 | 6.09 | 7.98 |  | 32.0 | 0 |
| udp | go | 256 | 231,779 | 0.88 | 4.63 |  | 27.7 | 0 |
| udp | nginx | 256 | 203,417 | 1.03 | 4.58 |  | 12.5 | 0 |
| hold | go | 10000 | idle | 62.82 | 76.08 |  | 263.4 | 0 |
| hold | nginx | 10000 | idle | 48.72 | 63.71 |  | 284.7 | 0 |
