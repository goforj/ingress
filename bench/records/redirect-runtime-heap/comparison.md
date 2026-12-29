# Ingress benchmark

Run 20261225T072931.061154Z at `b1e2031bffb86708e77b74694a4bef6e08fa0a3d` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 1. Timed workloads run for 4 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 458,753 | 132,802 | 150,832 | 404,528 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 1.71 | 10.09 | 6.75 | 1.75 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 16.12 | 63.11 | 38.48 | 9.07 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 4.34 | 14.99 | 13.15 | 4.94 |

## Proxy images

- GoForj: `sha256:b543f4019b5d4d8bca6594f389c93b55f788a3f95b37b3e88fba4ac770733253`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

Changes compare each proxy to its own results from 20261225T060906.676428Z. Lower p99 and peak memory are better.

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors | Rate change | p99 change | Peak change |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| http | go | 512 | 458,753 | 1.10 | 1.71 |  | 16.1 | 0 | +18.5% | -7.4% | -23.3% |
| http | traefik | 512 | 132,802 | 3.33 | 10.09 |  | 63.1 | 0 | -0.1% | +0.5% | -0.0% |
| http | caddy | 512 | 150,832 | 3.21 | 6.75 |  | 38.5 | 0 | -0.3% | +1.5% | -1.3% |
| http | nginx | 512 | 404,528 | 1.20 | 1.75 |  | 9.1 | 0 | +0.3% | -6.3% | -2.7% |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 0.71 | 3.63 |
| http | traefik | 10.73 | 4.26 |
| http | caddy | 8.92 | 4.23 |
| http | nginx | 1.22 | 3.73 |

## Go proxy profiles

Counters cover the timed interval after warmup, including profiling overhead. Linux syscr and syscw count read and write calls and omit some socket operations. Only Go runs with CPU sampling, so use an unprofiled run for throughput comparisons.

| Run | Case | Trial | Allocs/op | B/op | GC cycles | GC CPU ms | Pause ms | syscr/op | syscw/op |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Baseline | http | 1 | 0.00868 | 2.89 | 2 | 2.27 | 0.088 | 1.00 | 1.00 |
| Current | http | 1 | 0.00083 | 0.63 | 1 | 0.61 | 0.091 | 1.00 | 1.00 |

### Go memory snapshot

The probe forces a GC about 250 ms into the run. Values are MiB and include profiling overhead. Heap spans include live objects. The runtime total includes heap spans, stacks and other Go memory (Sys minus HeapReleased). These numbers overlap and differ from container peak memory.

| Run | Case | Trial | Live heap | Heap spans | Stacks | Runtime total |
|---|---|---:|---:|---:|---:|---:|
| Baseline | http | 1 | 5.23 | 6.08 | 3.06 | 14.39 |
| Current | http | 1 | 1.81 | 2.73 | 1.00 | 9.30 |
