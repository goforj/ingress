# Ingress soak test

**Issues detected.** 1,380 of 1,380 minutes from 2026-12-25 16:51 UTC on Linux x86_64, Docker 26.1.5+dfsg1.

These clients sent traffic at fixed rates. All five proxies ran concurrently, each with one CPU and 256 MiB. Stock Caddy skipped the raw TCP and UDP checks. Only the Go images exercised HTTP/2 route switches and short-lived ACME certificates. Totals reflect those differences.

| Metric | GoForj native | GoForj pooled | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|---:|
| Verified exchanges | 5,599,814 | 5,600,103 | 5,517,055 | 4,689,337 | 5,516,422 |
| Verified share of schedule (%) | 99.947 | 99.952 | 99.947 | 99.943 | 99.935 |
| Traffic errors | 0 | 0 | 0 | 0 | 110 |
| Minutes with unexpected traffic | 0 | 0 | 0 | 0 | 0 |
| Failed certificate checks | 0 | 0 | N/A | N/A | N/A |
| Switches with both backends observed | 276 | 276 | N/A | N/A | N/A |
| Certificate expiry advances | 137 | 137 | N/A | N/A | N/A |
| Out-of-memory kills | 0 | 0 | 0 | 0 | 0 |
| API p99, median minute (ms) | 4.66 | 4.50 | 4.16 | 4.52 | 1.78 |
| API p99, worst minute (ms) | 6.15 | 6.16 | 6.27 | 5.58 | 3.66 |
| CPU use (% of one core) | 2.49 | 1.84 | 2.01 | 2.43 | 1.71 |
| Anonymous memory, first 60 min (MiB) | 11.22 | 10.23 | 34.14 | 17.35 | 4.77 |
| Anonymous memory, last 60 min (MiB) | 13.23 | 10.30 | 35.67 | 16.98 | 4.85 |
| Highest anonymous memory sample (MiB) | 17.51 | 14.74 | 39.73 | 18.79 | 5.07 |
| Highest total memory sample (MiB) | 19.88 | 15.17 | 44.34 | 20.72 | 6.25 |
| Most open TCP connections | 19 | 29 | 30 | 23 | 30 |
| Most UDP sockets | 4 | 5 | 3 | 1 | 4 |

Each five-minute cycle included a ten-second burst and an upstream switch on both Go images. A switch window must include both backend names. Each later minute must show only the selected name. A certificate renewal counts when the live certificate has a later expiry.

Memory and socket figures are minute samples. The opening and closing memory figures are medians. CPU includes management requests. API latency is the p99 of successful requests in each minute. The driver skips missed ticks when a reply runs late.

## Traffic errors

The load client recorded these errors. Check `first_error` in the minute samples before attributing a failure to a proxy.

| Target | Workload | Errors | First minute | Last minute |
|---|---|---:|---:|---:|
| NGINX | `api` | 88 | 61 | 1321 |
| NGINX | `events` | 22 | 61 | 1323 |

## Memory over time

<picture>
  <source media="(max-width: 600px)" srcset="memory-compact.svg">
  <img src="memory.svg" alt="Anonymous memory in MiB for all five proxies, sampled once per minute.">
</picture>

[Full timeline](memory.svg) · [Images and driver](plan.json) · [Minute samples](samples.jsonl.gz)
