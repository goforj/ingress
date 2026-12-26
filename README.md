<h1 id="goforj-ingress" align="center"><img src="docs/images/ingress.svg" width="100%" alt="GoForj Ingress"></h1>

**GoForj Ingress** routes HTTPS and WebSocket traffic to apps that share a Docker host. Connect the proxy to each app's private network and register a hostname. Ingress issues and renews certificates without access to the Docker socket. Your apps can use any framework.

[Install the release](#install-the-image) · [Serve an app](#serve-an-app) · [Manage routes](#manage-routes) · [Try native Go](#try-native-go) · [Benchmarks](#benchmarks)

## Native Go preview

The [v0.1.0 release](#install-the-image) uses NGINX and a Go management CLI. The [native Go preview](https://github.com/goforj/ingress/tree/bench/ingress-workloads#try-native-go) runs the proxy itself in Go and adds [TCP and UDP listeners](https://github.com/goforj/ingress/tree/bench/ingress-workloads#forward-tcp-and-udp).

The preview's [pooled HTTP/1.1 build](https://github.com/goforj/ingress/tree/bench/ingress-workloads#pooled-http11) served **449,360 HTTP redirects per second** with 512 clients and two CPUs. It also led on mixed API throughput. GoForj and NGINX were within 0.4% on persistent HTTPS.

<picture>
  <source media="(max-width: 600px)" srcset="docs/images/throughput-compact.svg">
  <img src="docs/images/throughput.svg" alt="Verified requests per second for GoForj, Traefik, Caddy and NGINX. The benchmark tables below give the results for all four proxies.">
</picture>

[Latency and memory](#benchmarks) · [Deploy under load](#two-apps-on-one-host) · [Sustained traffic](#sustained-traffic) · [All ten workloads](#complete-workload-sweep) · [Reproduce the charts](https://github.com/goforj/ingress/blob/02c5e6c916543928e8bc71a2f4e9a6889c1ce5dd/README.md#run-the-comparison)

## Install the image

Download the [v0.1.0 release](https://github.com/goforj/ingress/releases/tag/v0.1.0) on the Docker host. These public archives work without a registry login. Use `arm64` for Linux ARM64 or `amd64` for Linux x86-64.

```sh
arch=amd64
release=https://github.com/goforj/ingress/releases/download/v0.1.0
curl -fLO "$release/ingress-$arch.tar.gz" &&
  curl -fsSL "$release/SHA256SUMS" | grep " ingress-$arch.tar.gz$" | sha256sum -c - &&
  docker load -i "ingress-$arch.tar.gz"
```

## Serve an app

Use a Linux Docker host with ports 80 and 443 available. Point your domain at the host and allow inbound TCP on both ports. Registration uses the Let's Encrypt production directory by default and accepts its [subscriber agreement](https://letsencrypt.org/repository/). Use a domain you control.

The example assumes a container named `shop-app` already listens on port 3000. Replace `shop.example.com` with your domain. Create the shared proxy once.

```sh
docker run -d --name forj-ingress --restart unless-stopped \
  -p 80:80 -p 443:443 -v forj-ingress-data:/data \
  ghcr.io/goforj/ingress:v0.1.0
```

Connect a separate network for each project. Use a unique alias on the shared proxy.

```sh
docker network create shop-ingress
docker network connect --alias shop-web shop-ingress shop-app
docker network connect shop-ingress forj-ingress
docker exec forj-ingress ingress register --project shop \
  --domain shop.example.com --upstream shop-web:3000
```

Registration checks that the upstream accepts TCP connections and waits for NGINX to activate the route. Certificate issuance runs in the background. Retry `status` until it shows the domain, issuer and expiry, then check the app's response.

```sh
docker exec forj-ingress ingress status --domain shop.example.com
curl -fsS https://shop.example.com/
```

Repeat the network and registration steps for each additional app. Give it a different network, alias, project name and hostname.

## Manage routes

A project owns one domain. Registering another name for that project replaces the previous route. Other projects cannot claim that domain while the route exists.

Use `list` to see the active routes. Preview a change with `check` before applying it with `register`.

```sh
docker exec forj-ingress ingress list
# [{"project":"shop","domain":"shop.example.com","upstream":"shop-web:3000"}]
docker exec forj-ingress ingress check --project shop \
  --domain shop.example.com --upstream shop-web:3000
```

When retiring an app, remove its route before disconnecting the proxy from the network.

```sh
docker exec forj-ingress ingress remove --project shop --domain shop.example.com
docker network disconnect shop-ingress forj-ingress
```

The management commands require trusted Docker access. Removing a route keeps certificate state and leaves the app running. Keep the data volume private and back it up before replacing the proxy. It contains private keys, ACME account state and route configuration. Keep the same volume and reconnect the project networks when recreating the proxy.

The proxy expects direct client connections. It replaces inbound forwarding headers with the peer address and request details. The default network resolver is Docker's embedded DNS. For a private ACME server, set `INGRESS_ACME_DIRECTORY` to its HTTPS directory URL and mount the trusted root at `/etc/ingress/ca.pem`.

## Try native Go

### Deploy with the GoForj CLI preview

From a GoForj project using the [Compose deployment preview](https://github.com/goforj/goforj/pull/453), point your domain at a fresh Docker host and run one command.

```sh
forj deploy \
  --host deploy@shop.example.com \
  --domain shop.example.com \
  --ingress native
```

Use `--ingress native` for Go's standard HTTP server. It completed every request in the [two-app deployment tests](#two-apps-on-one-host). The throughput charts feature the pooled build. Select it with `--ingress pooled` on the first deployment. Review its [HTTP/1.1 limits](https://github.com/goforj/ingress/blob/02c5e6c916543928e8bc71a2f4e9a6889c1ce5dd/README.md#pooled-http11) and [compare both Go builds](https://github.com/goforj/ingress/blob/02c5e6c916543928e8bc71a2f4e9a6889c1ce5dd/bench/README.md#compare-the-two-go-images).

The CLI verifies the pinned Go modules and builds the image on the host. Run `forj deploy` for later releases. Other projects can share the proxy with `--domain`. The first managed HTTPS deployment defaults to NGINX v0.1.0. Choosing a different proxy leaves the existing installation in place and stops the deployment.

If your app also listens on port 7000, forward TCP and UDP from port 9000 through a separate project proxy.

```sh
forj deploy \
  --publish 9000:7000/tcp \
  --publish 9000:7000/udp
forj deploy:status
```

These ports bind to **all IPv4 interfaces** by default. Your app handles encryption and authentication. Run `forj deploy --publish none` to close them and keep HTTPS. See [how to route traffic to a named app](https://github.com/goforj/goforj/blob/7cd30aa9204bc2051b0910152e4859455d88992e/docs/context/compose-deployment.md#publish-tcp-and-udp-ports).

### Test the pooled preview privately

To try the pooled Go build on a Linux Docker host, clone the preview branch and run the private HTTPS test. It starts two routes, checks certificate issuance, restarts the proxy and verifies that the remaining route still works. It publishes no host ports.

```sh
git clone --single-branch --branch bench/ingress-workloads https://github.com/goforj/ingress.git
cd ingress
docker build --target pooled -t forj-ingress:pooled .
./smoke.sh forj-ingress:pooled
```

See the [HTTP/1.1 limits](https://github.com/goforj/ingress/tree/bench/ingress-workloads#pooled-http11) before choosing the pooled build. Use `--target native` for Go's standard HTTP server.

## Benchmarks

The **pooled Go preview**, Traefik 3.8.3, Caddy 2.11.9, and NGINX 1.30.9 ran one at a time on the same Linux host. Each proxy had two CPUs and the same backend. The client checked each response before sending the next request. The charts show [short, closed-loop tests](https://github.com/goforj/ingress/blob/02c5e6c916543928e8bc71a2f4e9a6889c1ce5dd/bench/README.md#interpret-the-numbers). Each chart column starts at zero and uses its own scale. Rates, p99 latency and CPU time are medians across trials. Peak memory is the highest sample across trials.

### Mixed API and persistent HTTPS

The mixed API test used 128 clients cycling through two GETs, a 4 KiB POST and a request for a missing resource. The HTTPS test used 512 clients fetching 1 KiB responses over persistent TLS 1.3 connections. Both used HTTP/1.1. The [two 5-second trials](https://github.com/goforj/ingress/blob/02c5e6c916543928e8bc71a2f4e9a6889c1ce5dd/bench/records/tls-api-stable/report.md) ran in opposite proxy orders.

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

### HTTP redirects

NGINX led at [4 clients](https://github.com/goforj/ingress/blob/02c5e6c916543928e8bc71a2f4e9a6889c1ce5dd/bench/records/redirect-4-stable/comparison.md). GoForj served the most redirects per second at [64 clients](https://github.com/goforj/ingress/blob/02c5e6c916543928e8bc71a2f4e9a6889c1ce5dd/bench/records/redirect-64-stable/comparison.md) and [512 clients](https://github.com/goforj/ingress/blob/02c5e6c916543928e8bc71a2f4e9a6889c1ce5dd/bench/records/redirect-512-stable/comparison.md).

![Redirects per second with 4, 64 and 512 persistent clients. The fastest rate in each row is bold.](docs/images/redirects.svg)

The [shared worker comparisons](https://github.com/goforj/ingress/blob/02c5e6c916543928e8bc71a2f4e9a6889c1ce5dd/bench/README.md#shared-redirect-workers) used two four-second trials at four clients and four eight-second trials at each higher count. The client checked the HTTPS destination and status code for every GET. Traefik returned 301 and the other proxies returned 308.

<details>
<summary>Rates, latency, CPU and peak memory</summary>

| Redirects/s | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| [4 clients](https://github.com/goforj/ingress/blob/02c5e6c916543928e8bc71a2f4e9a6889c1ce5dd/bench/records/redirect-4-stable/comparison.md) | 227,886 | 133,122 | 138,854 | 271,614 |
| [64 clients](https://github.com/goforj/ingress/blob/02c5e6c916543928e8bc71a2f4e9a6889c1ce5dd/bench/records/redirect-64-stable/comparison.md) | 432,723 | 147,285 | 150,422 | 412,181 |
| [512 clients](https://github.com/goforj/ingress/blob/02c5e6c916543928e8bc71a2f4e9a6889c1ce5dd/bench/records/redirect-512-stable/comparison.md) | 449,360 | 133,623 | 151,975 | 402,276 |

| p99 latency (ms) | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| [4 clients](https://github.com/goforj/ingress/blob/02c5e6c916543928e8bc71a2f4e9a6889c1ce5dd/bench/records/redirect-4-stable/comparison.md) | 0.04 | 0.13 | 0.13 | 0.03 |
| [64 clients](https://github.com/goforj/ingress/blob/02c5e6c916543928e8bc71a2f4e9a6889c1ce5dd/bench/records/redirect-64-stable/comparison.md) | 0.30 | 1.85 | 1.87 | 0.20 |
| [512 clients](https://github.com/goforj/ingress/blob/02c5e6c916543928e8bc71a2f4e9a6889c1ce5dd/bench/records/redirect-512-stable/comparison.md) | 1.71 | 9.96 | 6.52 | 1.72 |

| CPU per request (µs) | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| [4 clients](https://github.com/goforj/ingress/blob/02c5e6c916543928e8bc71a2f4e9a6889c1ce5dd/bench/records/redirect-4-stable/comparison.md) | 7.16 | 14.67 | 13.99 | 5.74 |
| [64 clients](https://github.com/goforj/ingress/blob/02c5e6c916543928e8bc71a2f4e9a6889c1ce5dd/bench/records/redirect-64-stable/comparison.md) | 4.61 | 13.48 | 13.15 | 4.84 |
| [512 clients](https://github.com/goforj/ingress/blob/02c5e6c916543928e8bc71a2f4e9a6889c1ce5dd/bench/records/redirect-512-stable/comparison.md) | 4.44 | 14.89 | 13.07 | 4.96 |

| Peak memory (MiB) | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| [4 clients](https://github.com/goforj/ingress/blob/02c5e6c916543928e8bc71a2f4e9a6889c1ce5dd/bench/records/redirect-4-stable/comparison.md) | 7.44 | 38.57 | 23.72 | 5.14 |
| [64 clients](https://github.com/goforj/ingress/blob/02c5e6c916543928e8bc71a2f4e9a6889c1ce5dd/bench/records/redirect-64-stable/comparison.md) | 6.73 | 44.18 | 25.00 | 5.96 |
| [512 clients](https://github.com/goforj/ingress/blob/02c5e6c916543928e8bc71a2f4e9a6889c1ce5dd/bench/records/redirect-512-stable/comparison.md) | 12.25 | 64.01 | 38.27 | 9.60 |

</details>

### Complete workload sweep

The [pooled build at `486fcca`](https://github.com/goforj/ingress/commit/486fccaabb65c4ecd4469b97a4a3f2bd06413183) passed 10 of 10 workloads. This [separate run](https://github.com/goforj/ingress/blob/02c5e6c916543928e8bc71a2f4e9a6889c1ce5dd/bench/observations/pooled-sweep-486fcca/report.md) used 4 trials per proxy, alternating proxy order. Rates are medians. The last row counts connections that still responded after the idle interval.

![Verified operations per second and idle connection counts across all ten workloads.](docs/images/workloads.svg)

Stock Caddy has no raw TCP or UDP listener. **FAIL** means at least one trial failed verification. [TCP and UDP by client count](https://github.com/goforj/ingress/blob/02c5e6c916543928e8bc71a2f4e9a6889c1ce5dd/bench/README.md#tcp-and-udp-by-client-count) · [Error counts](https://github.com/goforj/ingress/blob/02c5e6c916543928e8bc71a2f4e9a6889c1ce5dd/bench/observations/pooled-sweep-486fcca/report.md#total-errors) · [Samples](https://github.com/goforj/ingress/blob/02c5e6c916543928e8bc71a2f4e9a6889c1ce5dd/bench/observations/pooled-sweep-486fcca/samples.jsonl) · [CSV](https://github.com/goforj/ingress/blob/02c5e6c916543928e8bc71a2f4e9a6889c1ce5dd/bench/observations/pooled-sweep-486fcca/results.csv)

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

[See latency and memory](https://github.com/goforj/ingress/blob/02c5e6c916543928e8bc71a2f4e9a6889c1ce5dd/bench/observations/forj-deploy-7cd30aa/report.md) · [Run the test](https://github.com/goforj/ingress/blob/02c5e6c916543928e8bc71a2f4e9a6889c1ce5dd/bench/deploy/README.md)

### Sustained traffic

In a [22-hour run](https://github.com/goforj/ingress/blob/02c5e6c916543928e8bc71a2f4e9a6889c1ce5dd/bench/soaks/validated-22h/report.md) of the shared proxy, standard Go Ingress handled **5,356,611 exchanges with zero traffic errors**. It switched backends 264 times and renewed a short-lived certificate 131 times through a private issuer.

The clients sent traffic at fixed rates and skipped ticks when a reply ran late. Standard Go completed 99.952% of its schedule. All five proxies finished without traffic errors. The chart shows anonymous memory sampled once a minute.

<picture>
  <source media="(max-width: 600px)" srcset="docs/images/memory-compact.svg">
  <img src="docs/images/memory.svg" alt="Memory samples for both Go builds, Traefik, Caddy and NGINX over 22 hours. Standard Go peaked at 11.74 MiB.">
</picture>

[CLI images tested for four hours](https://github.com/goforj/ingress/blob/02c5e6c916543928e8bc71a2f4e9a6889c1ce5dd/bench/soaks/cli-55c7aad-4h/report.md) · [Earlier client errors](https://github.com/goforj/ingress/blob/02c5e6c916543928e8bc71a2f4e9a6889c1ce5dd/bench/observations/initial-23h/report.md) · [Run the test](https://github.com/goforj/ingress/blob/02c5e6c916543928e8bc71a2f4e9a6889c1ce5dd/bench/README.md#run-a-soak-test)

## Test locally

```sh
go test ./...
docker build -t forj-ingress:dev .
./smoke.sh
```

The smoke test uses a private ACME server on a temporary Docker network. It publishes no ports.
