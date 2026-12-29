# Ingress soak test

**Completed with all checks passing.** 6 of 6 minutes from 2026-12-29 02:43 UTC on Linux x86_64, Docker 26.1.5+dfsg1.

These clients sent traffic at fixed rates. All five proxies ran concurrently, each with one CPU and 256 MiB. Stock Caddy skipped the raw TCP and UDP checks. Only the Go images exercised HTTP/2 route switches and short-lived ACME certificates. Totals reflect those differences.

| Metric | GoForj native | GoForj pooled | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|---:|
| Verified exchanges | 26,885 | 26,894 | 26,535 | 22,937 | 26,551 |
| Verified share of schedule (%) | 99.870 | 99.903 | 99.906 | 99.900 | 99.966 |
| Traffic errors | 0 | 0 | 0 | 0 | 0 |
| Minutes with unexpected traffic | 0 | 0 | 0 | 0 | 0 |
| Failed certificate checks | 0 | 0 | N/A | N/A | N/A |
| Switches with both backends observed | 2 | 2 | N/A | N/A | N/A |
| Certificate expiry advances | 2 | 2 | N/A | N/A | N/A |
| Out-of-memory kills | 0 | 0 | 0 | 0 | 0 |
| API p99, median minute (ms) | 3.35 | 2.65 | 3.53 | 3.35 | 2.20 |
| API p99, worst minute (ms) | 4.16 | 2.82 | 4.32 | 3.74 | 2.41 |
| CPU use (% of one core) | 2.51 | 1.89 | 2.24 | 2.38 | 1.90 |
| Anonymous memory, first 3 min (MiB) | 9.75 | 12.18 | 31.19 | 14.46 | 4.79 |
| Anonymous memory, last 3 min (MiB) | 9.77 | 12.14 | 31.25 | 14.46 | 4.79 |
| Highest anonymous memory sample (MiB) | 9.98 | 12.19 | 34.52 | 16.39 | 4.79 |
| Highest total memory sample (MiB) | 11.86 | 13.46 | 36.71 | 17.66 | 5.83 |
| Most open TCP connections | 16 | 28 | 25 | 23 | 25 |
| Most UDP sockets | 4 | 4 | 3 | 1 | 4 |

Each five-minute cycle included a ten-second burst and an upstream switch on both Go images. A switch window must include both backend names. Each later minute must show only the selected name. A certificate renewal counts when the live certificate has a later expiry.

Memory and socket figures are minute samples. The opening and closing memory figures are medians. CPU includes management requests. API latency is the p99 of successful requests in each minute. The driver skips missed ticks when a reply runs late.

## Memory over time

<picture>
  <source media="(max-width: 600px)" srcset="memory-compact.svg">
  <img src="memory.svg" alt="Anonymous memory in MiB for all five proxies, sampled once per minute.">
</picture>

[Full timeline](memory.svg) · [Images and driver](plan.json) · [Minute samples](samples.jsonl.gz)
