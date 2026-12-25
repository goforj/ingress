# Ingress benchmark

Run 20261225T003709.174933Z at `5fb1b4a9bb1fdf99936f1b22fd51d7752e000150`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 1. Timed workloads run for 5 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

## Go compared with NGINX

Rates count verified operations per second. Idle tests show connections verified after the wait. A positive rate difference favors Go.

| Workload | Go | NGINX | Rate difference | Go p99 ms | NGINX p99 ms | Go peak MiB | NGINX peak MiB |
|---|---:|---:|---:|---:|---:|---:|---:|
| hold50k | 50,000 | 50,000 |  | 355.50 | 318.67 | 1012.2 | 1375.7 |
| tcp | 127,968 | 146,869 | -12.9% | 10.77 | 9.62 | 33.3 | 31.8 |

## Trial medians

Changes compare each proxy to its own results from 20261225T003319.370600Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| hold50k | go | 50000 | idle | 301.24 | 355.50 |  | 1012.2 | 0 |  | +4.6% | -20.7% |
| hold50k | nginx | 50000 | idle | 267.56 | 318.67 |  | 1375.7 | 0 |  | -0.9% | +0.3% |
| tcp | go | 1000 | 127,968 | 7.72 | 10.77 |  | 33.3 | 0 | +0.2% | +2.8% | -3.2% |
| tcp | nginx | 1000 | 146,869 | 6.67 | 9.62 |  | 31.8 | 0 | +0.8% | +1.2% | -0.6% |
