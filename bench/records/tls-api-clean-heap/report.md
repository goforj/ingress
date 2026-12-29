# Ingress benchmark

Run 20261225T062146.093729Z at `ab12beb3dad4e8bb3950b0a971b946031e9b6fd4`.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 1. Timed workloads run for 6 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**.

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 114,177 | 50,645 | 37,990 | 114,758 |
| api | 139,011 | 57,025 | 42,060 | 138,365 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 0 | 0 | 0 | 0 |
| api | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 6.23 | 21.16 | 23.33 | 5.48 |
| api | 2.09 | 7.68 | 7.84 | 1.55 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 40.39 | 261.09 | 122.04 | 31.01 |
| api | 24.72 | 89.76 | 45.41 | 13.33 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| tls | 17.52 | 39.25 | 52.12 | 17.41 |
| api | 14.25 | 34.73 | 47.23 | 14.41 |

## Proxy images

- GoForj: `sha256:a3cd7e5ad6d374fd452cc0780bb862d376eb75357e2d0cbdea8192d6cfbe8487`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| tls | go | 512 | 114,177 | 4.46 | 6.23 |  | 40.4 | 0 |
| tls | traefik | 512 | 50,645 | 9.55 | 21.16 |  | 261.1 | 0 |
| tls | caddy | 512 | 37,990 | 12.02 | 23.33 |  | 122.0 | 0 |
| tls | nginx | 512 | 114,758 | 4.39 | 5.48 |  | 31.0 | 0 |
| api | go | 128 | 139,011 | 0.88 | 2.09 |  | 24.7 | 0 |
| api | traefik | 128 | 57,025 | 1.95 | 7.68 |  | 89.8 | 0 |
| api | caddy | 128 | 42,060 | 2.61 | 7.84 |  | 45.4 | 0 |
| api | nginx | 128 | 138,365 | 0.93 | 1.55 |  | 13.3 | 0 |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| tls | go | 6.54 | 10.98 |
| tls | traefik | 26.86 | 12.38 |
| tls | caddy | 39.00 | 13.12 |
| tls | nginx | 7.02 | 10.38 |
| api | go | 5.34 | 8.91 |
| api | traefik | 23.85 | 10.89 |
| api | caddy | 35.73 | 11.50 |
| api | nginx | 5.56 | 8.85 |

## Go proxy profiles

Counters cover the timed interval after warmup, including profiling overhead. Linux syscr and syscw count read and write calls and omit some socket operations. Only Go runs with CPU sampling, so use an unprofiled run for throughput comparisons.

| Case | Trial | Allocs/op | B/op | GC cycles | GC CPU ms | Pause ms | syscr/op | syscw/op |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| tls | 1 | 0.03184 | 6.96 | 1 | 2.55 | 0.060 | 4.00 | 2.00 |
| api | 1 | 0.26027 | 9.52 | 2 | 1.98 | 0.074 | 4.00 | 2.00 |

### Go memory snapshot

The probe forces a GC about 250 ms into the run. Values are MiB and include profiling overhead. Heap spans include live objects. The runtime total includes heap spans, stacks and other Go memory (Sys minus HeapReleased). These numbers overlap and differ from container peak memory.

| Case | Trial | Live heap | Heap spans | Stacks | Runtime total |
|---|---:|---:|---:|---:|---:|
| tls | 1 | 11.18 | 13.51 | 4.88 | 30.25 |
| api | 1 | 4.57 | 6.01 | 1.81 | 15.81 |
