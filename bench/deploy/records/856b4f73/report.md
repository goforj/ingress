# Writes during a live deployment on a fresh host

Each database run served **18,000 HTTPS requests with zero misses or client retries**. All 1,800 writes matched the expected IDs and payloads before and after recreating Shop. Each event stream delivered all 75 events from the original release in order.

| Database | Shop p99 | Ledger p99 |
|---|---:|---:|
| [SQLite](sqlite/native/sqlite-drain/run.json) | 22.79 ms | 2.47 ms |
| [PostgreSQL 16](postgres/native/postgres-drain/run.json) | 5.01 ms | 2.53 ms |

[GoForj CLI `856b4f73`](https://github.com/goforj/goforj/commit/856b4f731bcf05908929f5afb96a08a96661ff65) started standard Go Ingress with `--domain` on a Docker host without an existing managed proxy. Both [SQLite](sqlite/launch.json) and [PostgreSQL](postgres/launch.json) used the same image ID as the [live route test](../../../observations/forj-deploy-856b4f73/report.md). The [lab adapter](https://github.com/goforj/ingress/tree/b2427139928c769e4a7d1c80d354379a47a8497b/bench/deploy) kept the ports private, supplied a temporary volume and private issuer, and limited the proxy to two CPUs and 256 MiB.

## What changed during the run

1. Each app received 50 requests/sec for three minutes. One in five Shop requests committed a unique ID and a 1 KiB payload before returning a response. A quarter of the requests required HTTP/2. The table shows p99 for the 175-second deployment phase after warmup.
2. Shop added a nullable column while its v1 handler served a 75-second event stream. New requests reached v2. The CLI reported requests still active on the previous release after the 30-second drain deadline.
3. After the stream finished, the test retried `forj deploy`, checked the completed switch and deployed the old handler on the expanded schema. Ledger kept its original container.
4. The test reconciled all writes, ran `forj --env production down` and `up` for Shop, and repeated the reconciliation. Both checks found zero missing, duplicate or unexpected IDs.

These were separate runs on one Linux amd64 Docker host. They cover a backward-compatible schema change with persistent volumes. Destructive migrations and recovery after losing the host require separate plans.

[Run both tests](../../README.md#retry-a-deployment-while-writes-continue) · [SQLite samples](sqlite/native/sqlite-drain/samples.jsonl) · [PostgreSQL samples](postgres/native/postgres-drain/samples.jsonl) · [Previous runs](../995efddf/report.md)

Replay the saved requests, ordered streams and receipt counts from the ingress checkout.

```sh
python3 -B -m unittest discover -s bench -p test_deploy.py
```
