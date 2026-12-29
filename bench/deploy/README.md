# Test a deployment under load

Check whether two generated GoForj Apps keep returning the right responses when one changes releases or slows down. The client runs inside Docker with a private test CA. No public DNS, public listener or application credentials are needed.

[Compare all five images](../observations/forj-deploy-7cd30aa/report.md) during a traffic ramp, a live deployment and a surge of slow requests. The report includes the failed trials and a command to regenerate the tables offline.

[Check the follow-up trials](../observations/forj-deploy-856b4f73/report.md) for the native Go default and the larger pooled HTTP/1.1 connection limit.

## Run it

Use a dedicated Linux amd64 or arm64 Docker host with Compose, available over SSH. The test reserves the name `forj-ingress` and refuses to run alongside a managed proxy. Run the commands below from the ingress repository root with Python 3.10+, Go 1.27, the Docker CLI and the [Compose preview of forj](https://github.com/goforj/goforj/pull/453) on your path. The five-image comparison used [this CLI revision](https://github.com/goforj/goforj/commit/7cd30aa9204bc2051b0910152e4859455d88992e).

```sh
docker --host ssh://docker@lab build --target native -t ingress:lab-native .
python3 -B bench/deploy/lab.py --host docker@lab --variant native \
  --image ingress:lab-native --cases smoke --output /tmp/check-native
```

To exercise a fresh host, replace `--image` with `--bootstrap`. The [updated CLI](https://github.com/goforj/goforj/commit/856b4f731bcf05908929f5afb96a08a96661ff65) downloads the pinned source and builds the image on the host. The native test supplies only the host and domain for routing. The pooled test adds `--ingress pooled` to the first deployment. In both cases, the second app must reuse that proxy without specifying an engine.

```sh
python3 -B bench/deploy/lab.py --host docker@lab --variant native \
  --bootstrap --cases switch --output /tmp/check-default
python3 -B bench/deploy/lab.py --host docker@lab --variant pooled \
  --bootstrap --cases smoke --output /tmp/check-pooled
```

For that first command, a [Docker adapter](bootstrap.py) checks the launch arguments and records them in `launch.json`. It substitutes the private test network, temporary volume, test issuer and lab resource limits. The adapter rejects an unexpected launch. The CLI selects the image and the lab checks its ID against the running container. This case exercises the CLI's pinned source. Use `--image` to test uncommitted proxy changes.

Use a new output directory for each run. Omit `--cases` for the full test. Add `--controls` to run the same static traffic against the pinned Traefik and Caddy images. This also requires OpenSSL with `req -addext` support.

```sh
python3 -B bench/deploy/lab.py --host docker@lab --variant native \
  --image ingress:lab-native --controls --output /tmp/native-results
```

Use `--target pooled` and `--variant pooled` for the pooled Go build. For NGINX v0.1.0, [load the verified archive](https://github.com/goforj/ingress/blob/0db60dfcb10ea0269fcf19fc49aaa2813eb48afc/README.md#install-the-image) on the lab host and pass `--variant release --image ghcr.io/goforj/ingress:v0.1.0`. Use a distinct tag for each build. The command removes its generated projects, containers, networks and volumes on exit. The supplied ingress image and the results stay available.

## What the test measures

Each run creates Shop and Ledger with `forj new` and deploys both through `forj deploy --host`. The generated HTTP controllers return a release identifier, a per-request identifier and 1 KiB of data. One in five fast requests posts a payload that the App must echo. One in four requests requires HTTP/2. The others require HTTP/1.1. Certificates, status, protocol and response contents must all match.

| Case | Traffic |
| --- | --- |
| `smoke` | Ten seconds of traffic to both Apps, including the slow handler. |
| `ramp` | 1,000, 5,000, 10,000 and 20,000 scheduled requests/sec, then back to 5,000. |
| `switch` | 5,000 requests/sec for 210 seconds. Update Shop, reject a version that exits before readiness and run `forj deploy:rollback` with the broken source still present. Verify Shop moves from v1 to v2 and back, while Ledger keeps the same container. |
| `pressure` | Hold fast traffic at 1,000 requests/sec to Shop and 4,000 to Ledger. Add 1,000 and then 3,200 requests/sec to a Shop handler that waits 500 ms. Remove the slow traffic and measure recovery. |
| `drain` | Keep an event stream open past the native drain deadline. Verify traffic on both versions, retry the deploy and roll back. |
| `rollback-drain` | Roll back during a stream on v2, break the source checkout and resume from the saved release. |
| `burst` | Repeat the ramp with the first client's 512 in-flight limit per fast route. A full queue counts as a skip. |

The proxy gets two CPUs and 256 MiB. The client gets three CPUs and 512 MiB. The Apps use the generated service defaults. Only the managed images support the CLI release switch. Each static trial starts a new control proxy with its own test certificate and the same deployed Apps. If Docker stops a control at its memory limit, that trial fails and the remaining independent trials can still run.

## Keep a stream open during deployment

Run `--cases drain` on its own with `--variant native` and no static controls. It takes three minutes after setup. The client sends 500 requests/sec to each app while one extra HTTP/1.1 connection receives an event every second from Shop v1.

The first deployment must report that requests are still active. The test checks that new requests already reach Shop v2 and that the old Shop container still serves the original stream. Once all 75 events arrive in order, the test retries the deployment, checks that the temporary container has gone and runs `forj deploy:rollback`. The client must see Shop move from v1 to v2 and back while Ledger keeps its original container.

### Resume an interrupted rollback

[Read the results for 180,000 requests](records/a0964e09/report.md) with [the CLI at `a0964e09`](https://github.com/goforj/goforj/commit/a0964e0981bc4df4817d433f7535188d45642a45). Use that revision or a build that includes the fix. Run this case by itself.

```sh
python3 -B bench/deploy/lab.py --host docker@lab --variant native \
  --image ingress:lab-native --cases rollback-drain --output /tmp/shop-rollback
```

After the upgrade the test breaks the generated source, opens a stream on Shop v2 and runs `forj deploy:rollback`. New requests must reach v1 while the original stream finishes on v2. The test checks the recovery command in `forj deploy:status`, retries the rollback and verifies the main route, both release IDs and removal of the temporary container.

The saved `stream.txt` and `run.json` record the event sequence and deployment steps. The 75 events are separate from the scheduled request count.

## Verify writes across a schema change

The [original CLI](https://github.com/goforj/goforj/commit/7cd30aa9204bc2051b0910152e4859455d88992e) used ordinary Compose replacement for Apps with migrations. The [updated CLI](https://github.com/goforj/goforj/commit/995efddf0508b50e439f6a7c5812439d9de59a31) lets the original App serve traffic during a migration for a single HTTP App. The test counts every failed response, even when all writes are present after restart.

Use a fresh set of Apps for each database. Shop starts with the API preset and a receipts table. Use `--cases postgres` instead of `--cases sqlite` to run with a Compose-managed PostgreSQL service. Run either case on its own, without `--controls`.

```sh
python3 -B bench/deploy/lab.py --host docker@lab --variant native \
  --image ingress:lab-native --cases sqlite --output /tmp/shop-sqlite
```

For three minutes the client sends 50 requests/sec to each App. Ten of Shop's requests each second insert a unique ID and a 1 KiB payload. The App acknowledges a write only after it commits. Ledger echoes requests and keeps its original container.

During the run, Shop adds a nullable column, deploys the second handler and deploys the first handler again with the expanded schema. The test checks all 1,800 stored IDs and payloads, runs `forj --env production down` and `up` for Shop, then checks them again. Inspect `run.json` for the two receipt counts and any missing, duplicate or unexpected IDs. A failed request still counts as a failure when the write reached the database.

### Retry a deployment while writes continue

Compare the [fresh-host tests](records/856b4f73/report.md) with the [earlier SQLite and PostgreSQL runs](records/995efddf/report.md) using a prestarted image.

Use the updated CLI and standard Go Ingress for this test. Run one case at a time. Replace `sqlite-drain` with `postgres-drain` for PostgreSQL.

```sh
python3 -B bench/deploy/lab.py --host docker@lab --variant native \
  --bootstrap --cases sqlite-drain --output /tmp/shop-sqlite-drain
```

Shop keeps a 75-second event stream open while the schema changes. The CLI must report the active replacement and explain how to retry. The test verifies all 75 events came from the original App while the new version handled fresh requests. After the stream finishes, the test retries the deploy, restores the first handler on the expanded schema and checks every receipt before and after a restart. It never rolls back the database.

## Compare all five images

Run all three managed images against the same host with the same checkout and CLI. Add `--controls` to exactly one run. Each test needs its own output directory. For example, after the full native run above, use the following commands.

```sh
docker --host ssh://docker@lab build --target pooled -t ingress:lab-pooled .
python3 -B bench/deploy/lab.py --host docker@lab --variant pooled \
  --image ingress:lab-pooled --output /tmp/pooled-results
python3 -B bench/deploy/lab.py --host docker@lab --variant release \
  --image ghcr.io/goforj/ingress:v0.1.0 --output /tmp/release-results
python3 -B bench/deploy/replay.py /tmp/native-results /tmp/pooled-results /tmp/release-results
```

The last command reads the saved files offline and prints Markdown tables. A complete run with failures is still useful for comparison. The report counts skipped requests as misses and displays retries separately. All p99 values are in milliseconds. OOM means Docker stopped the proxy at its memory limit. Partial latency numbers are omitted for that case. Static proxies have no managed deployment result.

## Read the results

A nonzero exit means a setup or verification failed, or at least one scheduled request failed or was skipped. Check the counts first. Overload can produce failures by design. A client timeout includes time waiting for a connection. A skip means the client never sent the request.

`samples.jsonl` contains each one-second window and a row with `second: -1` for each whole phase and stream. The `us` array gives p50, p95, p99, p99.9 and maximum latency in microseconds for verified responses, measured from the scheduled arrival. The `dispatch_us` array measures the client scheduling delay. Retries count additional connections acquired for the same HTTP request. When available, `details` groups connection failures by method, HTTP version, connection use and error. A failed response cannot tell you whether the App processed a write. `resources.json` keeps Docker CPU and memory samples for the proxy and client. `run.json` records timing, release events and exit states.

The tests use a single machine, persistent connections and generated HTTP-only Apps. The optional database cases check writes and restarts. Public network latency and long-lived WebSockets need separate measurements. For a throughput comparison with fixed backends, use the [four-proxy suite](../README.md).
