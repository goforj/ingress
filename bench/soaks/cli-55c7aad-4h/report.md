# Ingress soak test

**Completed with all checks passing.** 240 of 240 minutes from 2026-12-26 01:39 UTC on Linux x86_64, Docker 26.1.5+dfsg1.

These clients sent traffic at fixed rates. All five proxies ran concurrently, each with one CPU and 256 MiB. Stock Caddy skipped the raw TCP and UDP checks. Only the Go images exercised HTTP/2 route switches and short-lived ACME certificates. Totals reflect those differences.

| Metric | GoForj native | GoForj pooled | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|---:|
| Verified exchanges | 973,871 | 973,931 | 959,614 | 815,570 | 959,503 |
| Verified share of schedule (%) | 99.946 | 99.952 | 99.960 | 99.947 | 99.948 |
| Traffic errors | 0 | 0 | 0 | 0 | 0 |
| Minutes with unexpected traffic | 0 | 0 | 0 | 0 | 0 |
| Failed certificate checks | 0 | 0 | N/A | N/A | N/A |
| Switches with both backends observed | 48 | 48 | N/A | N/A | N/A |
| Certificate expiry advances | 23 | 23 | N/A | N/A | N/A |
| Out-of-memory kills | 0 | 0 | 0 | 0 | 0 |
| API p99, median minute (ms) | 4.91 | 4.59 | 4.58 | 4.65 | 1.78 |
| API p99, worst minute (ms) | 6.19 | 5.89 | 5.18 | 5.42 | 2.30 |
| CPU use (% of one core) | 2.60 | 1.87 | 2.22 | 2.40 | 1.50 |
| Anonymous memory, first 60 min (MiB) | 10.86 | 10.73 | 34.62 | 17.00 | 4.76 |
| Anonymous memory, last 60 min (MiB) | 11.20 | 10.68 | 34.98 | 17.36 | 4.81 |
| Highest anonymous memory sample (MiB) | 11.77 | 13.63 | 37.73 | 18.64 | 4.94 |
| Highest total memory sample (MiB) | 14.36 | 15.23 | 42.61 | 20.27 | 6.26 |
| Most open TCP connections | 18 | 29 | 25 | 23 | 25 |
| Most UDP sockets | 4 | 4 | 3 | 1 | 4 |

Each five-minute cycle included a ten-second burst and an upstream switch on both Go images. A switch window must include both backend names. Each later minute must show only the selected name. A certificate renewal counts when the live certificate has a later expiry.

Memory and socket figures are minute samples. The opening and closing memory figures are medians. CPU includes management requests. API latency is the p99 of successful requests in each minute. The driver skips missed ticks when a reply runs late.

## Memory over time

<picture>
  <source media="(max-width: 600px)" srcset="memory-compact.svg">
  <img src="memory.svg" alt="Anonymous memory in MiB for all five proxies, sampled once per minute.">
</picture>

[Full timeline](memory.svg) · [Images and driver](plan.json) · [Minute samples](samples.jsonl.gz)
