# Ingress soak test

**Completed with all checks passing.** 15 of 15 minutes from 2026-12-30 00:26 UTC on Linux x86_64, Docker 26.1.5+dfsg1.

These clients sent traffic at fixed rates. All four proxies ran concurrently, each with one CPU and 256 MiB. Stock Caddy skipped the raw TCP and UDP checks. Only GoForj exercised HTTP/2 route switches and short-lived ACME certificates. Totals reflect those differences.

| Metric | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| Verified exchanges | 60,842 | 59,943 | 50,961 | 59,991 |
| Verified share of schedule (%) | 99.905 | 99.905 | 99.924 | 99.985 |
| Traffic errors | 0 | 0 | 0 | 0 |
| Minutes with unexpected traffic | 0 | 0 | 0 | 0 |
| Failed certificate checks | 0 | N/A | N/A | N/A |
| Switches with both backends observed | 3 | N/A | N/A | N/A |
| Certificate expiry advances | 1 | N/A | N/A | N/A |
| Out-of-memory kills | 0 | 0 | 0 | 0 |
| API p99, median minute (ms) | 3.76 | 3.81 | 3.42 | 1.68 |
| API p99, worst minute (ms) | 4.60 | 4.88 | 4.06 | 3.14 |
| CPU use (% of one core) | 1.68 | 1.87 | 1.97 | 1.75 |
| Anonymous memory, first 7 min (MiB) | 9.63 | 32.38 | 16.14 | 4.73 |
| Anonymous memory, last 7 min (MiB) | 9.62 | 33.27 | 16.35 | 4.74 |
| Highest anonymous memory sample (MiB) | 9.96 | 36.43 | 16.56 | 4.74 |
| Highest total memory sample (MiB) | 12.08 | 40.93 | 18.91 | 5.81 |
| Most open TCP connections | 28 | 28 | 23 | 29 |
| Most UDP sockets | 4 | 3 | 1 | 4 |

Each five-minute cycle included a ten-second burst and an upstream switch on GoForj. A switch window must include both backend names. Each later minute must show only the selected name. A certificate renewal counts when the live certificate has a later expiry.

Memory and socket figures are minute samples. The opening and closing memory figures are medians. CPU includes management requests. API latency is the p99 of successful requests in each minute. The driver skips missed ticks when a reply runs late.

## Memory over time

<picture>
  <source media="(max-width: 600px)" srcset="memory-compact.svg">
  <img src="memory.svg" alt="Anonymous memory in MiB for all four proxies, sampled once per minute.">
</picture>

[Full timeline](memory.svg) · [Images and driver](plan.json) · [Minute samples](samples.jsonl.gz)
