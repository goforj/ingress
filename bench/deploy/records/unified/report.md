# Two apps, one proxy

The [GoForj CLI preview](https://github.com/goforj/goforj/pull/453) built Ingress for Shop, then reused the same proxy for Ledger. Clients verified **1,055,000 requests with zero misses or retries** while Shop upgraded, rejected an unhealthy release and rolled back. Ledger stayed on its original release.

| Phase | Requests | p99 |
|---|---:|---:|
| Warm-up, Shop | 4,000 | 1.719 ms |
| Warm-up, Ledger | 1,000 | 1.749 ms |
| Shop | 819,000 | 1.616 ms |
| Ledger | 210,000 | 1.531 ms |
| Shop, 500 ms handler | 21,000 | 501.966 ms |

After five seconds of warm-up, the driver scheduled 5,000 requests per second for 210 seconds. The full run included 263,750 HTTP/2 requests and 206,800 POSTs. The driver checked the app and release in every response. Shop served v1, then v2, then v1 again.

## Test conditions

The [development CLI](environment.json) used a local change to pin [Ingress 4c26a14](https://github.com/goforj/ingress/commit/4c26a142a9e734eea9223e0cb42a8b32bdb4e0f3). The [lab adapter](https://github.com/goforj/ingress/tree/0b15aa4028cafb2b677a8e01812ab9d288fb9931/bench/deploy) recorded the [launch arguments](launch.json) and substituted a private network, a temporary volume and a private issuer. The Linux AMD64 host ran an isolated rootless Docker daemon with a shared budget of 10 CPUs and 8 GiB. It did not enforce individual container limits. Use this run to check deployment continuity. The [throughput comparison](../../../../BENCHMARKS.md) used separate runs with per-proxy limits.

[Run the bootstrap test](../../README.md#run-it) · [Deployment events](go/switch/run.json) · [Per-second results](go/switch/samples.jsonl) · [Raw Docker samples](go/switch/resources.json)
