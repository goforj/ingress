<h1 id="goforj-ingress" align="center">
  <picture>
    <source media="(max-width: 600px)" srcset="docs/images/ingress-compact.svg">
    <img src="docs/images/ingress.svg" width="100%" alt="GoForj Ingress">
  </picture>
</h1>

<p align="center">
  <strong>Serve multiple apps on one IP with automatic HTTPS.</strong><br>
  GoForj Ingress is a standalone Go reverse proxy for any Docker app.<br>
  Route HTTPS and WebSockets by domain or <a href="docs/ports.md">TCP and UDP</a> by port.<br>
  No GoForj project or Docker socket required.
</p>

<p align="center">
  <a href="#serve-an-app">Docker</a> ·
  <a href="#deploy-with-goforj">GoForj CLI</a> ·
  <a href="#benchmarks">Benchmarks</a>
</p>

## Serve an app

Point your domain at a Linux Docker host and open TCP ports 80 and 443. Your app can stay private.

### Start Ingress once per host

Build from the release tag or [load the prebuilt image](docs/docker.md#prebuilt-images) and skip the first line.

```sh
docker build -t forj-ingress:v0.3.0 'https://github.com/goforj/ingress.git#v0.3.0' &&
  docker run -d --name forj-ingress --restart unless-stopped --stop-timeout 35 \
    -p 80:80 -p 443:443 -v forj-ingress-data:/data \
    -v /etc/forj:/etc/forj:ro forj-ingress:v0.3.0
```

Back up `forj-ingress-data` securely. It holds your routes and private keys.

### Connect an app

Replace `shop.example.com` with your domain and `shop-web:3000` with your app's internal address. Use your app's Docker network in place of `shop-ingress`, or [create one](docs/docker.md#connect-a-container).

By default, registration accepts the [Let's Encrypt subscriber agreement](https://letsencrypt.org/repository/). Set any [custom HTTPS policy](docs/https.md) first.

```sh
docker network connect shop-ingress forj-ingress
docker exec forj-ingress ingress register --project shop \
  --domain shop.example.com --upstream shop-web:3000
```

Open `https://shop.example.com` once the certificate is ready. Ingress handles renewals. To [add another app](docs/docker.md#connect-a-container), repeat this step with its own project and domain.

<details>
<summary>Check the certificate and test the route</summary>

Issuance runs in the background. Retry `status` until it shows the issuer and expiry, then check the app's response.

```sh
docker exec forj-ingress ingress status --domain shop.example.com
curl -fsS https://shop.example.com/
```

</details>

## Deploy with GoForj

The [GoForj CLI preview](https://github.com/goforj/goforj/pull/453) starts Ingress on your first deployment and reuses it for the next app. Run this from your GoForj project.

```sh
forj deploy --host deploy@192.0.2.1 --domain shop.example.com
```

Check the route with `forj deploy:status`. Run `forj deploy` again to ship the next version.

## Benchmarks

In a [two-app deployment test](bench/deploy/records/unified/report.md), clients verified **1,055,000 requests with zero misses or retries** through an upgrade, a rejected release and a rollback.

The chart compares the same three workloads on four proxies. Each had two CPUs and the same backend on one Linux host.

<picture>
  <source media="(max-width: 600px)" srcset="docs/images/throughput-compact.svg">
  <img src="docs/images/throughput.svg" alt="Verified requests per second for GoForj, Traefik, Caddy and NGINX. Open Results for exact values.">
</picture>

<p align="center">
  <a href="BENCHMARKS.md">Results</a> ·
  <a href="BENCHMARKS.md#two-apps-on-one-host">Deployment test</a> ·
  <a href="BENCHMARKS.md#run-the-comparison">Reproduce</a>
</p>

## Guides

- [Manage apps and routes](docs/docker.md)
- [Configure HTTPS and certificates](docs/https.md)
- [Forward TCP and UDP](docs/ports.md)
- [Update Ingress](docs/migrate-nginx.md#update-an-existing-go-image) or [migrate from NGINX](docs/migrate-nginx.md)
- [Test locally](docs/docker.md#test-from-source) · [Benchmark](bench/README.md) · [Release Ingress](docs/releasing.md)

[MIT license](LICENSE)
