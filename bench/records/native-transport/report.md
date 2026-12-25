# Ingress benchmark

Run 20261225T022309.900399Z at `d739ff8fbb121d8fcdd8d3e15c489257c4467973`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 2. Timed workloads run for 5 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

Native Go image (standard) `sha256:4e36e43c52088dc465503a254b4092c47ece0c53520f704f0a0c46542efa4eeb` against the pinned NGINX lab configuration. HTTP measures verified redirects to HTTPS.

## Go compared with NGINX

Rates count verified operations per second. Idle tests show connections verified after the wait. A positive rate difference favors Go.

| Workload | Go | NGINX | Rate difference | Go p99 ms | NGINX p99 ms | Go peak MiB | NGINX peak MiB |
|---|---:|---:|---:|---:|---:|---:|---:|
| http | 219,136 | 410,492 | -46.6% | 0.86 | 0.21 | 13.5 | 6.0 |
| tcp | 172,727 | 161,082 | +7.2% | 8.46 | 7.78 | 31.4 | 31.7 |
| hold | 10,000 | 10,000 |  | 55.15 | 61.99 | 204.5 | 261.6 |
| udp | 234,733 | 188,367 | +24.6% | 3.45 | 4.70 | 15.9 | 12.9 |

## Trial medians

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| http | go | 64 | 219,136 | 0.25 | 0.86 |  | 13.5 | 0 |
| http | nginx | 64 | 410,492 | 0.15 | 0.21 |  | 6.0 | 0 |
| tcp | go | 1000 | 172,727 | 5.65 | 8.46 |  | 31.4 | 0 |
| tcp | nginx | 1000 | 161,082 | 6.32 | 7.78 |  | 31.7 | 0 |
| hold | go | 10000 | idle | 44.39 | 55.15 |  | 204.5 | 0 |
| hold | nginx | 10000 | idle | 50.31 | 61.99 |  | 261.6 | 0 |
| udp | go | 256 | 234,733 | 0.99 | 3.45 |  | 15.9 | 0 |
| udp | nginx | 256 | 188,367 | 1.05 | 4.70 |  | 12.9 | 0 |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 5.01 | 4.04 |
| http | nginx | 1.12 | 3.74 |
| tcp | go | 0.59 | 11.01 |
| tcp | nginx | 1.30 | 11.12 |
| hold | go | 7.51 | 35.39 |
| hold | nginx | 3.37 | 31.41 |
| udp | go | 1.65 | 6.86 |
| udp | nginx | 1.46 | 9.14 |
