# GoForj Ingress benchmarks

[Docker setup](README.md#serve-an-app) · [Deployment tests](#two-apps-on-one-host) · [All ten workloads](#complete-workload-sweep) · [22-hour test](#sustained-traffic) · [Reproduce](#run-the-comparison)

## Throughput

The [pooled Go build](docs/docker.md#pooled-http11), Traefik 3.8.3, Caddy 2.11.9 and NGINX 1.30.9 ran one at a time on the same Linux host. Each proxy had two CPUs and the same backend. The client checked every response.

<picture>
  <source media="(max-width: 600px)" srcset="docs/images/throughput-compact.svg">
  <img src="docs/images/throughput.svg" alt="Requests per second for pooled GoForj, Traefik, Caddy and NGINX. GoForj led on redirects and mixed API requests. NGINX narrowly led on HTTPS.">
</picture>

Rates, p99 latency and CPU time are medians. Peak memory is the highest sample. Each bar starts at zero and scales to the largest value in its column. [How to read the results](bench/README.md#interpret-the-numbers)

## Results

<!-- benchmarks:start -->

### Two apps on one host

Standard Go served **2,711,000 requests with no misses or retries** across three tests. We deployed one app, rejected a release that failed to start and rolled back while a second app kept serving.

<details>
<summary>Missed requests during deployment, rising traffic and a slow upstream</summary>

The ramp reached 20,000 requests per second. The slow app held about 1,600 requests open. Misses include requests the client could not send.

| Image | Deploy | Ramp | Slow app |
|---|---:|---:|---:|
| Go native | 0 | 0 | 0 |
| Go pooled | 0 | 0 | 27,943 |
| Traefik | N/A | 0 | 556,603 |
| Caddy | N/A | 0 | 0 |
| NGINX | 4 | 63,957 | 0 |

N/A marks static routes. Traefik reached its 256 MiB memory limit in the slow test. NGINX used the v0.1.0 release.

In [follow-up tests](bench/observations/forj-deploy-856b4f73/report.md), the CLI selected standard Go on a fresh host and verified all 1,055,000 requests during deployment. The updated pooled build verified all 681,000 requests with the slow app. The table shows the original runs.

[Latency and memory](bench/observations/forj-deploy-7cd30aa/report.md) · [Run the test](bench/deploy/README.md)

</details>

### Mixed API and persistent HTTPS

With 128 API clients, pooled GoForj led on throughput and used the least CPU per request. NGINX had the lowest p99 latency and peak memory. Their persistent HTTPS rates were within 0.4% of each other.

<picture>
  <source media="(max-width: 600px)" srcset="docs/images/mixed-api-compact.svg">
  <img src="docs/images/mixed-api.svg" alt="Mixed API results for pooled GoForj, Traefik, Caddy and NGINX. Lower values are better. Exact values follow in the tables.">
</picture>

<details>
<summary>API and HTTPS rates, latency, CPU and memory</summary>

Each API client cycled through two GETs, a 4 KiB POST and a missing resource. The HTTPS test used 512 clients fetching 1 KiB responses over persistent TLS 1.3 connections. Both used HTTP/1.1. The [two 5-second trials](bench/records/tls-api-stable/report.md) reversed the proxy order. [Compact rate table](docs/images/requests.svg)

| Requests/s | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| Mixed API, 128 clients | 141,712 | 58,028 | 42,195 | 137,956 |
| HTTPS, 512 clients | 114,310 | 49,847 | 37,941 | 114,710 |

| p99 latency (ms) | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| Mixed API, 128 clients | 1.98 | 7.55 | 7.85 | 1.49 |
| HTTPS, 512 clients | 6.31 | 21.62 | 22.99 | 5.47 |

| CPU per request (µs) | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| Mixed API, 128 clients | 14.03 | 34.27 | 47.10 | 14.44 |
| HTTPS, 512 clients | 17.46 | 39.77 | 52.33 | 17.39 |

| Peak memory (MiB) | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| Mixed API, 128 clients | 18.11 | 106.01 | 43.54 | 13.22 |
| HTTPS, 512 clients | 36.62 | 269.89 | 122.04 | 31.10 |

</details>

### HTTP redirects with the pooled listener

NGINX led at [4 clients](bench/records/redirect-4-stable/comparison.md). GoForj led at [64 clients](bench/records/redirect-64-stable/comparison.md) and [512 clients](bench/records/redirect-512-stable/comparison.md).

![Verified HTTP redirects per second for each proxy at 4, 64 and 512 clients. Bold marks the highest rate.](docs/images/redirects.svg)

<details>
<summary>Redirect rates, latency, CPU and memory</summary>

The [redirect tests](bench/README.md#shared-redirect-workers) ran two four-second trials at four clients and four eight-second trials at each higher count. The client checked each destination and status code. Traefik returned 301 and the others returned 308.

| Redirects/s | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| [4 clients](bench/records/redirect-4-stable/comparison.md) | 227,886 | 133,122 | 138,854 | 271,614 |
| [64 clients](bench/records/redirect-64-stable/comparison.md) | 432,723 | 147,285 | 150,422 | 412,181 |
| [512 clients](bench/records/redirect-512-stable/comparison.md) | 449,360 | 133,623 | 151,975 | 402,276 |

| p99 latency (ms) | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| [4 clients](bench/records/redirect-4-stable/comparison.md) | 0.04 | 0.13 | 0.13 | 0.03 |
| [64 clients](bench/records/redirect-64-stable/comparison.md) | 0.30 | 1.85 | 1.87 | 0.20 |
| [512 clients](bench/records/redirect-512-stable/comparison.md) | 1.71 | 9.96 | 6.52 | 1.72 |

| CPU per request (µs) | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| [4 clients](bench/records/redirect-4-stable/comparison.md) | 7.16 | 14.67 | 13.99 | 5.74 |
| [64 clients](bench/records/redirect-64-stable/comparison.md) | 4.61 | 13.48 | 13.15 | 4.84 |
| [512 clients](bench/records/redirect-512-stable/comparison.md) | 4.44 | 14.89 | 13.07 | 4.96 |

| Peak memory (MiB) | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| [4 clients](bench/records/redirect-4-stable/comparison.md) | 7.44 | 38.57 | 23.72 | 5.14 |
| [64 clients](bench/records/redirect-64-stable/comparison.md) | 6.73 | 44.18 | 25.00 | 5.96 |
| [512 clients](bench/records/redirect-512-stable/comparison.md) | 12.25 | 64.01 | 38.27 | 9.60 |

</details>

### Complete workload sweep

The [pooled build](https://github.com/goforj/ingress/commit/486fccaabb65c4ecd4469b97a4a3f2bd06413183) passed 10 of 10 workloads in a [separate run](bench/observations/pooled-sweep-486fcca/report.md) with 4 trials per proxy. Bold marks the highest rate in each row. The last row counts connections that still responded after the idle interval.

<picture>
  <source media="(max-width: 600px)" srcset="docs/images/workloads-compact.svg">
  <img src="docs/images/workloads.svg" alt="Verified operations per second and idle connections for GoForj, Traefik, Caddy and NGINX across ten workloads.">
</picture>

N/A means stock Caddy lacks a TCP or UDP listener. FAIL means at least one trial failed verification.

<details>
<summary>Workload sizes, results and raw samples</summary>

| Operations/s | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| HTTPS, 1 KiB | 105,679 | 47,838 | 36,625 | 100,784 |
| Mixed API | 123,542 | 54,338 | 40,082 | 121,122 |
| Upload, 1 MiB | 2,867 | 2,815 | 2,685 | 1,897 |
| Download, 1 MiB | 2,300 | 2,284 | 2,283 | 1,160 |
| Event streams | 315 | 315 | 315 | 314 |
| Fresh TLS connections | 8,262 | 6,718 | 6,324 | 5,653 |
| HTTP redirects | 390,760 | 139,569 | 142,700 | 365,952 |
| TCP relay | 160,349 | 125,598 | N/A | 148,705 |
| UDP echoes | 211,941 | FAIL | N/A | 193,821 |
| Idle connections (count) | 10,000 | 10,000 | N/A | 10,000 |

[TCP and UDP by client count](bench/README.md#tcp-and-udp-by-client-count) · [Error counts](bench/observations/pooled-sweep-486fcca/report.md#total-errors) · [Samples](bench/observations/pooled-sweep-486fcca/samples.jsonl) · [CSV](bench/observations/pooled-sweep-486fcca/results.csv)

</details>

<details>
<summary>Standard and pooled Go with a supplied certificate</summary>

Both [Go builds](https://github.com/goforj/ingress/commit/5e4b50079f418e4969d5f5e1b693a10bdd039f21), Traefik, Caddy and NGINX served the same PEM certificate. The measurements exclude issuance and renewal.

| Median rate | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| HTTPS requests/s, standard | 57,570 | 50,093 | 38,166 | 115,717 |
| HTTPS requests/s, pooled | 114,714 | 49,823 | 37,681 | 114,676 |
| New TLS connections/s, standard | 7,516 | 6,621 | 6,442 | 5,887 |
| New TLS connections/s, pooled | 8,066 | 6,654 | 6,446 | 5,901 |

The tests reused 512 connections for 5 seconds or opened 15,000 new connections with 16 clients. Each proxy passed 2 trials per workload.

[Standard results](bench/records/certmagic-native/report.md) · [Pooled results](bench/records/certmagic-pooled/report.md) · [Latency, CPU and memory comparison](bench/records/certmagic-pooled/comparison.md)

</details>

<!-- benchmarks:end -->

### Sustained traffic

In [22 hours](bench/soaks/validated-22h/report.md), standard Go handled **5,356,611 exchanges with zero traffic errors**, switched backends 264 times and renewed a short-lived certificate 131 times through a private issuer.

<picture>
  <source media="(max-width: 600px)" srcset="docs/images/memory-compact.svg">
  <img src="docs/images/memory.svg" alt="Anonymous memory over 22 hours for both Go builds, Traefik, Caddy and NGINX. Standard Go peaked at 11.74 MiB.">
</picture>

All five proxies finished without traffic errors. The clients skipped scheduled requests when a previous reply ran late. Standard Go completed 99.952% of its schedule.

[Four-hour CLI test](bench/soaks/cli-55c7aad-4h/report.md) · [Earlier errors](bench/observations/initial-23h/report.md) · [Run a soak test](bench/README.md#run-a-soak-test)

## Run the comparison

Replace `docker@lab` with a [Linux Docker host](bench/README.md#set-up-the-lab). These commands repeat the featured workloads and save results for all four proxies in Markdown and CSV.

```sh
./bench/run --host docker@lab --pooled --cases http --clients 512 --seconds 8 --repeat 4
./bench/run --host docker@lab --pooled --cases tls api --seconds 5 --repeat 2
./bench/run --host docker@lab --pooled --seconds 7 --repeat 4 \
  --cases tls api upload download events churn http tcp udp hold
```

[Improve a workload](bench/README.md#improve-a-workload) · [Benchmark guide](bench/README.md) · [Earlier experiments](bench/README.md#earlier-experiments)
