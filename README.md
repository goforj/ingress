<h1 id="goforj-ingress" align="center"><img src="docs/images/ingress.svg" width="100%" alt="GoForj Ingress"></h1>

**GoForj Ingress** routes HTTPS and WebSocket traffic to apps that share a Docker host. Connect the proxy to each app's private network and register a hostname. Ingress issues and renews certificates without access to the Docker socket. Your apps can use any framework.

[Serve an app](#serve-an-app) · [Manage routes](#manage-routes) · [HTTPS options](docs/https.md) · [Try native Go](#try-native-go) · [TCP and UDP](#forward-tcp-and-udp) · [Benchmarks](#benchmarks)

## Native Go preview

The [pooled Go build](#pooled-http11) served **449,360 HTTP redirects per second** with 512 clients and two CPUs. It also led on mixed API throughput. GoForj and NGINX were within 0.4% on persistent HTTPS. The [v0.1.0 release](#choose-an-image) uses NGINX.

<picture>
  <source media="(max-width: 600px)" srcset="docs/images/throughput-compact.svg">
  <img src="docs/images/throughput.svg" alt="Verified requests per second for GoForj, Traefik, Caddy and NGINX. The benchmark tables below give the results for all four proxies.">
</picture>

[Latency and memory](#mixed-api-and-persistent-https) · [Deploy under load](#two-apps-on-one-host) · [Sustained traffic](#sustained-traffic) · [All ten workloads](#complete-workload-sweep) · [Reproduce the charts](#run-the-comparison)

## Choose an image

| Image | Where to get it | Traffic |
|---|---|---|
| Native Go | Default Docker build in this checkout or [`forj deploy --domain`](#deploy-with-goforj) | HTTP, HTTPS, WebSockets, TCP, UDP |
| Go with pooled HTTP/1.1 | `--target pooled` or `--ingress pooled` | Same protocols, with [HTTP/1.1 limits](#pooled-http11) |
| NGINX with the Go management CLI | [v0.1.0 release](https://github.com/goforj/ingress/releases/tag/v0.1.0) or `--target nginx` | HTTP, HTTPS, WebSockets |

**Already running v0.1.0?** Route changes can interrupt requests on reused connections, including POSTs. Plan a [host-wide migration](docs/migrate-nginx.md) before relying on live updates. The Go preview switches routes without restarting the listener.

The charts use the pooled build. Choose `--ingress pooled` in the [GoForj CLI preview](#deploy-with-goforj) to try it. [Compare both Go images](bench/README.md#compare-the-two-go-images) or [test without a public domain](#test-from-source).

## Serve an app

Use a Linux Docker host with ports 80 and 443 free. Point your domain at the host and allow inbound TCP on both ports. This example uses a running container named `shop-app` that listens on port 3000. Replace `shop.example.com` with a domain you control.

### 1. Build the Go preview

From the root of this checkout, run the default build on the Docker host.

```sh
docker build -t forj-ingress:go .
```

<details>
<summary>Load the v0.1.0 NGINX release for compatibility testing</summary>

Run these commands on the Docker host. Choose `amd64` for x86-64 or `arm64` for ARM64. The release archives require no registry login.

```sh
arch=amd64
release=https://github.com/goforj/ingress/releases/download/v0.1.0
curl -fLO "$release/ingress-$arch.tar.gz" &&
  curl -fsSL "$release/SHA256SUMS" | grep " ingress-$arch.tar.gz$" | sha256sum -c - &&
  docker load -i "ingress-$arch.tar.gz"
```

Use `ghcr.io/goforj/ingress:v0.1.0` in step 2 to run this version.

</details>

### 2. Start the shared proxy

Run this once per host. The volume holds route configuration, ACME account state, and private keys. Restrict access and back it up before replacing the container.

```sh
docker run -d --name forj-ingress --restart unless-stopped --stop-timeout 35 \
  -p 80:80 -p 443:443 -v forj-ingress-data:/data \
  -v /etc/forj:/etc/forj:ro \
  forj-ingress:go
```

### 3. Connect the app

Create one network per project. Give the app a unique alias across all networks attached to the proxy. Only the proxy needs to publish ports on the host.

```sh
docker network create shop-ingress
docker network connect --alias shop-web shop-ingress shop-app
docker network connect shop-ingress forj-ingress
```

### 4. Register the hostname

Registration uses the Let's Encrypt production directory by default and accepts its [subscriber agreement](https://letsencrypt.org/repository/). The CLI checks that the upstream accepts TCP connections, then waits for ingress to activate the route.

```sh
docker exec forj-ingress ingress register --project shop \
  --domain shop.example.com --upstream shop-web:3000
```

The Go proxy starts certificate issuance in the background when you register the hostname. Retry `status` until it prints the domain, issuer, and expiry. Then check that the public URL returns the response you expect from the app.

```sh
docker exec forj-ingress ingress status --domain shop.example.com
curl -fsS https://shop.example.com/
```

For a second app, repeat steps 3 and 4 with its own network, alias, project name, and domain.

```mermaid
flowchart LR
    shop["shop.example.com"] -->|HTTPS| proxy["GoForj Ingress"]
    api["api.example.com"] -->|HTTPS| proxy
    proxy -->|shop-ingress network| web["shop-web:3000"]
    proxy -->|api-ingress network| app["api-web:8080"]
    proxy --- data[("/data<br/>Routes and certificates")]
```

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

Ingress expects direct client connections. It replaces incoming forwarding headers with the peer address and request details. Docker's embedded DNS resolves the upstream aliases.

### HTTPS on the host

Both Go images use [CertMagic](https://github.com/caddyserver/certmagic) to obtain and renew Let's Encrypt certificates. The default needs no configuration file. To use Cloudflare DNS validation, select a challenge type or supply a certificate, see [Configure HTTPS on the Docker host](docs/https.md). Every app keeps the same registration command.

**Upgrading an earlier Go preview?** CertMagic stores keys and certificates under `/data/certmagic`. The first switch from `/data/go-acme` needs new orders. [Plan the cutover](docs/migrate-nginx.md#update-an-existing-go-image) before replacing your proxy.

## Try native Go

From the repository root on the deployment host, run the command for the image you want.

```sh
docker build --target native -t forj-ingress:go .
docker build --target pooled -t forj-ingress:pooled .
```

For standalone Docker on a fresh host, replace the image in [step 2](#2-start-the-shared-proxy) with your chosen tag. For raw ports, use the [TCP and UDP example](#forward-tcp-and-udp) instead.

Active requests finish on their original upstream after a route change. Run `docker exec forj-ingress ingress drain --domain shop.example.com` to wait up to 30 seconds for the previous upstream's requests to finish. Shutdown allows 30 seconds for HTTP requests. WebSockets must reconnect after a restart.

### Pooled HTTP/1.1

The pooled image reuses buffers and upstream connections. It accepts GET, HEAD, POST, PUT, PATCH, DELETE, and OPTIONS on the pooled path. Other HTTP/1.1 methods receive 405. The listener accepts up to 2,048 concurrent connections. A route can open up to 2,048 upstream connections on demand. When all are busy, a request waits up to 250 ms for a connection before returning HTTP 502. HTTP/2 and protocol upgrades use Go's standard reverse proxy.

Earlier builds allowed 1,024 upstream connections per route. A repeat `forj deploy` reuses the installed proxy. [Update the pooled image](docs/migrate-nginx.md#update-an-existing-go-image) during maintenance to pick up the higher limit.

### Deploy with GoForj

With the [GoForj Compose preview](https://github.com/goforj/goforj/pull/453), run this from your project checkout to serve HTTPS on a fresh Docker host.

```sh
forj deploy --host deploy@shop.example.com --domain shop.example.com
forj deploy:status
```

On a fresh host, the CLI verifies the pinned source and builds standard Go Ingress. Later deployments reuse the shared proxy. Use `--ingress native` to require standard Go or `--ingress pooled` to select the [pooled HTTP/1.1 build](#pooled-http11). If another engine already serves the host, an explicit choice stops the deployment and leaves that proxy running.

To supply your own trusted Go image on a fresh host, omit `--ingress` and set `FORJ_INGRESS_IMAGE` to an image already on that host. This bypasses the verified build.

If your app also listens on port 7000, publish TCP and UDP on port 9000 with a separate project proxy.

```sh
forj deploy --publish 9000:7000/tcp --publish 9000:7000/udp
```

The ports bind to all IPv4 interfaces by default. Run `forj deploy --publish none` to close them while keeping HTTPS. Use `forj deploy:unroute` to withdraw only HTTPS.

## Forward TCP and UDP

Both Go images can route raw IPv4 traffic by protocol and port. The app handles encryption and authentication. Ingress reserves TCP ports 80, 443, and 18081.

### Give an app its own ports

Use a separate container when a project needs to add or remove ports independently of the host's HTTPS proxy. This example forwards TCP and UDP on port 9000 to a game server listening on port 7000. Start the game server on the Docker network `game` with the alias `game-server` first.

```sh
docker run -d --name game-ports --network game --read-only \
  --restart unless-stopped --stop-timeout 35 \
  -p 9000:9000/tcp -p 9000:9000/udp forj-ingress:go \
  serve --project game \
  --listeners '{"tcp:9000":"game-server:7000","udp:9000":"game-server:7000"}'
docker exec game-ports ingress health
```

On each start, Ingress checks the TCP connection and resolves the UDP destination. Test UDP with a real client. This mode needs no certificates or data volume. To change ports, recreate just this container with the new map. For live route updates, use the shared proxy below.

### Share listeners with HTTPS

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

On a shared proxy, supply the complete set of listeners for a project. Preview the route table with `check` before applying it.

```sh
listeners='{"tcp:9000":"game-server:7000","udp:9000":"game-server:7000"}'
docker exec forj-ingress ingress check --project game --listeners "$listeners" &&
  docker exec forj-ingress ingress register --project game --listeners "$listeners"
```

Each registration replaces the project's previous managed set. An empty object removes that set. Manually registered listeners keep their ports, so a conflict with one of them fails the update. The project's HTTPS route stays in place.

## Benchmarks

The **pooled Go preview**, Traefik 3.8.3, Caddy 2.11.9, and NGINX 1.30.9 ran one at a time on the same Linux host. Each proxy had two CPUs and the same backend. The client checked each reply before sending the next request.

Rates, p99 latency and CPU time are medians across trials. Peak memory is the highest sample across trials. Each chart column starts at zero and uses its own scale. These short runs measure [specific workloads](bench/README.md#interpret-the-numbers).

<!-- benchmarks:start -->

<details>
<summary>Standard and pooled Go with a supplied certificate</summary>

The [Go preview at `5e4b500`](https://github.com/goforj/ingress/commit/5e4b50079f418e4969d5f5e1b693a10bdd039f21) ran once per build. In each run, all four proxies served the same PEM certificate. The measurements exclude certificate issuance and renewal.

| Median rate | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| HTTPS requests/s, standard | 57,570 | 50,093 | 38,166 | 115,717 |
| HTTPS requests/s, pooled | 114,714 | 49,823 | 37,681 | 114,676 |
| New TLS connections/s, standard | 7,516 | 6,621 | 6,442 | 5,887 |
| New TLS connections/s, pooled | 8,066 | 6,654 | 6,446 | 5,901 |

Each proxy ran 2 trials per workload. The HTTPS test reused 512 connections for 5 seconds. The second test opened 15,000 fresh TLS connections with 16 clients. All trials finished without errors.

[Standard results](bench/records/certmagic-native/report.md) · [Pooled results](bench/records/certmagic-pooled/report.md) · [Latency, CPU and memory comparison](bench/records/certmagic-pooled/comparison.md)

</details>

### Mixed API and persistent HTTPS

The mixed API test used 128 clients cycling through two GETs, a 4 KiB POST and a request for a missing resource. The HTTPS test used 512 clients fetching 1 KiB responses over persistent TLS 1.3 connections. Both used HTTP/1.1. The [two 5-second trials](bench/records/tls-api-stable/report.md) ran in opposite proxy orders.

![Requests per second for mixed API and persistent HTTPS. The fastest rate in each row is bold.](docs/images/requests.svg)

With 128 API clients, GoForj served the most requests per second and used the least CPU time per request. NGINX had the lowest p99 latency and peak memory.

<picture>
  <source media="(max-width: 600px)" srcset="docs/images/mixed-api-compact.svg">
  <img src="docs/images/mixed-api.svg" alt="Mixed API latency, CPU time and memory for pooled GoForj, Traefik, Caddy and NGINX. The tables below give all the values.">
</picture>

<details>
<summary>Rates, latency, CPU and peak memory</summary>

| Requests/s | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| Mixed API, 128 clients | 141,712 | 58,028 | 42,195 | 137,956 |
| HTTPS, 512 clients | 114,310 | 49,847 | 37,941 | 114,710 |

| p99 latency (ms) | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| Mixed API, 128 clients | 1.98 | 7.55 | 7.85 | 1.49 |
| HTTPS, 512 clients | 6.31 | 21.62 | 22.99 | 5.47 |

| CPU per request (µs) | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| Mixed API, 128 clients | 14.03 | 34.27 | 47.10 | 14.44 |
| HTTPS, 512 clients | 17.46 | 39.77 | 52.33 | 17.39 |

| Peak memory (MiB) | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| Mixed API, 128 clients | 18.11 | 106.01 | 43.54 | 13.22 |
| HTTPS, 512 clients | 36.62 | 269.89 | 122.04 | 31.10 |

</details>

### HTTP redirects with the pooled listener

NGINX led at [4 clients](bench/records/redirect-4-stable/comparison.md). GoForj served the most redirects per second at [64 clients](bench/records/redirect-64-stable/comparison.md) and [512 clients](bench/records/redirect-512-stable/comparison.md).

![Redirects per second with 4, 64 and 512 persistent clients. The fastest rate in each row is bold.](docs/images/redirects.svg)

The [shared worker comparisons](bench/README.md#shared-redirect-workers) used two four-second trials at four clients and four eight-second trials at each higher count. The client checked the HTTPS destination and status code for every GET. Traefik returned 301 and the other proxies returned 308.

<details>
<summary>Rates, latency, CPU and peak memory</summary>

| Redirects/s | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| [4 clients](bench/records/redirect-4-stable/comparison.md) | 227,886 | 133,122 | 138,854 | 271,614 |
| [64 clients](bench/records/redirect-64-stable/comparison.md) | 432,723 | 147,285 | 150,422 | 412,181 |
| [512 clients](bench/records/redirect-512-stable/comparison.md) | 449,360 | 133,623 | 151,975 | 402,276 |

| p99 latency (ms) | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| [4 clients](bench/records/redirect-4-stable/comparison.md) | 0.04 | 0.13 | 0.13 | 0.03 |
| [64 clients](bench/records/redirect-64-stable/comparison.md) | 0.30 | 1.85 | 1.87 | 0.20 |
| [512 clients](bench/records/redirect-512-stable/comparison.md) | 1.71 | 9.96 | 6.52 | 1.72 |

| CPU per request (µs) | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| [4 clients](bench/records/redirect-4-stable/comparison.md) | 7.16 | 14.67 | 13.99 | 5.74 |
| [64 clients](bench/records/redirect-64-stable/comparison.md) | 4.61 | 13.48 | 13.15 | 4.84 |
| [512 clients](bench/records/redirect-512-stable/comparison.md) | 4.44 | 14.89 | 13.07 | 4.96 |

| Peak memory (MiB) | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| [4 clients](bench/records/redirect-4-stable/comparison.md) | 7.44 | 38.57 | 23.72 | 5.14 |
| [64 clients](bench/records/redirect-64-stable/comparison.md) | 6.73 | 44.18 | 25.00 | 5.96 |
| [512 clients](bench/records/redirect-512-stable/comparison.md) | 12.25 | 64.01 | 38.27 | 9.60 |

</details>

### Complete workload sweep

The [pooled build at `486fcca`](https://github.com/goforj/ingress/commit/486fccaabb65c4ecd4469b97a4a3f2bd06413183) passed 10 of 10 workloads. This [separate run](bench/observations/pooled-sweep-486fcca/report.md) used 4 trials per proxy, alternating proxy order. Rates are medians. The last row counts connections that still responded after the idle interval.

![Verified operations per second and idle connection counts across all ten workloads.](docs/images/workloads.svg)

Stock Caddy has no raw TCP or UDP listener. **FAIL** means at least one trial failed verification. [TCP and UDP by client count](bench/README.md#tcp-and-udp-by-client-count) · [Error counts](bench/observations/pooled-sweep-486fcca/report.md#total-errors) · [Samples](bench/observations/pooled-sweep-486fcca/samples.jsonl) · [CSV](bench/observations/pooled-sweep-486fcca/results.csv)

<details>
<summary>Workload sizes and all values</summary>

| Operations/s | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| HTTPS, 1 KiB | 105,679 | 47,838 | 36,625 | 100,784 |
| Mixed API | 123,542 | 54,338 | 40,082 | 121,122 |
| Upload, 1 MiB | 2,867 | 2,815 | 2,685 | 1,897 |
| Download, 1 MiB | 2,300 | 2,284 | 2,283 | 1,160 |
| Event streams | 315 | 315 | 315 | 314 |
| Fresh TLS connections | 8,262 | 6,718 | 6,324 | 5,653 |
| HTTP redirects | 390,760 | 139,569 | 142,700 | 365,952 |
| TCP relay | 160,349 | 125,598 | N/A | 148,705 |
| UDP echoes | 211,941 | FAIL | N/A | 193,821 |
| Idle connections (count) | 10,000 | 10,000 | N/A | 10,000 |

</details>

### Two apps on one host

Standard Go Ingress completed all **2,711,000 requests with no retries**. We updated one app, rejected an unhealthy release and rolled back while the second app kept serving.

**Missed requests** include requests the client could not send. The ramp reached 20,000 requests/sec. The slow app held about 1,600 requests open.

| Image | Deploy | Ramp | Slow app |
|---|---:|---:|---:|
| Go native | 0 | 0 | 0 |
| Go pooled | 0 | 0 | 27,943 |
| Traefik | N/A | 0 | 556,603 |
| Caddy | N/A | 0 | 0 |
| NGINX | 4 | 63,957 | 0 |

Traefik reached the 256 MiB memory limit in the slow test. N/A means the proxy had static routes during the comparison. NGINX used the v0.1.0 release.

In [follow-up tests](bench/observations/forj-deploy-856b4f73/report.md), the new Go default verified all 1,055,000 requests during deployment. The updated pooled build verified all 681,000 requests in the slow-app test. The table above preserves the original five-image comparison.

[See latency and memory](bench/observations/forj-deploy-7cd30aa/report.md) · [Run the test](bench/deploy/README.md)

<!-- benchmarks:end -->

### Sustained traffic

In a [22-hour run](bench/soaks/validated-22h/report.md) of the shared proxy, standard Go Ingress handled **5,356,611 exchanges with zero traffic errors**. It switched backends 264 times and renewed a short-lived certificate 131 times through a private issuer.

The clients sent traffic at fixed rates and skipped ticks when a reply ran late. Standard Go completed 99.952% of its schedule. All five proxies finished without traffic errors. The chart shows anonymous memory sampled once a minute.

<picture>
  <source media="(max-width: 600px)" srcset="bench/soaks/validated-22h/memory-compact.svg">
  <img src="bench/soaks/validated-22h/memory.svg" alt="Memory samples for both Go builds, Traefik, Caddy and NGINX over 22 hours. Standard Go peaked at 11.74 MiB.">
</picture>

[CLI images tested for four hours](bench/soaks/cli-55c7aad-4h/report.md) · [Earlier client errors](bench/observations/initial-23h/report.md) · [Run the test](bench/README.md#run-a-soak-test)

### Run the comparison

Replace `docker@lab` with your [Linux Docker host](bench/README.md#set-up-the-lab). These commands reproduce the chart workloads. The runner prints all four proxies side by side and saves the results in Markdown and CSV.

```sh
./bench/run --host docker@lab --pooled --cases http --clients 512 --seconds 8 --repeat 4
./bench/run --host docker@lab --pooled --cases tls api --seconds 5 --repeat 2
./bench/run --host docker@lab --pooled --seconds 7 --repeat 4 \
  --cases tls api upload download events churn http tcp udp hold
```

To exercise route changes and certificate renewal over several hours, run the [mixed traffic soak test](bench/README.md#run-a-soak-test).

### 2,000 active HTTPS clients

In an [earlier test](bench/observations/tls2k-busy/report.md), the pooled listener rejected requests when all 1,024 upstream connections were busy. It now waits up to 250 ms for a connection. All four proxies completed the [two 15-second follow-up trials](bench/records/tls2k-wait/report.md) with zero errors.

### Earlier experiments

<details>
<summary>Implementation changes and their measurements</summary>

| Question | Recorded evidence |
|---|---|
| How did the first four-proxy run compare? | [Original report and image digests](bench/observations/four-proxy/report.md) |
| Why keep 128 idle connections per route in native Go? | [Burst latency, shared-host costs and the four-proxy comparison](bench/experiments/README.md#idle-connections-in-native-go) |
| Why use an 8 KiB upstream buffer? | [Throughput and latency](bench/records/forward-8k/comparison.md) and [write counts](bench/records/api-writes-8k/comparison.md) |
| How does handing off a buffered response affect large downloads? | [Response buffer comparison](bench/records/response-swap/comparison.md) |
| How did recycling TLS writers affect memory? | [Buffer reuse comparison](bench/records/https-memory-reuse/comparison.md) |
| Why keep a separate streaming path? | [Download throughput with the discarded direct forwarding experiment](bench/records/response-direct/comparison.md) |
| What changed when GoForj skipped unnecessary header cleanup? | [Mixed API and persistent HTTPS](bench/records/headers-after/comparison.md) |
| How does the pooled Go image compare with NGINX? | [HTTPS, API, transfers, events, and fresh TLS connections](bench/records/pooled-native-clean/report.md) |
| How does the standard Go image handle raw connections? | [HTTP redirects, TCP, 10,000 idle connections, and UDP](bench/records/native-transport/report.md) |
| What changed when we reused the hostname and IP buffer? | [Allocations and garbage collection](bench/records/pooled-profile-after/comparison.md) |
| How do idle connections affect memory use? | [TCP buffer comparison](bench/records/tcp-pooled/comparison.md) |

</details>

## Test from source

Run the same module checks and benchmark replay as CI with Go 1.26 or later, a C compiler for the race detector, and Python 3.10 or later. These checks require no Docker host. CertMagic and its ACME client require Go 1.26 for both Go images.

```sh
./bench/verify
```

To test automatic HTTPS, HTTP-01, TLS-ALPN-01 and certificate rotation, build the default image and run the smoke test with OpenSSL installed. It uses a private ACME server on a temporary Docker network and publishes no host ports.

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
