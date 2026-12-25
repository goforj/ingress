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

[Latency and memory](#benchmarks) · [All ten workloads](https://github.com/goforj/ingress/blob/3e92e57f95e8d06a9ca3b8857d1e0ffbff63c67b/README.md#complete-workload-sweep) · [Reproduce the charts](https://github.com/goforj/ingress/blob/3e92e57f95e8d06a9ca3b8857d1e0ffbff63c67b/README.md#run-the-comparison)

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

To try the pooled Go build on a Linux Docker host, clone the preview branch and run the private HTTPS test. It starts two routes, checks certificate issuance, restarts the proxy and verifies that the remaining route still works. It publishes no host ports.

```sh
git clone --single-branch --branch bench/ingress-workloads https://github.com/goforj/ingress.git
cd ingress
docker build --target pooled -t forj-ingress:pooled .
./smoke.sh forj-ingress:pooled
```

See the [HTTP/1.1 limits](https://github.com/goforj/ingress/tree/bench/ingress-workloads#pooled-http11) before choosing the pooled build. Use `--target native` for Go's standard HTTP server.

## Benchmarks

The **pooled Go preview**, Traefik 3.8.3, Caddy 2.11.9, and NGINX 1.30.9 ran one at a time on the same Linux host. Each proxy had two CPUs and the same backend. The client checked each response before sending the next request. The charts show [short, closed-loop tests](https://github.com/goforj/ingress/blob/3e92e57f95e8d06a9ca3b8857d1e0ffbff63c67b/bench/README.md#interpret-the-numbers). Each column starts at zero and uses its own scale.

### Mixed API and persistent HTTPS

The API test cycled through two GETs, a 4 KiB POST and a request for a missing resource. The HTTPS test fetched 1 KiB responses over persistent TLS 1.3 connections. The [two five-second trials](https://github.com/goforj/ingress/blob/3e92e57f95e8d06a9ca3b8857d1e0ffbff63c67b/bench/records/tls-api-stable/report.md) ran in opposite proxy orders.

| Requests/s | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| Mixed API, 128 clients | 141,712 | 58,028 | 42,195 | 137,956 |
| HTTPS, 512 clients | 114,310 | 49,847 | 37,941 | 114,710 |

With 128 API clients, GoForj used the least CPU time per request. NGINX had the lowest p99 latency and peak memory. Rates, p99 latency and CPU time are medians across trials. Peak memory is the highest sample across trials.

<picture>
  <source media="(max-width: 600px)" srcset="docs/images/mixed-api-compact.svg">
  <img src="docs/images/mixed-api.svg" alt="Mixed API latency, CPU time and memory for pooled GoForj, Traefik, Caddy and NGINX with 128 clients.">
</picture>

### HTTP redirects

NGINX led at four clients. GoForj led at 64 and 512. The client verified the redirect destination and status code. Select a client count for the before-and-after comparison.

| Redirects/s | GoForj | Traefik | Caddy | NGINX |
|---|---:|---:|---:|---:|
| [4 clients](https://github.com/goforj/ingress/blob/3e92e57f95e8d06a9ca3b8857d1e0ffbff63c67b/bench/records/redirect-4-stable/comparison.md) | 227,886 | 133,122 | 138,854 | 271,614 |
| [64 clients](https://github.com/goforj/ingress/blob/3e92e57f95e8d06a9ca3b8857d1e0ffbff63c67b/bench/records/redirect-64-stable/comparison.md) | 432,723 | 147,285 | 150,422 | 412,181 |
| [512 clients](https://github.com/goforj/ingress/blob/3e92e57f95e8d06a9ca3b8857d1e0ffbff63c67b/bench/records/redirect-512-stable/comparison.md) | 449,360 | 133,623 | 151,975 | 402,276 |

The four-client run used two four-second trials. The other runs used four eight-second trials each. [View latency, CPU time and peak memory](https://github.com/goforj/ingress/blob/3e92e57f95e8d06a9ca3b8857d1e0ffbff63c67b/README.md#http-redirects-with-the-pooled-listener) or [inspect the raw samples](https://github.com/goforj/ingress/blob/3e92e57f95e8d06a9ca3b8857d1e0ffbff63c67b/bench/records/redirect-512-stable/samples.jsonl).

## Test locally

```sh
go test ./...
docker build -t forj-ingress:dev .
./smoke.sh
```

The smoke test uses a private ACME server on a temporary Docker network. It publishes no ports.
