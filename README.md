<h1 id="goforj-ingress" align="center">
  <picture>
    <source media="(max-width: 600px)" srcset="docs/images/ingress-compact.svg">
    <img src="docs/images/ingress.svg" width="100%" alt="GoForj Ingress">
  </picture>
</h1>

<p align="center">
  <strong>Serve multiple apps on one IP with automatic HTTPS.</strong>
</p>

<p align="center">
  GoForj Ingress is a fast, standalone reverse proxy written in Go.<br>
  It routes HTTPS and WebSockets by domain and <a href="#forward-tcp-and-udp">TCP and UDP</a> by port.<br>
  Use it with any Docker app. No GoForj project or Docker socket required.
</p>

<p align="center">
  <a href="#serve-an-app">Docker setup</a> ·
  <a href="#deploy-with-goforj">GoForj CLI</a> ·
  <a href="#benchmarks">Benchmarks</a>
</p>

## Routing under load

When you deploy a new version of `shop.example.com`, Ingress sends new requests to it while active requests finish on the old version. Other apps on the host keep serving traffic.

- **Standard Go** served [1,055,000 requests](bench/observations/forj-deploy-856b4f73/report.md) with **zero misses or retries** during deployment and rollback.
- **[Pooled Go](#pooled-http11)** handled **449,360 HTTP redirects per second** with 512 clients on two CPUs.

<picture>
  <source media="(max-width: 600px)" srcset="docs/images/throughput-compact.svg">
  <img src="docs/images/throughput.svg" alt="Requests per second for pooled GoForj, Traefik, Caddy and NGINX. GoForj led on redirects and mixed API requests. NGINX narrowly led on HTTPS.">
</picture>

## Serve an app

Point your domain at a Linux Docker host and open TCP ports 80 and 443. [Testing without public DNS?](#try-native-go)

### Start Ingress once per host

Docker builds v0.2.0 from GitHub. If you [load a prebuilt image](#prebuilt-images), skip `docker build`.

```sh
docker build -t forj-ingress:v0.2.0 'https://github.com/goforj/ingress.git#v0.2.0' &&
  docker run -d --name forj-ingress --restart unless-stopped --stop-timeout 35 \
    -p 80:80 -p 443:443 -v forj-ingress-data:/data \
    -v /etc/forj:/etc/forj:ro forj-ingress:v0.2.0
```

Keep `forj-ingress-data` private and backed up. It holds your routes and certificate keys. Set any [custom HTTPS policy](docs/https.md) before registering a domain.

### Connect an app

Replace the example network, domain and internal address with your app's values. Only Ingress needs public ports.

<details>
<summary>Create a private network for an existing container</summary>

If your app has no dedicated network, create one and give the running container `shop-app` the alias `shop-web`.

```sh
docker network create shop-ingress
docker network connect --alias shop-web shop-ingress shop-app
```

</details>

Registering a domain accepts the [Let's Encrypt subscriber agreement](https://letsencrypt.org/repository/). Ingress checks the app, then requests and renews its certificate.

```sh
docker network connect shop-ingress forj-ingress
docker exec forj-ingress ingress register --project shop \
  --domain shop.example.com --upstream shop-web:3000
```

Once the certificate is ready, open `https://shop.example.com`. Repeat this step for each app with its own project, domain, network and unique upstream name.

<details>
<summary>Check the certificate and test the route</summary>

Issuance runs in the background. Retry `status` until it shows the issuer and expiry, then check the app's response.

```sh
docker exec forj-ingress ingress status --domain shop.example.com
curl -fsS https://shop.example.com/
```

</details>

## Deploy with GoForj

Point your domain at a Linux host you can reach over SSH. In a project using the [GoForj CLI preview](https://github.com/goforj/goforj/pull/453), substitute your host and domain.

```sh
forj deploy \
  --host deploy@192.0.2.1 \
  --domain shop.example.com
```

On a fresh host, the CLI verifies the pinned source and builds standard Go Ingress. Existing hosts keep their proxy.

Check the route with `forj deploy:status`. Run `forj deploy` for later releases. Each project can share the proxy by supplying its own domain.

## Manage routes

A project owns one hostname. Registering another for that project replaces its old route. Other projects cannot claim the name while the route exists.

```sh
docker exec forj-ingress ingress list
# [{"project":"shop","domain":"shop.example.com","upstream":"shop-web:3000"}]
```

To switch to a running container named `shop-next`, connect it with a new alias and preview the change. Keep the old app running until `drain` succeeds.

```sh
docker network connect --alias shop-v2 shop-ingress shop-next
docker exec forj-ingress ingress check --project shop \
  --domain shop.example.com --upstream shop-v2:3000
```

Confirm that the preview points to `shop-v2:3000`. Then switch the route and wait for active requests.

```sh
docker exec forj-ingress ingress register --project shop \
  --domain shop.example.com --upstream shop-v2:3000 &&
  docker exec forj-ingress ingress drain --domain shop.example.com
```

Active requests finish on the old upstream. Both `drain` and shutdown allow 30 seconds for HTTP requests to finish. WebSockets must reconnect after a restart.

<details>
<summary>Health checks, route removal and proxy replacement</summary>

Run `docker exec forj-ingress ingress health` to check that the proxy has an active configuration. Management commands require trusted Docker access.

Remove a project's routes before disconnecting its network. Removing a route leaves the app and certificate state in place.

```sh
docker exec forj-ingress ingress remove --project shop --domain shop.example.com &&
  docker network disconnect shop-ingress forj-ingress
```

When recreating the proxy, reuse its data volume and reconnect each network. Ingress uses Docker DNS to resolve aliases. It expects direct client connections and replaces incoming forwarding headers with the peer address and request details.

</details>

### HTTPS on the host

Both Go images use [CertMagic](https://github.com/caddyserver/certmagic) to issue and renew certificates. Default HTTPS needs no configuration file. [Configure the host](docs/https.md) to choose a challenge, use Cloudflare DNS or supply your own certificate.

If you used an earlier Go preview, switching from `/data/go-acme` to `/data/certmagic` requires new certificate orders. [Plan the cutover](docs/migrate-nginx.md#update-an-existing-go-image).

## Choose an image

| Image | Docker build | GoForj CLI | Traffic |
|---|---|---|---|
| [Standard Go](#start-ingress-once-per-host) | Default | Default on new hosts | HTTP, HTTPS, WebSockets, TCP, UDP |
| [Pooled Go](#pooled-http11) | --target pooled | --ingress pooled | Same protocols, with HTTP/1.1 limits |
| [NGINX v0.1.0](https://github.com/goforj/ingress/releases/tag/v0.1.0) | Release archive | Existing hosts | HTTP, HTTPS, WebSockets |

**Existing hosts keep their proxy.** An NGINX v0.1.0 reload can interrupt requests, including POSTs. [Plan a host-wide migration](docs/migrate-nginx.md) before switching to Go.

<details>
<summary>Require a specific engine or supply your own image</summary>

Use `--ingress native` or `--ingress pooled` to require that engine. If a different one already serves the host, the CLI stops the deployment and leaves the running proxy in place.

To use a trusted Go image already on a fresh host, set `FORJ_INGRESS_IMAGE` for the first deployment and omit `--ingress`. This bypasses the verified build. For NGINX compatibility testing, build this checkout with `--target nginx`.

</details>

### Prebuilt images

Run this on the Docker host to download the matching [release archive](https://github.com/goforj/ingress/releases/tag/v0.2.0), verify its checksum and load the image. No registry login is required.

```sh
version=v0.2.0
suffix=''
arch=$(docker version --format '{{.Server.Arch}}')
archive="ingress$suffix-$arch.tar.gz"
release="https://github.com/goforj/ingress/releases/download/$version"
curl -fsSLO "$release/$archive" &&
  curl -fsSL "$release/SHA256SUMS" | grep -F "  $archive" | sha256sum -c - &&
  docker load -i "$archive" &&
  docker tag "ghcr.io/goforj/ingress:$version$suffix" "forj-ingress:$version$suffix"
```

Start the proxy with the [`docker run` command](#start-ingress-once-per-host).

### Pooled HTTP/1.1

The pooled build reuses buffers and upstream connections. HTTP/2 and protocol upgrades use Go's standard reverse proxy. [Compare the two Go images](bench/README.md#compare-the-two-go-images).

- The pooled path accepts GET, HEAD, POST, PUT, PATCH, DELETE and OPTIONS. Other HTTP/1.1 methods return 405.
- The listener accepts 2,048 concurrent connections. Each route can open 2,048 upstream connections. When all are busy, a request waits up to 250 ms before returning 502.
- Earlier builds limited each route to 1,024 upstream connections. [Update the image](docs/migrate-nginx.md#update-an-existing-go-image) during maintenance to raise the limit.

Build with `--target pooled` or set `suffix='-pooled'` in the [archive download](#prebuilt-images). Use `forj-ingress:v0.2.0-pooled` as the image tag in the [startup commands](#start-ingress-once-per-host).

## Forward TCP and UDP

Both Go builds forward raw IPv4 traffic. **The app handles encryption and authentication.** TCP ports 80, 443 and 18081 are reserved.

With the [GoForj CLI preview](#deploy-with-goforj), publish port 9000 for an app that listens on 7000.

```sh
forj deploy --publish 9000:7000/tcp --publish 9000:7000/udp
```

These ports bind to **all IPv4 interfaces** by default. Run `forj deploy --publish none` to close them and keep HTTPS. Use `forj deploy:unroute` to withdraw only HTTPS.

### Give an app its own ports

For standalone Docker, use a separate proxy to change ports independently of HTTPS. [Build](#start-ingress-once-per-host) or [load](#prebuilt-images) the image first. Start the game server on the `game` network with the alias `game-server`.

```sh
docker run -d --name game-ports --network game --read-only \
  --restart unless-stopped --stop-timeout 35 \
  -p 9000:9000/tcp -p 9000:9000/udp forj-ingress:v0.2.0 \
  serve --project game \
  --listeners '{"tcp:9000":"game-server:7000","udp:9000":"game-server:7000"}'
docker exec game-ports ingress health
```

This proxy needs no certificate or volume. It checks TCP connectivity and resolves the UDP address at startup. Test UDP with a real client. Recreate only this container to change its ports.

### Share listeners with HTTPS

<details>
<summary>Route HTTPS, TCP and UDP through one container</summary>

Publish only the ports you need. Adding ports later requires recreating the proxy. After [building the image](#start-ingress-once-per-host), use this command in place of the original `docker run`.

```sh
docker run -d --name forj-ingress --restart unless-stopped --stop-timeout 35 \
  -v forj-ingress-data:/data -v /etc/forj:/etc/forj:ro \
  -p 80:80 -p 443:443 -p 9000:9000/tcp -p 9000:9000/udp \
  forj-ingress:v0.2.0
```

[Connect the app network](#connect-an-app) and use the alias `game-server`. Register each listener separately.

```sh
docker exec forj-ingress ingress register --project game \
  --listen tcp:9000 --upstream game-server:7000
docker exec forj-ingress ingress register --project game \
  --listen udp:9000 --upstream game-server:7000
```

Register a different upstream to switch traffic. Established TCP streams stay on the old upstream. UDP drops old associations. Each UDP listener tracks up to 1,024 client addresses and expires idle associations after five seconds.

Remove one listener without changing the others.

```sh
docker exec forj-ingress ingress remove --project game --listen udp:9000
```

</details>

<details>
<summary>Manage listeners from a deployment script</summary>

Supply the complete set of managed listeners for the project. Preview the route table with `check` before applying it.

```sh
listeners='{"tcp:9000":"game-server:7000","udp:9000":"game-server:7000"}'
docker exec forj-ingress ingress check --project game --listeners "$listeners" &&
  docker exec forj-ingress ingress register --project game --listeners "$listeners"
```

Each registration replaces the previous managed set. An empty object removes that set. A conflict with a manual listener fails the update. The project's HTTPS route stays in place.

</details>

## Benchmarks

The [throughput tests](#routing-under-load) ran the **pooled Go build**, Traefik 3.8.3, Caddy 2.11.9 and NGINX 1.30.9 one at a time on the same Linux host. Each proxy had two CPUs and the same backend. The client checked every response.

Rates, p99 latency and CPU time are medians. Peak memory is the highest sample. Each bar starts at zero and scales to the largest value in its column. [How to read the results](bench/README.md#interpret-the-numbers)

<!-- benchmarks:start -->

### Two apps on one host

Standard Go served **2,711,000 requests with no misses or retries** across three tests. We deployed one app, rejected a release that failed to start and rolled back while a second app kept serving.

<details>
<summary>Missed requests during deployment, rising traffic and a slow upstream</summary>

The ramp reached 20,000 requests per second. The slow app held about 1,600 requests open. Misses include requests the client could not send.

| Image | Deploy | Ramp | Slow app |
|---|---:|---:|---:|
| Go native | 0 | 0 | 0 |
| Go pooled | 0 | 0 | 27,943 |
| Traefik | N/A | 0 | 556,603 |
| Caddy | N/A | 0 | 0 |
| NGINX | 4 | 63,957 | 0 |

N/A marks static routes. Traefik reached its 256 MiB memory limit in the slow test. NGINX used the v0.1.0 release.

In [follow-up tests](bench/observations/forj-deploy-856b4f73/report.md), the CLI selected standard Go on a fresh host and verified all 1,055,000 requests during deployment. The updated pooled build verified all 681,000 requests with the slow app. The table shows the original runs.

[Latency and memory](bench/observations/forj-deploy-7cd30aa/report.md) · [Run the test](bench/deploy/README.md)

</details>

### Mixed API and persistent HTTPS

With 128 API clients, pooled GoForj led on throughput and used the least CPU per request. NGINX had the lowest p99 latency and peak memory. Their persistent HTTPS rates were within 0.4% of each other.

<picture>
  <source media="(max-width: 600px)" srcset="docs/images/mixed-api-compact.svg">
  <img src="docs/images/mixed-api.svg" alt="Mixed API results for pooled GoForj, Traefik, Caddy and NGINX. Lower values are better. Exact values follow in the tables.">
</picture>

<details>
<summary>API and HTTPS rates, latency, CPU and memory</summary>

Each API client cycled through two GETs, a 4 KiB POST and a missing resource. The HTTPS test used 512 clients fetching 1 KiB responses over persistent TLS 1.3 connections. Both used HTTP/1.1. The [two 5-second trials](bench/records/tls-api-stable/report.md) reversed the proxy order. [Compact rate table](docs/images/requests.svg)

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

NGINX led at [4 clients](bench/records/redirect-4-stable/comparison.md). GoForj led at [64 clients](bench/records/redirect-64-stable/comparison.md) and [512 clients](bench/records/redirect-512-stable/comparison.md).

![Verified HTTP redirects per second for each proxy at 4, 64 and 512 clients. Bold marks the highest rate.](docs/images/redirects.svg)

<details>
<summary>Redirect rates, latency, CPU and memory</summary>

The [redirect tests](bench/README.md#shared-redirect-workers) ran two four-second trials at four clients and four eight-second trials at each higher count. The client checked each destination and status code. Traefik returned 301 and the others returned 308.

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

The [pooled build](https://github.com/goforj/ingress/commit/486fccaabb65c4ecd4469b97a4a3f2bd06413183) passed 10 of 10 workloads in a [separate run](bench/observations/pooled-sweep-486fcca/report.md) with 4 trials per proxy. Bold marks the highest rate in each row. The last row counts connections that still responded after the idle interval.

<picture>
  <source media="(max-width: 600px)" srcset="docs/images/workloads-compact.svg">
  <img src="docs/images/workloads.svg" alt="Verified operations per second and idle connections for GoForj, Traefik, Caddy and NGINX across ten workloads.">
</picture>

N/A means stock Caddy lacks a TCP or UDP listener. FAIL means at least one trial failed verification.

<details>
<summary>Workload sizes, results and raw samples</summary>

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

[TCP and UDP by client count](bench/README.md#tcp-and-udp-by-client-count) · [Error counts](bench/observations/pooled-sweep-486fcca/report.md#total-errors) · [Samples](bench/observations/pooled-sweep-486fcca/samples.jsonl) · [CSV](bench/observations/pooled-sweep-486fcca/results.csv)

</details>

<details>
<summary>Standard and pooled Go with a supplied certificate</summary>

Both [Go builds](https://github.com/goforj/ingress/commit/5e4b50079f418e4969d5f5e1b693a10bdd039f21), Traefik, Caddy and NGINX served the same PEM certificate. The measurements exclude issuance and renewal.

| Median rate | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| HTTPS requests/s, standard | 57,570 | 50,093 | 38,166 | 115,717 |
| HTTPS requests/s, pooled | 114,714 | 49,823 | 37,681 | 114,676 |
| New TLS connections/s, standard | 7,516 | 6,621 | 6,442 | 5,887 |
| New TLS connections/s, pooled | 8,066 | 6,654 | 6,446 | 5,901 |

The tests reused 512 connections for 5 seconds or opened 15,000 new connections with 16 clients. Each proxy passed 2 trials per workload.

[Standard results](bench/records/certmagic-native/report.md) · [Pooled results](bench/records/certmagic-pooled/report.md) · [Latency, CPU and memory comparison](bench/records/certmagic-pooled/comparison.md)

</details>

<!-- benchmarks:end -->

### Sustained traffic

In [22 hours](bench/soaks/validated-22h/report.md), standard Go handled **5,356,611 exchanges with zero traffic errors**, switched backends 264 times and renewed a short-lived certificate 131 times through a private issuer.

<picture>
  <source media="(max-width: 600px)" srcset="docs/images/memory-compact.svg">
  <img src="docs/images/memory.svg" alt="Anonymous memory over 22 hours for both Go builds, Traefik, Caddy and NGINX. Standard Go peaked at 11.74 MiB.">
</picture>

All five proxies finished without traffic errors. The clients skipped scheduled requests when a previous reply ran late. Standard Go completed 99.952% of its schedule.

[Four-hour CLI test](bench/soaks/cli-55c7aad-4h/report.md) · [Earlier errors](bench/observations/initial-23h/report.md) · [Run a soak test](bench/README.md#run-a-soak-test)

### Run the comparison

Replace `docker@lab` with a [Linux Docker host](bench/README.md#set-up-the-lab). These commands repeat the featured workloads and save results for all four proxies in Markdown and CSV.

```sh
./bench/run --host docker@lab --pooled --cases http --clients 512 --seconds 8 --repeat 4
./bench/run --host docker@lab --pooled --cases tls api --seconds 5 --repeat 2
./bench/run --host docker@lab --pooled --seconds 7 --repeat 4 \
  --cases tls api upload download events churn http tcp udp hold
```

[Improve a workload](bench/README.md#improve-a-workload) · [Benchmark guide](bench/README.md) · [Earlier experiments](bench/README.md#earlier-experiments)

## Test from source

Run the race tests, vet and benchmark replay with Go 1.26 or later, a C compiler and Python 3.10 or later. These checks run without Docker.

```sh
./bench/verify
```

### Try native Go

On a Linux Docker host with Go and OpenSSL, test HTTPS and raw ports privately. The HTTPS test uses a temporary ACME server for HTTP-01, TLS-ALPN-01 and certificate rotation. It publishes no host ports.

```sh
docker build -t forj-ingress:dev .
./smoke.sh forj-ingress:dev
./bench/smoke-ports forj-ingress:dev
```

For the pooled build, add `--target pooled` to the build command. Set `TEST_RENEWAL=1` on the HTTPS test to wait for a five-minute certificate to renew.

[Release images](docs/releasing.md) · [MIT license](LICENSE)
