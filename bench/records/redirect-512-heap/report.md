# Ingress benchmark

Run 20261225T060906.676428Z at `b65876b8ef89b00d9bfd05a685bfa1ade3040f4d` with local changes.
x86_64, 20 host CPUs, Docker 26.1.5+dfsg1. Each proxy uses two CPUs.
Trials per proxy: 1. Timed workloads run for 4 s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.

GoForj build: **pooled**. HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).

## Verified operations per second

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 387,172 | 132,890 | 151,279 | 403,178 |

## Total errors

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 0 | 0 | 0 | 0 |

## p99 latency in milliseconds

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 1.84 | 10.04 | 6.65 | 1.87 |

## Peak memory in MiB

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 21.01 | 63.13 | 38.98 | 9.33 |

## CPU microseconds per verified operation

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| http | 5.17 | 14.94 | 13.14 | 4.95 |

## Proxy images

- GoForj: `sha256:a3cd7e5ad6d374fd452cc0780bb862d376eb75357e2d0cbdea8192d6cfbe8487`
- Traefik: `traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09`
- Caddy: `caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0`
- NGINX: `nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce`

## Trial medians

| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| http | go | 512 | 387,172 | 1.32 | 1.84 |  | 21.0 | 0 |
| http | traefik | 512 | 132,890 | 3.33 | 10.04 |  | 63.1 | 0 |
| http | caddy | 512 | 151,279 | 3.19 | 6.65 |  | 39.0 | 0 |
| http | nginx | 512 | 403,178 | 1.22 | 1.87 |  | 9.3 | 0 |

## Proxy CPU per verified operation

Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.

| Workload | Proxy | User µs | Kernel µs |
|---|---|---:|---:|
| http | go | 1.68 | 3.49 |
| http | traefik | 10.35 | 4.60 |
| http | caddy | 8.99 | 4.15 |
| http | nginx | 1.30 | 3.65 |

## Go proxy profiles

Counters cover the timed interval after warmup, including profiling overhead. Linux syscr and syscw count read and write calls and omit some socket operations. Only Go runs with CPU sampling, so use an unprofiled run for throughput comparisons.

| Case | Trial | Allocs/op | B/op | GC cycles | GC CPU ms | Pause ms | syscr/op | syscw/op |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| http | 1 | 0.00868 | 2.89 | 2 | 2.27 | 0.088 | 1.00 | 1.00 |

### Go memory snapshot

The probe forces a GC about 250 ms into the run. Values are MiB and include profiling overhead. Heap spans include live objects. The runtime total includes heap spans, stacks and other Go memory (Sys minus HeapReleased). These numbers overlap and differ from container peak memory.

| Case | Trial | Live heap | Heap spans | Stacks | Runtime total |
|---|---:|---:|---:|---:|---:|
| http | 1 | 5.23 | 6.08 | 3.06 | 14.39 |
