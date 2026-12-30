# GoForj Ingress benchmarks

[Docker setup](README.md#serve-an-app) · [Deployment tests](#two-apps-on-one-host) · [All ten workloads](#complete-workload-sweep) · [Sustained traffic](#sustained-traffic) · [Reproduce](#run-the-comparison)

## Throughput

GoForj Ingress, Traefik 3.8.3, Caddy 2.11.9 and NGINX 1.30.9 ran one at a time on the same Linux host. Each proxy had two CPUs and the same backend. The client checked every response.

<picture>
  <source media="(max-width: 600px)" srcset="docs/images/throughput-compact.svg">
  <img src="docs/images/throughput.svg" alt="Verified requests per second for GoForj, Traefik, Caddy and NGINX. Open the results for exact rates and test conditions.">
</picture>

Rates, p99 latency and CPU time are medians. Peak memory is the highest sample. Each bar starts at zero and scales to the largest value in its column. [How to read the results](bench/README.md#interpret-the-numbers)

## Results

### Two apps on one host

In the [deployment test](bench/deploy/records/unified/report.md), clients verified **1,055,000 requests with zero misses or retries**. The GoForj CLI upgraded Shop, rejected an unhealthy release and rolled back while Ledger kept serving traffic on the same proxy. [Run this test](bench/deploy/README.md#run-it)

<!-- benchmarks:start -->

### Request latency and resource use

The mixed API test ran 128 clients. Each client made two GETs, a 4 KiB POST and a request for a missing resource.

<picture>
  <source media="(max-width: 600px)" srcset="docs/images/mixed-api-compact.svg">
  <img src="docs/images/mixed-api.svg" alt="Mixed API latency, CPU per request and peak memory. Exact values follow in the tables.">
</picture>

<details>
<summary>Redirect, API and HTTPS rates, latency, CPU and memory</summary>

The [featured run](bench/records/unified/report.md) used 4 trials of 7 seconds per proxy and alternated their order. The HTTPS test used 512 persistent HTTP/1.1 clients fetching 1 KiB replies over TLS 1.3. The redirect client verified the destination and status code (301 for Traefik, 308 for the others). [Compact rate table](docs/images/requests.svg) · [Before and after](bench/records/unified/comparison.md)

| Requests/s | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| Redirects, 64 clients | 422,712 | 147,098 | 149,813 | 405,795 |
| Mixed API, 128 clients | 138,047 | 57,337 | 41,999 | 136,550 |
| HTTPS, 512 clients | 112,104 | 50,309 | 38,327 | 116,646 |

| p99 latency (ms) | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| Redirects, 64 clients | 0.31 | 1.85 | 1.88 | 0.23 |
| Mixed API, 128 clients | 2.03 | 7.65 | 7.95 | 1.53 |
| HTTPS, 512 clients | 6.52 | 21.52 | 22.65 | 5.40 |

| CPU per request (µs) | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| Redirects, 64 clients | 4.71 | 13.51 | 13.20 | 4.91 |
| Mixed API, 128 clients | 14.42 | 34.67 | 47.31 | 14.60 |
| HTTPS, 512 clients | 17.79 | 39.52 | 51.72 | 17.13 |

| Peak memory (MiB) | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| Redirects, 64 clients | 8.45 | 46.86 | 25.28 | 5.91 |
| Mixed API, 128 clients | 23.96 | 98.57 | 50.05 | 13.59 |
| HTTPS, 512 clients | 46.67 | 311.33 | 132.36 | 31.10 |

</details>

### Complete workload sweep

The [Ingress build](https://github.com/goforj/ingress/commit/4c26a142a9e734eea9223e0cb42a8b32bdb4e0f3) passed 10 of 10 workloads in a [separate run](bench/observations/unified-workloads/report.md) with 2 trials per proxy. Bold marks the highest rate in each row. The last row counts connections that still responded after the idle interval.

<picture>
  <source media="(max-width: 600px)" srcset="docs/images/workloads-compact.svg">
  <img src="docs/images/workloads.svg" alt="Verified operations per second and idle connections for GoForj, Traefik, Caddy and NGINX across ten workloads.">
</picture>

N/A means stock Caddy lacks a TCP or UDP listener. FAIL means at least one trial failed verification.

<details>
<summary>Workload sizes, results and raw samples</summary>

| Operations/s | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| HTTPS, 1 KiB | 111,375 | 49,409 | 37,976 | 111,219 |
| Mixed API | 132,670 | 57,292 | 41,526 | 132,028 |
| Upload, 1 MiB | 2,979 | 3,023 | 2,889 | 2,074 |
| Download, 1 MiB | 2,475 | 2,441 | 2,451 | 1,245 |
| Event streams | 315 | 312 | 311 | 311 |
| Fresh TLS connections | 8,487 | 7,093 | 6,627 | 5,858 |
| HTTP redirects | 423,800 | 146,853 | 149,355 | 405,668 |
| TCP relay | 174,996 | 134,400 | N/A | 162,082 |
| UDP echoes | 236,526 | FAIL | N/A | 206,730 |
| Idle connections (count) | 10,000 | 10,000 | N/A | 10,000 |

[TCP and UDP by client count](bench/README.md#tcp-and-udp-by-client-count) · [Error counts](bench/observations/unified-workloads/report.md#total-errors) · [Samples](bench/observations/unified-workloads/samples.jsonl) · [CSV](bench/observations/unified-workloads/results.csv)

</details>

<!-- benchmarks:end -->

### Sustained traffic

In [15 minutes with all four proxies](bench/soaks/unified-15m/report.md), GoForj served **60,842 verified exchanges with zero traffic errors**. The driver completed 99.905% of its schedule. It skipped late starts. GoForj switched backends three times and renewed a short-lived certificate through a private issuer. Each proxy had one CPU and 256 MiB. The deployment test ran concurrently on the same host for part of this check.

<picture>
  <source media="(max-width: 600px)" srcset="bench/soaks/unified-15m/memory-compact.svg">
  <img src="bench/soaks/unified-15m/memory.svg" alt="Anonymous memory during 15 minutes of traffic for GoForj, Traefik, Caddy and NGINX. GoForj peaked at 9.96 MiB.">
</picture>

<details>
<summary>Historical 22-hour run before v0.3.0</summary>

These measurements come from earlier builds. The [original comparison](https://github.com/goforj/ingress/blob/89b36eb3ce7f74213a6f5c0c44c53c4c1952b616/BENCHMARKS.md) preserves their names and test conditions.

In [22 hours](bench/soaks/validated-22h/report.md), standard Go handled **5,356,611 exchanges with zero traffic errors**, switched backends 264 times and renewed a short-lived certificate 131 times through a private issuer.

<picture>
  <source media="(max-width: 600px)" srcset="docs/images/memory-compact.svg">
  <img src="docs/images/memory.svg" alt="Anonymous memory over 22 hours for both Go builds, Traefik, Caddy and NGINX. Standard Go peaked at 11.74 MiB.">
</picture>

All five proxies finished without traffic errors. The clients skipped scheduled requests when a previous reply ran late. Standard Go completed 99.952% of its schedule.

[Four-hour CLI test](bench/soaks/cli-55c7aad-4h/report.md) · [Earlier errors](bench/observations/initial-23h/report.md) · [Run a soak test](bench/README.md#run-a-soak-test)

</details>

## Run the comparison

Replace `docker@lab` with a [Linux Docker host](bench/README.md#set-up-the-lab). These commands repeat the featured workloads and save results for all four proxies in Markdown and CSV.

```sh
./bench/run --host docker@lab --cases http tls api --seconds 7 --repeat 4
./bench/run --host docker@lab --seconds 5 --repeat 2
```

[Improve a workload](bench/README.md#improve-a-workload) · [Benchmark guide](bench/README.md) · [Earlier experiments](bench/README.md#earlier-experiments)
