# GoForj Ingress

Serve multiple apps from one Docker host. Give each app its own network and hostname, then let one proxy handle HTTPS, certificate renewal, and WebSockets. You can manage routes with `docker exec` without mounting the Docker socket or installing GoForj.

[Serve an app](#serve-an-app) · [Manage routes](#manage-routes) · [Try native Go](#try-native-go) · [Forward TCP and UDP](#forward-tcp-and-udp) · [Benchmarks](#benchmarks)

```mermaid
flowchart LR
    shop["shop.example.com"] -->|HTTPS| proxy["GoForj Ingress"]
    api["api.example.com"] -->|HTTPS| proxy
    proxy -->|shop-ingress network| web["shop-web:3000"]
    proxy -->|api-ingress network| app["api-web:8080"]
    proxy --- data[("/data<br/>Routes and certificates")]
```

## Choose an image

| Image | Where to get it | Traffic |
|---|---|---|
| NGINX with the Go management CLI | [v0.1.0 release](https://github.com/goforj/ingress/releases/tag/v0.1.0) or the default Docker build | HTTP, HTTPS, WebSockets |
| Native Go | Experimental build from this checkout, target `native` | HTTP, HTTPS, WebSockets, TCP, UDP |
| Native Go with pooled HTTP/1.1 | Experimental build from this checkout, target `pooled` | Same protocols as native Go, with [HTTP/1.1 limits](#pooled-http11) |

The next section uses the released image. If you want to test without a public domain, start with the [private smoke tests](#test-from-source).

## Serve an app

Use a Linux Docker host with ports 80 and 443 free. Point your domain at the host and allow inbound TCP on both ports. This example uses a running container named `shop-app` that listens on port 3000. Replace `shop.example.com` with a domain you control.

### 1. Load the release

Run these commands on the Docker host. Choose `amd64` for x86-64 or `arm64` for ARM64. The release archives require no registry login.

```sh
arch=amd64
release=https://github.com/goforj/ingress/releases/download/v0.1.0
curl -fLO "$release/ingress-$arch.tar.gz" &&
  curl -fsSL "$release/SHA256SUMS" | grep " ingress-$arch.tar.gz$" | sha256sum -c - &&
  docker load -i "ingress-$arch.tar.gz"
```

### 2. Start the shared proxy

Run this once per host. The volume holds route configuration, ACME account state, and private keys. Restrict access and back it up before replacing the container.

```sh
docker run -d --name forj-ingress --restart unless-stopped \
  -p 80:80 -p 443:443 -v forj-ingress-data:/data \
  ghcr.io/goforj/ingress:v0.1.0
```

### 3. Connect the app

Create one network per project. Give the app a unique alias across all networks attached to the proxy. Only the proxy needs to publish ports on the host.

```sh
docker network create shop-ingress
docker network connect --alias shop-web shop-ingress shop-app
docker network connect shop-ingress forj-ingress
```

### 4. Register the hostname

Registration uses the Let's Encrypt production directory by default and accepts its [subscriber agreement](https://letsencrypt.org/repository/). The CLI checks that the upstream accepts TCP connections, then waits for NGINX to activate the route.

```sh
docker exec forj-ingress ingress register --project shop \
  --domain shop.example.com --upstream shop-web:3000
```

Certificate issuance runs in the background. Retry `status` until it prints the domain, issuer, and expiry. Then check that the public URL returns the response you expect from the app.

```sh
docker exec forj-ingress ingress status --domain shop.example.com
curl -fsS https://shop.example.com/
```

For a second app, repeat steps 3 and 4 with its own network, alias, project name, and domain.

## Manage routes

Run these commands with trusted Docker access. Each project owns one hostname. Registering a different hostname for the same project replaces the previous route. Another project cannot claim that hostname while the route exists.

| Command after `docker exec forj-ingress ingress` | Result |
|---|---|
| `health` | Checks that the proxy has an active configuration. |
| `list` | Prints the current routes as JSON. |
| `check --project shop --domain shop.example.com --upstream shop-web:3000` | Validates ownership and previews the route table without applying it. |
| `register --project shop --domain shop.example.com --upstream shop-web:3000` | Creates the route or switches its upstream. |
| `status --domain shop.example.com` | Checks the certificate served locally for that name. |
| `remove --project shop --domain shop.example.com` | Removes the route and leaves the app and certificate state in place. |

To see where requests go, list the active routes. With only the shop registered, the response looks like this.

```sh
docker exec forj-ingress ingress list
# [{"project":"shop","domain":"shop.example.com","upstream":"shop-web:3000"}]
```

Disconnect the proxy from a project's network only after removing all its routes. If you recreate the proxy, reuse the data volume and reconnect each network.

Ingress expects direct client connections. It replaces incoming forwarding headers with the peer address and request details. Docker's embedded DNS resolves the upstream aliases. For a private ACME server, set `INGRESS_ACME_DIRECTORY` to its HTTPS directory URL and mount its trusted root at `/etc/ingress/ca.pem`.

## Try native Go

From the repository root on the deployment host, run the command for the image you want.

```sh
docker build --target native -t forj-ingress:go .
docker build --target pooled -t forj-ingress:pooled .
```

For standalone Docker on a fresh host, replace the image in [step 2](#2-start-the-shared-proxy) with your chosen tag. Add `--stop-timeout 35` before the image name. For raw ports, use the [TCP and UDP example](#forward-tcp-and-udp) instead.

Both Go images start ACME issuance on the first TLS handshake for a registered name. The first connection may need a retry. Certificates live under `/data/go-acme`. Active requests finish on their original upstream after a route change. Run `docker exec forj-ingress ingress drain --domain shop.example.com` to wait up to 30 seconds for the previous upstream's requests to finish. Shutdown allows 30 seconds for HTTP requests. WebSockets must reconnect after a restart.

### Pooled HTTP/1.1

The pooled image reuses buffers and upstream connections. It accepts GET, HEAD, POST, PUT, PATCH, DELETE, and OPTIONS on the pooled path. Other HTTP/1.1 methods receive 405. The TLS server allows 2,048 concurrent connections. Each route's pool allows 1,024 upstream connections. When all are busy, a request waits up to 250 ms for a connection before returning HTTP 502. HTTP/2 and protocol upgrades use Go's standard reverse proxy.

### Deploy with GoForj

On the GoForj Compose deployment branch, run this from your project checkout for the first deployment. The trusted image must already exist on the remote Docker host. Set `FORJ_INGRESS_IMAGE=forj-ingress:go` to select the standard Go build.

```sh
FORJ_INGRESS_IMAGE=forj-ingress:pooled forj deploy --host deploy@shop.example.com --domain shop.example.com
```

The CLI uses the local image in place of the verified release archive and reuses the existing proxy on subsequent deployments. Changing the variable leaves an existing managed proxy in place.

## Forward TCP and UDP

Both Go images can route raw IPv4 traffic by protocol and port. The app handles encryption and authentication. TCP ports 80, 443, and 18081 are reserved.

Publish only the ports you intend to expose. On a fresh host, this example starts one proxy for HTTPS and both protocols on port 9000. Adding host ports later requires recreating the container.

```sh
docker run -d --name forj-ingress --restart unless-stopped --stop-timeout 35 \
  --label dev.goforj.proxy=go-v1 -v forj-ingress-data:/data \
  -p 80:80 -p 443:443 -p 9000:9000/tcp -p 9000:9000/udp \
  forj-ingress:go
```

Connect the proxy and the game server to a shared network as in [step 3](#3-connect-the-app). Use the alias `game-server` for the app. If it listens on both protocols at port 7000, register each listener separately.

```sh
docker exec forj-ingress ingress register --project game --listen tcp:9000 --upstream game-server:7000
docker exec forj-ingress ingress register --project game --listen udp:9000 --upstream game-server:7000
docker exec forj-ingress ingress list
```

Repeat `register` with a new upstream to switch traffic. Established TCP streams stay on their original upstream. UDP drops old associations on a switch. Each UDP listener supports 1,024 active client addresses and expires idle associations after five seconds. UDP registration checks address resolution. Verify packet delivery with a real client.

A project can own multiple listeners alongside its hostname. To remove only the UDP listener, run the following command.

```sh
docker exec forj-ingress ingress remove --project game --listen udp:9000
```

### Manage listeners from a deployment script

For a new deployment, use `--listeners` instead of individual `--listen` commands. Supply the complete set for that project. Preview the route table with `check` before applying it.

```sh
listeners='{"tcp:9000":"game-server:7000","udp:9000":"game-server:7000"}'
docker exec forj-ingress ingress check --project game --listeners "$listeners" &&
  docker exec forj-ingress ingress register --project game --listeners "$listeners"
```

Each registration replaces the project's previous managed set. An empty object removes that set. Manually registered listeners keep their ports, so a conflict with one of them fails the update. The project's HTTPS route stays in place.

## Benchmarks

The **experimental pooled GoForj Ingress image** ran against Traefik 3.8.3, Caddy 2.11.9, and NGINX 1.30.9 on one Linux host. Each proxy had two CPUs and used the same backend. These short trials measure forwarding performance under the [selected workloads](bench/README.md#choose-a-workload). Production traffic may differ.

<!-- benchmarks:start -->

### Mixed API and persistent HTTPS

GoForj hands the buffered response body to the client writer without copying it. Large downloads and event streams use a separate streaming path. The [buffer comparison](bench/records/response-swap/comparison.md) includes all four workloads. These [confirmation results](bench/records/tls-api-stable/comparison.md) use committed source with a clean working tree.

Each proxy served 128 mixed API clients and 512 HTTPS clients in separate workloads. The two 5-second trials ran in opposite proxy orders. Rates and p99 latencies are medians. Memory is the highest sample across both trials.

| Metric | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| Mixed API, requests/s | 141,712 | 58,028 | 42,195 | 137,956 |
| Mixed API, p99 (ms) | 1.98 | 7.55 | 7.85 | 1.49 |
| Mixed API, peak memory (MiB) | 18.11 | 106.01 | 43.54 | 13.22 |
| HTTPS, 1 KiB, requests/s | 114,310 | 49,847 | 37,941 | 114,710 |
| HTTPS, 1 KiB, p99 (ms) | 6.31 | 21.62 | 22.99 | 5.47 |
| HTTPS, 1 KiB, peak memory (MiB) | 36.62 | 269.89 | 122.04 | 31.10 |

NGINX retained lower p99 latency and peak memory in both workloads. Persistent HTTPS throughput was nearly equal.

### 2,000 active HTTPS clients

Each client requested another 1 KiB response as soon as the previous request finished. The [two 15-second trials](bench/records/tls2k-wait/report.md) used persistent TLS 1.3 connections.

GoForj rejected requests in the [first run](bench/observations/tls2k-busy/report.md) when all 1,024 upstream connections were busy. The pooled proxy now waits up to 250 ms for a free connection. Errors are totals across both trials. The table excludes rates from the failed run because clients stopped after their first error.

| Metric | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| Errors before | 1,753 | 0 | 0 | 0 |
| Errors after | 0 | 0 | 0 | 0 |
| After, requests/s | 89,643 | 40,745 | 32,911 | 88,030 |
| After, p99 (ms) | 26.62 | 79.83 | 80.43 | 25.29 |
| After, peak memory (MiB) | 111.29 | 710.45 | 330.20 | 106.81 |

NGINX retained lower p99 latency and peak memory at 2,000 clients.

### Original comparison in operations per second

This run predates the header, redirect and buffer changes. The table shows medians from two trials in opposite proxy orders. Timed workloads ran for three seconds per trial. The fresh TLS test opened 15,000 connections per trial.

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| HTTPS, 1 KiB | 110,722 | 48,917 | 37,665 | 113,015 |
| Mixed API | 122,144 | 56,846 | 41,991 | 131,582 |
| Upload, 1 MiB | 3,126 | 3,021 | 2,881 | 2,204 |
| Download, 1 MiB | 2,513 | 2,460 | 2,450 | 1,186 |
| Event streams | 314 | 313 | 314 | 313 |
| Fresh TLS connections | 8,430 | 6,964 | 6,524 | 5,817 |
| HTTP redirects | 220,290 | 147,243 | 148,884 | 407,300 |
| TCP relay | 177,899 | 136,155 | N/A | 163,478 |
| UDP echoes | 240,643 | FAIL (334 errors) | N/A | 219,577 |

Stock Caddy has no raw TCP or UDP listener. The UDP test uses 256 clients and a 250 ms deadline. FAIL marks a workload that failed verification in at least one trial.

### Persistent HTTPS

The client used 512 persistent TLS 1.3 connections to fetch 1 KiB responses over HTTP/1.1. Lower values are better.

| Metric | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| p99 latency (ms) | 6.57 | 23.12 | 23.53 | 5.93 |
| Peak memory (MiB) | 38.43 | 275.08 | 113.99 | 30.82 |
| CPU per request (µs) | 18.06 | 40.33 | 52.41 | 17.68 |

[Original report and image digests](bench/observations/four-proxy/report.md) · [Raw samples](bench/observations/four-proxy/samples.jsonl) · [Download CSV](bench/observations/four-proxy/results.csv)

### HTTP redirects with the pooled listener

On Linux, GoForj uses the full fasthttp server for up to two open connections per Go processor. Additional connections share a parser and response buffers per worker for complete GET redirects to registered hosts. Split requests, pipelining, bodies and certificate challenges use the full server. Both paths check current routes and retain the configured header limit.

Each cell shows **redirects/s, p99 latency (ms) and peak memory (MiB)**. The client checked the status and HTTPS destination for `GET /`. Each proxy had two CPUs. The 64-client and 512-client runs used clean baselines and four eight-second trials. The four-client check used two four-second trials. All runs alternated proxy order.

| Persistent clients | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| [4, Before](bench/records/redirect-4-recycle/report.md) | 226,293 / 0.04 / 7.41 | 133,682 / 0.13 / 39.88 | 136,580 / 0.13 / 24.40 | 264,062 / 0.04 / 4.91 |
| [4, Shared workers](bench/records/redirect-4-stable/comparison.md) | 227,886 / 0.04 / 7.44 | 133,122 / 0.13 / 38.57 | 138,854 / 0.13 / 23.72 | 271,614 / 0.03 / 5.14 |
| [64, Before](bench/records/redirect-64-clean/report.md) | 384,673 / 0.27 / 8.68 | 147,005 / 1.86 / 47.00 | 150,051 / 1.88 / 24.76 | 412,471 / 0.21 / 6.20 |
| [64, Shared workers](bench/records/redirect-64-stable/comparison.md) | 432,723 / 0.30 / 6.73 | 147,285 / 1.85 / 44.18 | 150,422 / 1.87 / 25.00 | 412,181 / 0.20 / 5.96 |
| [512, Before](bench/records/redirect-512-clean/report.md) | 391,319 / 1.84 / 17.00 | 132,596 / 10.11 / 66.20 | 151,167 / 6.66 / 39.75 | 402,533 / 1.75 / 9.59 |
| [512, Shared workers](bench/records/redirect-512-stable/comparison.md) | 449,360 / 1.71 / 12.25 | 133,623 / 9.96 / 64.01 | 151,975 / 6.52 / 38.27 | 402,276 / 1.72 / 9.60 |

The shared-worker confirmations use committed source with a clean working tree. NGINX remained faster at four clients and used less peak memory at every client count.

[Reproduce the worker comparison](bench/README.md#shared-redirect-workers) · [TLS/API confirmation](bench/records/tls-api-stable/comparison.md) · [TLS/API idle-wait check](bench/records/tls-api-runtime-poller/comparison.md) · [Earlier writer reuse](bench/records/redirect-512-recycle/comparison.md) · [Profile memory under load](bench/README.md#profile-memory-under-load)

### Complete workload sweep

The [complete two-trial sweep](bench/observations/runtime-sweep/report.md) verified every GoForj operation, including transfers, event streams, fresh TLS connections, raw relays and 10,000 idle connections. Timed cases ran for five seconds per trial. Each cell shows verified operations per second, except the idle row, which shows verified connections.

Traefik's UDP control had 541 verification errors. FAIL retains that failure in the table. Stock Caddy has no raw TCP or UDP listener.

| Workload | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| HTTPS, 1 KiB | 114,208 | 49,876 | 37,738 | 114,331 |
| Mixed API | 135,861 | 57,406 | 41,991 | 134,223 |
| Upload, 1 MiB | 3,110 | 3,024 | 2,896 | 2,171 |
| Download, 1 MiB | 2,512 | 2,454 | 2,444 | 1,209 |
| Event streams | 314 | 314 | 313 | 310 |
| Fresh TLS connections | 8,296 | 6,948 | 6,553 | 5,833 |
| HTTP redirects | 429,032 | 147,353 | 148,203 | 408,355 |
| TCP relay | 178,606 | 135,229 | N/A | 164,481 |
| UDP echoes | 235,955 | FAIL (541 errors) | N/A | 203,456 |
| 10,000 idle connections | 10,000 | 10,000 | N/A | 10,000 |

### Mixed API and HTTPS with a larger upstream buffer

With an 8 KiB pooled buffer, GoForj sent the 4 KiB test payload and its headers in one upstream write. One in four mixed API requests sends this POST. The other proxies kept the same settings. The HTTPS workload uses only GET requests.

Each row shows the median of two five-second trials. See the [latency, CPU and memory comparison](bench/records/forward-8k/comparison.md) and the separate [write counters](bench/records/api-writes-8k/comparison.md).

| Requests per second | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| Mixed API (4 KiB buffer) | 130,791 | 57,696 | 41,940 | 137,910 |
| Mixed API (8 KiB buffer) | 139,483 | 58,009 | 41,396 | 135,592 |
| HTTPS, 1 KiB (4 KiB buffer) | 113,299 | 49,987 | 37,716 | 115,080 |
| HTTPS, 1 KiB (8 KiB buffer) | 112,361 | 49,847 | 38,039 | 115,549 |

<!-- benchmarks:end -->

### Run the comparison

Replace `docker@lab` with your [Linux Docker host](bench/README.md#set-up-the-lab). The runner prints all four proxies side by side and saves the results in Markdown and CSV.

```sh
./bench/run --host docker@lab --pooled --seconds 3 --repeat 2
```

### Earlier experiments

| Question | Recorded evidence |
|---|---|
| How did recycling TLS writers affect memory? | [Buffer reuse comparison](bench/records/https-memory-reuse/comparison.md) |
| Why keep a separate streaming path? | [Download throughput with the discarded direct forwarding experiment](bench/records/response-direct/comparison.md) |
| What changed when GoForj skipped unnecessary header cleanup? | [Mixed API and persistent HTTPS](bench/records/headers-after/comparison.md) |
| How does the pooled Go image compare with NGINX? | [HTTPS, API, transfers, events, and fresh TLS connections](bench/records/pooled-native-clean/report.md) |
| How does the standard Go image handle raw connections? | [HTTP redirects, TCP, 10,000 idle connections, and UDP](bench/records/native-transport/report.md) |
| What changed when we reused the hostname and IP buffer? | [Allocations and garbage collection](bench/records/pooled-profile-after/comparison.md) |
| How do idle connections affect memory use? | [TCP buffer comparison](bench/records/tcp-pooled/comparison.md) |

## Test from source

Run the same module checks and benchmark replay as CI with Go 1.26 or later, a C compiler for the race detector, and Python 3.10 or later. These checks require no Docker host. The standard server module still supports Go 1.25.

```sh
./bench/verify
```

To test HTTPS with a private ACME server, build the default image and run the smoke test. It uses a temporary Docker network and publishes no host ports.

```sh
docker build -t forj-ingress:dev .
./smoke.sh forj-ingress:dev
```

For a [locally built Go image](#try-native-go), run these checks on a Linux Docker host with Go and OpenSSL. Set `TEST_RENEWAL=1` on the HTTPS command to wait for a five-minute certificate to renew.

```sh
./smoke.sh forj-ingress:pooled
./bench/smoke-ports forj-ingress:pooled
```

[MIT license](LICENSE)
