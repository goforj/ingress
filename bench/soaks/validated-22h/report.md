# Ingress soak test

**Completed with all checks passing.** 1,320 of 1,320 minutes from 2026-12-25 17:59 UTC on Linux x86_64, Docker 26.1.5+dfsg1.

These clients sent traffic at fixed rates. All five proxies ran concurrently, each with one CPU and 256 MiB. Stock Caddy skipped the raw TCP and UDP checks. Only the Go images exercised HTTP/2 route switches and short-lived ACME certificates. Totals reflect those differences.

| Metric | GoForj native | GoForj pooled | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|---:|
| Verified exchanges | 5,356,611 | 5,356,596 | 5,277,325 | 4,485,120 | 5,277,359 |
| Verified share of schedule (%) | 99.952 | 99.951 | 99.949 | 99.936 | 99.950 |
| Traffic errors | 0 | 0 | 0 | 0 | 0 |
| Minutes with unexpected traffic | 0 | 0 | 0 | 0 | 0 |
| Failed certificate checks | 0 | 0 | N/A | N/A | N/A |
| Switches with both backends observed | 264 | 264 | N/A | N/A | N/A |
| Certificate expiry advances | 131 | 131 | N/A | N/A | N/A |
| Out-of-memory kills | 0 | 0 | 0 | 0 | 0 |
| API p99, median minute (ms) | 4.78 | 3.86 | 4.55 | 4.44 | 1.41 |
| API p99, worst minute (ms) | 6.08 | 5.04 | 5.38 | 5.25 | 2.25 |
| CPU use (% of one core) | 2.45 | 1.78 | 2.19 | 2.37 | 1.33 |
| Anonymous memory, first 60 min (MiB) | 11.05 | 10.67 | 34.58 | 16.87 | 4.80 |
| Anonymous memory, last 60 min (MiB) | 11.25 | 10.97 | 34.79 | 17.01 | 4.86 |
| Highest anonymous memory sample (MiB) | 11.74 | 14.45 | 37.71 | 18.68 | 5.08 |
| Highest total memory sample (MiB) | 14.16 | 16.54 | 43.10 | 20.62 | 6.31 |
| Most open TCP connections | 19 | 33 | 25 | 23 | 27 |
| Most UDP sockets | 6 | 4 | 3 | 1 | 4 |

Each five-minute cycle included a ten-second burst and an upstream switch on both Go images. A switch window must include both backend names. Each later minute must show only the selected name. A certificate renewal counts when the live certificate has a later expiry.

Memory and socket figures are minute samples. The opening and closing memory figures are medians. CPU includes management requests. API latency is the p99 of successful requests in each minute. The driver skips missed ticks when a reply runs late.

## Memory over time

<picture>
  <source media="(max-width: 600px)" srcset="memory-compact.svg">
  <img src="memory.svg" alt="Anonymous memory in MiB for all five proxies, sampled once per minute.">
</picture>

[Full timeline](memory.svg) · [Images and driver](plan.json) · [Minute samples](samples.jsonl.gz)
