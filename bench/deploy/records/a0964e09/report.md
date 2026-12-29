# Resuming a rollback with a broken checkout

**Both Apps served all 180,000 scheduled HTTPS requests.** A stream on Shop v2 delivered all 75 events in order while new requests reached v1. After the stream ended, repeating `forj deploy:rollback` restored the main route and removed the temporary container.

| App | Requests | Misses | Client retries | p99 during deployment |
|---|---:|---:|---:|---:|
| Shop | 90,000 | 0 | 0 | 1.859 ms |
| Ledger | 90,000 | 0 | 0 | 1.859 ms |

The client sent 500 requests per second to each App for three minutes. The totals include 45,000 HTTP/2 requests and 36,000 POSTs. The p99 values cover the 175 seconds after warmup and include time from scheduled arrival. The extra HTTP/1.1 stream ran separately.

## What happened

1. We upgraded Shop from v1 to v2, then broke its Go source so a new build would fail. Ledger kept serving v1 from the same container.
2. With a stream open on v2, we ran `forj deploy:rollback`. The saved v1 build started serving new requests. The CLI reported a drain timeout and left both Apps running.
3. `forj deploy:status` showed the temporary destination and recommended `forj deploy:rollback`. Once the stream finished, the retry succeeded with the checkout still broken. We verified both release IDs, the main route and removal of the temporary App.

We used the [CLI at `a0964e09`](https://github.com/goforj/goforj/commit/a0964e0981bc4df4817d433f7535188d45642a45), the [standard Go image source](https://github.com/goforj/ingress/tree/55c7aad1a7a5262a89da617bece790ca41415bf3) and the [test at `ec2967c`](https://github.com/goforj/ingress/blob/ec2967cbbe6b4326ad3110dfa79b08c754e2e002/bench/deploy/lab.py). The two generated HTTP Apps, client and proxy shared one Debian amd64 host with low-rate soak tests. The proxy had two CPUs and 256 MiB. A private test CA issued the certificates. This run covered a compatible rollback with no migrations. [Database updates have a separate recovery test](../995efddf/report.md).

[Reproduce the run](../../README.md#resume-an-interrupted-rollback) · [Environment](environment.json) · [Timeline](native/rollback-drain/run.json) · [Samples](native/rollback-drain/samples.jsonl) · [Stream](native/rollback-drain/stream.txt.gz) · [Resource samples](native/rollback-drain/resources.json)

To check the recorded results offline, run this command from the ingress checkout.

```sh
python3 -B -m unittest discover -s bench -p test_deploy.py
```
