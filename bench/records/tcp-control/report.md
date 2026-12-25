# Ingress benchmark

Run 20261225T003319.370600Z at `8197a741174ef9dd57e9882b17af6027595e7c37`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 1. Timed workloads run for 5 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

## Go compared with NGINX

Rates count verified operations per second. Idle tests show connections verified after the wait. A positive rate difference favors Go.

| Workload | Go | NGINX | Rate difference | Go p99 ms | NGINX p99 ms | Go peak MiB | NGINX peak MiB |
|---|---:|---:|---:|---:|---:|---:|---:|
| hold50k | 50,000 | 50,000 |  | 339.80 | 321.64 | 1277.0 | 1372.1 |
| tcp | 127,689 | 145,676 | -12.3% | 10.48 | 9.51 | 34.4 | 32.0 |

## Trial medians

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| hold50k | go | 50000 | idle | 296.76 | 339.80 |  | 1277.0 | 0 |
| hold50k | nginx | 50000 | idle | 274.02 | 321.64 |  | 1372.1 | 0 |
| tcp | go | 1000 | 127,689 | 7.76 | 10.48 |  | 34.4 | 0 |
| tcp | nginx | 1000 | 145,676 | 6.67 | 9.51 |  | 32.0 | 0 |
