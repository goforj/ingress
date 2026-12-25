# UDP forwarding on Linux

We kept the existing Go relay. A [shared event loop](change.patch) reduced time per exchange with four clients on loopback, but a single client waited 39% longer. The Docker trials showed no consistent throughput gain.

## Where the proxy spends time

Two [12-second profiles](../../records/udp-cost/report.md#go-proxy-profiles) covered the Go proxy alone with four UDP clients. The proxy made about 34 to 42 heap allocations per 100,000 verified exchanges. Neither trial triggered garbage collection. About 79% of sampled CPU time went to system calls. Sending packets to the backend and back to clients accounted for 59% of total CPU time.

The relay normally uses one connected upstream socket per client and a goroutine to handle its replies. The experiment kept those sockets and used one Linux `epoll` loop per receive queue to handle both directions. It processed one datagram per ready socket in each batch. The patch is for benchmarking only.

## Docker results

Each row shows median verified 64-byte echoes per second across four seven-second trials per proxy. The same Linux amd64 host ran two low-rate soak tests in the background. Each proxy had two CPUs. All replies passed verification. Stock Caddy has no UDP listener.

| Four UDP clients | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| [Original run](../../records/pooled-udp-4/report.md) | 118,024 | 124,184 | N/A | 164,661 |
| [Same image, repeated](../../records/udp-queue-before/report.md) | 159,340 | 115,570 | N/A | 159,007 |
| [Shared event loop](../../records/udp-queue-after/comparison.md) | 126,341 | 125,918 | N/A | 129,789 |

Compared with the repeat, GoForj used 11.22 µs of CPU per exchange, down from 11.90 µs. Peak memory rose from 7.39 to 7.70 MiB. GoForj throughput fell 20.7% and NGINX fell 18.4% with no change to NGINX. The change in the other proxies and the spread between the two baseline runs make it hard to attribute the throughput difference to the patch.

## Loopback results

The [before](before.txt) and [after](after.txt) runs used one listener. The driver and echo server shared the proxy process. The table shows median elapsed nanoseconds per verified exchange across three trials. A lower value means more exchanges finished in the same time.

| Clients | Existing relay | Shared event loop | Change |
|---:|---:|---:|---:|
| 1 | 9,071 | 12,569 | +38.6% |
| 4 | 6,198 | 5,324 | -14.1% |
| 64 | 4,894 | 4,797 | -2.0% |
| 256 | 4,637 | 4,684 | +1.0% |

## Reproduce the comparison

In a clean Linux checkout, run these commands from the repository root. Replace `docker@lab` with your [Docker host](../../README.md#set-up-the-lab). Use [the profile instructions](../../README.md#profile-the-go-proxy) to read the CPU samples. The harness keeps the raw profiles under `bench/results/`.

```sh
./bench/run --host docker@lab --pooled --profile --cases udp --clients 4 --seconds 12 --repeat 2
./bench/run --host docker@lab --pooled --cases udp --clients 4 --seconds 7 --repeat 4 --record udp-control
GOMAXPROCS=2 go test ./internal/transport -run '^$' -bench '^BenchmarkUDP$' -benchmem -benchtime=2s -count=3

git apply --unidiff-zero bench/experiments/udp-ready/change.patch
GOMAXPROCS=2 go test ./internal/transport -run '^$' -bench '^BenchmarkUDP/relay=true' -benchmem -benchtime=2s -count=3
./bench/run --host docker@lab --compare bench/records/udp-control
git apply --reverse --unidiff-zero bench/experiments/udp-ready/change.patch
```
