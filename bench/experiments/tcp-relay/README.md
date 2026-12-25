# TCP forwarding on Linux

We kept the shared Linux workers. At 1,000 clients they forwarded 25% more responses per second than the portable relay and used 20% less CPU per response. The portable relay won at four clients. Splitting connections between the two approaches helped at four and lost throughput at five, eight and sixteen.

## What changed

- **Shared** is the [existing Linux relay](../../../internal/transport/stream_linux.go). It assigns TCP connections to shared workers that wait for ready sockets with `epoll`. Backpressure, large transfers and half-closes move a connection to the portable relay.
- **Portable** runs [two independent copy loops](../../../internal/transport/relay.go) per connection. The [portable patch](portable.patch) takes this path from the first byte.
- **Split** reserves [two portable slots per worker](bounded.patch) in one pool. On the two-CPU test host the first four simultaneous connections took the portable path. The remaining connections started on shared workers.

## Verified responses per second

Each row shows the median of four seven-second trials per supported proxy. Each client waited for a complete 1 KiB HTTP response over raw TCP before sending another request. The runner alternated proxy order on one Linux amd64 host with two CPUs per proxy. Two low-rate proxy tests and one deployment test ran in the background. Stock Caddy has no raw TCP listener.

| TCP clients and relay | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| [4, shared](../../records/tcp-workers-4/report.md) | 85,055 | 96,221 | N/A | 87,169 |
| [4, portable](../../records/tcp-portable-4/comparison.md) | 96,536 | 95,960 | N/A | 89,484 |
| [4, split](../../records/tcp-short-4/comparison.md) | 97,449 | 96,488 | N/A | 91,403 |
| [64, shared](../../records/tcp-workers-64/report.md) | 183,468 | 174,235 | N/A | 182,455 |
| [64, portable](../../records/tcp-portable-64/comparison.md) | 178,210 | 174,183 | N/A | 184,632 |
| [64, split](../../records/tcp-short-64/comparison.md) | 180,699 | 175,340 | N/A | 185,575 |
| [1,000, shared](../../records/tcp-workers-1000/report.md) | 159,506 | 124,788 | N/A | 146,549 |
| [1,000, portable](../../records/tcp-portable-1000/comparison.md) | 127,283 | 124,257 | N/A | 146,308 |
| [1,000, split](../../records/tcp-short-1000/comparison.md) | 159,906 | 124,309 | N/A | 146,542 |

At 1,000 clients the shared relay used 12.54 µs of CPU per response, compared with 15.73 µs for portable. Its p99 fell from 10.10 to 9.31 ms. Peak memory rose from 30.94 to 31.88 MiB.

## What happens after the fourth connection?

We repeated the split build first, then ran the shared relay in reverse client-count order. The split version gained 12% at four clients. At eight, its p99 was lower but it forwarded 28% fewer responses. We also [let Go park the waiting workers](netpoll.patch). That recovered some throughput at eight clients, but used 16.74 µs of CPU per response, compared with 15.22 µs for shared.

<details>
<summary>Compare all six client counts and the Go poller test</summary>

| TCP clients and relay | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| [1, shared](../../records/tcp-original-1/comparison.md) | 15,510 | 19,064 | N/A | 14,271 |
| [1, split](../../records/tcp-active-1/report.md) | 18,146 | 19,536 | N/A | 15,442 |
| [4, shared](../../records/tcp-original-4/comparison.md) | 86,659 | 97,663 | N/A | 88,228 |
| [4, split](../../records/tcp-active-4/report.md) | 97,074 | 96,834 | N/A | 90,667 |
| [5, shared](../../records/tcp-original-5/comparison.md) | 93,469 | 99,535 | N/A | 90,669 |
| [5, split](../../records/tcp-active-5/report.md) | 86,544 | 100,041 | N/A | 90,541 |
| [8, shared](../../records/tcp-original-8/comparison.md) | 119,246 | 124,129 | N/A | 111,817 |
| [8, split](../../records/tcp-active-8/report.md) | 86,039 | 123,485 | N/A | 108,895 |
| [16, shared](../../records/tcp-original-16/comparison.md) | 154,639 | 145,941 | N/A | 148,093 |
| [16, split](../../records/tcp-active-16/report.md) | 133,156 | 146,710 | N/A | 148,041 |
| [64, shared](../../records/tcp-original-64/comparison.md) | 179,023 | 175,766 | N/A | 174,756 |
| [64, split](../../records/tcp-active-64/report.md) | 179,470 | 175,863 | N/A | 176,184 |
| [8, split with Go poller](../../records/tcp-poller-8/comparison.md) | 113,504 | 122,484 | N/A | 115,166 |

</details>

Across all 22 runs the driver verified 220,946,974 responses with zero errors. Each row links to the trial medians, latency, memory and CPU measurements. The same directory contains the plan, raw samples and CSV.

## Reproduce the test

Run these commands from the root of a clean preview checkout. Replace `docker@lab` with your [Linux Docker host](../../README.md#set-up-the-lab). The patches apply to [the tested relay](https://github.com/goforj/ingress/blob/be7f644f498bbdaae8f93d1c2aaf340c054c5111/internal/transport/relay.go).

```sh
patches=bench/experiments/tcp-relay
for clients in 4 64 1000; do
  ./bench/run --host docker@lab --pooled --cases tcp --clients "$clients" \
    --seconds 7 --repeat 4 --record "shared-$clients"
done
for variant in portable bounded; do
  git apply --unidiff-zero "$patches/$variant.patch"
  for clients in 4 64 1000; do
    ./bench/run --host docker@lab --compare "bench/records/shared-$clients"
  done
  git apply --reverse --unidiff-zero "$patches/$variant.patch"
done
```

To check the transition, repeat the comparison at 1, 4, 5, 8, 16 and 64 clients. For the last row, apply `netpoll.patch` on top of `bounded.patch` and run eight clients. Reverse the patches in the opposite order.
