# Retrying a deployment during a schema change

**Each database run served 18,000 HTTPS requests without a miss or retry.** All 75 events arrived in order and all 1,800 writes survived a restart. We used [GoForj CLI `995efddf`](https://github.com/goforj/goforj/commit/995efddf0508b50e439f6a7c5812439d9de59a31) with standard Go Ingress. The CLI reported a drain timeout after it had switched new requests to the temporary App.

| Database | Shop p99 | Ledger p99 |
|---|---:|---:|
| [SQLite](sqlite/native/sqlite-drain/run.json) | 22.56 ms | 2.36 ms |
| [PostgreSQL 16](postgres/native/postgres-drain/run.json) | 4.83 ms | 2.47 ms |

The client sent 50 requests/sec to each App for three minutes. It verified the release, HTTP version, status and payload. One quarter of requests used HTTP/2. Ten requests/sec wrote a unique receipt to Shop. The p99 values cover the 175-second deployment phase, measured from scheduled arrival. The extra event stream used HTTP/1.1.

## What the operator saw

1. Shop v1 served requests and kept an event stream open. The migration added a nullable column. Both App versions could use the expanded schema.
2. New traffic reached Shop v2. The old stream outlasted the 30-second drain deadline. The CLI returned an error, named the active destination and explained when to retry. Ledger kept its original container.
3. All 75 events arrived from v1. Retrying `forj deploy` after the stream finished completed the switch and removed the temporary container.
4. We deployed the first handler again with the new schema. The client checked every stored ID and payload, recreated the Shop stack and checked the data again. Neither audit found missing, duplicate or unexpected IDs.

These are two single-host runs on Debian amd64 with Docker 26.1.5. The client, proxy and generated Apps shared the host with low-rate soak tests. The proxy had two CPUs and 256 MiB. A private test CA issued the certificates. Destructive migrations and host loss require separate recovery tests.

[Reproduce the runs](../../README.md#retry-a-deployment-while-writes-continue) · [SQLite samples](sqlite/native/sqlite-drain/samples.jsonl) · [PostgreSQL samples](postgres/native/postgres-drain/samples.jsonl)

Run the following command from the ingress checkout to verify the saved responses, stream contents and receipt audits without Docker.

```sh
python3 -B -m unittest discover -s bench -p test_deploy.py
```
