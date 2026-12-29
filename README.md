<h1 id="goforj-ingress" align="center"><img src="docs/images/ingress.svg" width="100%" alt="GoForj Ingress"></h1>

**GoForj Ingress** routes HTTPS and WebSockets to apps on a shared Docker host. It renews Let's Encrypt certificates without access to the Docker socket.

[Install v0.1.0](#install-the-image) · [Try native Go](#try-native-go) · [Benchmarks](#benchmarks)

## Native Go preview

The [Go proxy](https://github.com/goforj/ingress/tree/bench/ingress-workloads) adds [TCP and UDP](https://github.com/goforj/ingress/tree/bench/ingress-workloads#forward-tcp-and-udp) and switches routes without a restart. The [v0.1.0 release](#install-the-image) uses NGINX.

- **Standard Go** served [1,055,000 requests](https://github.com/goforj/ingress/blob/f9f86ac55cf635924c54e671a6643518bf9ce2e5/bench/observations/forj-deploy-856b4f73/report.md) with **zero misses or retries** during deployment and rollback.
- **[Pooled Go](https://github.com/goforj/ingress/blob/f9f86ac55cf635924c54e671a6643518bf9ce2e5/README.md#pooled-http11)** handled **449,360 HTTP redirects per second** with 512 clients on two CPUs.

<picture>
  <source media="(max-width: 600px)" srcset="docs/images/throughput-compact.svg">
  <img src="docs/images/throughput.svg" alt="Requests per second for pooled GoForj, Traefik, Caddy and NGINX. GoForj led on redirects and mixed API requests. NGINX narrowly led on HTTPS.">
</picture>

## Try native Go

Point your domain at a Linux host you can reach over SSH. In a project using the [GoForj CLI preview](https://github.com/goforj/goforj/pull/453), substitute your host and domain.

```sh
forj deploy \
  --host deploy@192.0.2.1 \
  --domain shop.example.com
```

On a fresh host, the CLI verifies the pinned source and builds standard Go Ingress. Existing hosts keep their proxy.

Check the route with `forj deploy:status`. Run `forj deploy` for later releases. Each project can share the proxy by supplying its own domain.

[Run Go Ingress with Docker](https://github.com/goforj/ingress/tree/bench/ingress-workloads#serve-an-app) to use it with any framework.

<details>
<summary>Choose a Go build or publish TCP and UDP ports</summary>

Use `--ingress native` or `--ingress pooled` to require that engine. A mismatch stops the deployment and leaves the running proxy in place.

To expose port 7000 from your app, publish TCP and UDP on host port 9000 through a separate project proxy.

```sh
forj deploy --publish 9000:7000/tcp --publish 9000:7000/udp
```

These ports bind to **all IPv4 interfaces** by default. The app handles encryption and authentication. Run `forj deploy --publish none` to close them and keep HTTPS. [More publishing options](https://github.com/goforj/goforj/blob/45ecefc76a88e7428084abe14c96f35d6a152b2b/docs/context/compose-deployment.md#publish-tcp-and-udp-ports)

</details>

<details>
<summary>Test HTTPS on a private network</summary>

On a Linux Docker host with OpenSSL, try HTTPS with a temporary ACME server. This test needs no public domain and publishes no host ports.

```sh
git clone -b bench/ingress-workloads \
  https://github.com/goforj/ingress.git
cd ingress
docker build -t forj-ingress:go .
./smoke.sh forj-ingress:go
```

Add `--target pooled` to the build command to test the [pooled HTTP/1.1 image](https://github.com/goforj/ingress/blob/f9f86ac55cf635924c54e671a6643518bf9ce2e5/README.md#pooled-http11).

</details>

## Install the image

Download and verify the [v0.1.0 NGINX release](https://github.com/goforj/ingress/releases/tag/v0.1.0) on your Linux Docker host. Use `amd64` for x86-64 or `arm64` for ARM64. No registry login is required.

```sh
arch=amd64
release=https://github.com/goforj/ingress/releases/download/v0.1.0
curl -fLO "$release/ingress-$arch.tar.gz" &&
  curl -fsSL "$release/SHA256SUMS" | grep " ingress-$arch.tar.gz$" | sha256sum -c - &&
  docker load -i "ingress-$arch.tar.gz"
```

**Changing routes on a busy host?** An NGINX v0.1.0 reload can interrupt requests, including POSTs. Check the app's records before retrying a write. [Plan a switch to Go](https://github.com/goforj/ingress/blob/f9f86ac55cf635924c54e671a6643518bf9ce2e5/docs/migrate-nginx.md) during maintenance.

## Serve an app

Point your domain at the host and open TCP ports 80 and 443. This example assumes `shop-app` is running on port 3000. Replace `shop.example.com` with your domain.

**Start the proxy once per host.** Keep its volume private and back it up. It holds routes, ACME account state and private keys.

```sh
docker run -d --name forj-ingress --restart unless-stopped \
  -p 80:80 -p 443:443 -v forj-ingress-data:/data \
  ghcr.io/goforj/ingress:v0.1.0
```

**Connect the app.** Use a separate network per project and a unique alias across the proxy's networks. Only the proxy needs public ports.

```sh
docker network create shop-ingress
docker network connect --alias shop-web shop-ingress shop-app
docker network connect shop-ingress forj-ingress
```

**Register the hostname.** Ingress checks the upstream TCP connection and activates the route. By default it requests a production certificate from Let's Encrypt and accepts the [subscriber agreement](https://letsencrypt.org/repository/).

```sh
docker exec forj-ingress ingress register --project shop \
  --domain shop.example.com --upstream shop-web:3000
```

Issuance runs in the background. Retry `status` until it shows the domain, issuer and expiry. Then check the app's response.

```sh
docker exec forj-ingress ingress status --domain shop.example.com
curl -fsS https://shop.example.com/
```

Repeat the network and registration steps for each additional app with its own network, alias, project name and domain.

## Manage routes

A project owns one hostname. Registering another for that project replaces its old route. Other projects cannot claim the name while the route exists.

List active routes or preview a change with `check` before applying it with `register`.

```sh
docker exec forj-ingress ingress list
# [{"project":"shop","domain":"shop.example.com","upstream":"shop-web:3000"}]
docker exec forj-ingress ingress check --project shop \
  --domain shop.example.com --upstream shop-web:3000
```

<details>
<summary>Remove a route or replace the proxy</summary>

Remove a project's route before disconnecting its network. The app keeps running and the certificate state stays in the volume.

```sh
docker exec forj-ingress ingress remove --project shop --domain shop.example.com &&
  docker network disconnect shop-ingress forj-ingress
```

When recreating the proxy, reuse the data volume and reconnect each network. Management commands require trusted Docker access.

</details>

<details>
<summary>Forwarding headers, DNS and private certificate issuers</summary>

Ingress expects direct client connections. It replaces inbound forwarding headers with the peer address and request details. Docker DNS resolves upstream aliases.

For private ACME, set `INGRESS_ACME_DIRECTORY` to its HTTPS directory URL and mount the trusted root at `/etc/ingress/ca.pem`. The [Go preview](https://github.com/goforj/ingress/blob/f9f86ac55cf635924c54e671a6643518bf9ce2e5/docs/https.md) also supports Cloudflare DNS validation, challenge selection and certificates you supply.

</details>

## Benchmarks

For throughput, the pooled Go preview, Traefik 3.8.3, Caddy 2.11.9 and NGINX 1.30.9 ran one at a time on the same Linux host. Each proxy had two CPUs and the same backend. The client verified each response. [Reproduce the tests](https://github.com/goforj/ingress/blob/f9f86ac55cf635924c54e671a6643518bf9ce2e5/README.md#run-the-comparison)

### Mixed API and persistent HTTPS

GoForj led on API throughput and used the least CPU per request. NGINX had the lowest p99 latency and peak memory. Their persistent HTTPS rates were within 0.4% of each other.

<picture>
  <source media="(max-width: 600px)" srcset="docs/images/mixed-api-compact.svg">
  <img src="docs/images/mixed-api.svg" alt="Mixed API latency, CPU and peak memory for pooled GoForj, Traefik, Caddy and NGINX. Lower values are better.">
</picture>

Rates, p99 latency and CPU time are medians. Peak memory is the highest sample. Each column uses its own scale from zero.

[Request rates](docs/images/requests.svg) · [Full comparison](https://github.com/goforj/ingress/blob/f9f86ac55cf635924c54e671a6643518bf9ce2e5/README.md#mixed-api-and-persistent-https) · [Standard vs. pooled](https://github.com/goforj/ingress/blob/f9f86ac55cf635924c54e671a6643518bf9ce2e5/bench/README.md#compare-the-two-go-images)

<details>
<summary>HTTP redirects at 4, 64 and 512 clients</summary>

NGINX led at four clients. Pooled GoForj led at 64 and 512 clients. Bold marks the highest rate.

![Verified HTTP redirects per second for GoForj, Traefik, Caddy and NGINX.](docs/images/redirects.svg)

[Rates, latency, CPU and memory](https://github.com/goforj/ingress/blob/f9f86ac55cf635924c54e671a6643518bf9ce2e5/README.md#http-redirects-with-the-pooled-listener)

</details>

### Complete workload sweep

Pooled GoForj passed all ten workloads in [four trials per proxy](https://github.com/goforj/ingress/blob/f9f86ac55cf635924c54e671a6643518bf9ce2e5/README.md#complete-workload-sweep). Bold marks the highest rate. The last row counts responsive idle connections.

<picture>
  <source media="(max-width: 600px)" srcset="docs/images/workloads-compact.svg">
  <img src="docs/images/workloads.svg" alt="Verified operations per second and idle connections for GoForj, Traefik, Caddy and NGINX across ten workloads.">
</picture>

N/A means stock Caddy lacks a TCP or UDP listener. FAIL means at least one trial failed verification. [Raw samples and errors](https://github.com/goforj/ingress/blob/f9f86ac55cf635924c54e671a6643518bf9ce2e5/bench/observations/pooled-sweep-486fcca/report.md)

### Two apps on one host

Standard Go served **2,711,000 requests with no misses or retries** across three tests. We deployed one app, rejected a release that failed to start and rolled back while a second app kept serving.

[Compare all five images](https://github.com/goforj/ingress/blob/f9f86ac55cf635924c54e671a6643518bf9ce2e5/README.md#two-apps-on-one-host) · [Latency and memory](https://github.com/goforj/ingress/blob/f9f86ac55cf635924c54e671a6643518bf9ce2e5/bench/observations/forj-deploy-7cd30aa/report.md) · [Run the test](https://github.com/goforj/ingress/blob/f9f86ac55cf635924c54e671a6643518bf9ce2e5/bench/deploy/README.md)

### Sustained traffic

In [22 hours](https://github.com/goforj/ingress/blob/f9f86ac55cf635924c54e671a6643518bf9ce2e5/bench/soaks/validated-22h/report.md), standard Go handled **5,356,611 exchanges with zero traffic errors**, switched backends 264 times and renewed a short-lived certificate 131 times through a private issuer.

<picture>
  <source media="(max-width: 600px)" srcset="docs/images/memory-compact.svg">
  <img src="docs/images/memory.svg" alt="Anonymous memory over 22 hours for both Go builds, Traefik, Caddy and NGINX. Standard Go peaked at 11.74 MiB.">
</picture>

All five proxies finished without traffic errors. Clients skipped scheduled requests when a previous reply ran late. Standard Go completed 99.952% of its schedule.

[Four-hour CLI test](https://github.com/goforj/ingress/blob/f9f86ac55cf635924c54e671a6643518bf9ce2e5/bench/soaks/cli-55c7aad-4h/report.md) · [Earlier errors](https://github.com/goforj/ingress/blob/f9f86ac55cf635924c54e671a6643518bf9ce2e5/bench/observations/initial-23h/report.md) · [Run a soak test](https://github.com/goforj/ingress/blob/f9f86ac55cf635924c54e671a6643518bf9ce2e5/bench/README.md#run-a-soak-test)

## Test locally

From the main checkout, run the Go tests and check the NGINX image on a private Docker network. The smoke test publishes no host ports.

```sh
go test ./...
docker build -t forj-ingress:dev .
./smoke.sh
```

[MIT license](LICENSE)
