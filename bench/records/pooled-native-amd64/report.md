# Ingress benchmark

Run 20261225T020010.851983Z at `b1c64564b8efe20acec24fc1420cf54f7c7ef717` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 5 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

Native Go image (pooled) `sha256:d85c6594030ae4f1bc210ceac76e95cf954b403ace76d27775579ed51cb50dec` against the pinned NGINX lab configuration. HTTP measures verified redirects to HTTPS.

## Go compared with NGINX

Rates count verified operations per second. Idle tests show connections verified after the wait. A positive rate difference favors Go.

| Workload | Go | NGINX | Rate difference | Go p99 ms | NGINX p99 ms | Go peak MiB | NGINX peak MiB |
|---|---:|---:|---:|---:|---:|---:|---:|
| tls | 109,756 | 114,287 | -4.0% | 6.82 | 5.50 | 45.7 | 31.4 |
| api | 128,873 | 137,136 | -6.0% | 2.21 | 1.50 | 21.5 | 13.7 |
| upload | 3,064 | 2,156 | +42.1% | 11.19 | 17.00 | 25.4 | 19.2 |
| download | 2,514 | 1,245 | +101.9% | 13.55 | 30.46 | 23.8 | 19.6 |
| events | 315 | 310 | +1.5% | 103.42 | 103.74 | 11.5 | 8.8 |
| churn | 8,343 | 5,842 | +42.8% | 3.86 | 3.42 | 16.4 | 7.9 |

## Trial medians

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| tls | go | 512 | 109,756 | 4.60 | 6.82 |  | 45.7 | 0 |
| tls | nginx | 512 | 114,287 | 4.45 | 5.50 |  | 31.4 | 0 |
| api | go | 128 | 128,873 | 0.96 | 2.21 |  | 21.5 | 0 |
| api | nginx | 128 | 137,136 | 0.91 | 1.50 |  | 13.7 | 0 |
| upload | go | 16 | 3,064 | 4.99 | 11.19 |  | 25.4 | 0 |
| upload | nginx | 16 | 2,156 | 6.71 | 17.00 |  | 19.2 | 0 |
| download | go | 16 | 2,514 | 6.17 | 13.55 |  | 23.8 | 0 |
| download | nginx | 16 | 1,245 | 11.74 | 30.46 |  | 19.6 | 0 |
| events | go | 32 | 315 | 101.64 | 103.42 | 2.90 | 11.5 | 0 |
| events | nginx | 32 | 310 | 101.95 | 103.74 | 3.08 | 8.8 | 0 |
| churn | go | 16 | 8,343 | 1.81 | 3.86 |  | 16.4 | 0 |
| churn | nginx | 16 | 5,842 | 2.70 | 3.42 |  | 7.9 | 0 |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tls | go | 7.05 | 11.09 |
| tls | nginx | 6.42 | 11.04 |
| api | go | 5.93 | 9.52 |
| api | nginx | 5.83 | 8.71 |
| upload | go | 229.40 | 421.89 |
| upload | nginx | 263.53 | 657.64 |
| download | go | 262.31 | 532.36 |
| download | nginx | 473.55 | 1123.99 |
| events | go | 58.82 | 146.36 |
| events | nginx | 67.47 | 152.73 |
| churn | go | 196.27 | 39.67 |
| churn | nginx | 284.44 | 55.62 |
