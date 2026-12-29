<h1 id="goforj-ingress" align="center">
  <picture>
    <source media="(max-width: 600px)" srcset="docs/images/ingress-compact.svg">
    <img src="docs/images/ingress.svg" width="100%" alt="GoForj Ingress">
  </picture>
</h1>

<p align="center">
  <strong>Serve multiple apps on one IP with automatic HTTPS.</strong><br>
  GoForj Ingress is a fast, standalone Go reverse proxy for any Docker app.<br>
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

Docker builds the release from GitHub. If you [load a prebuilt image](docs/docker.md#prebuilt-images), skip `docker build`.

```sh
docker build -t forj-ingress:v0.2.0 'https://github.com/goforj/ingress.git#v0.2.0' &&
  docker run -d --name forj-ingress --restart unless-stopped --stop-timeout 35 \
    -p 80:80 -p 443:443 -v forj-ingress-data:/data \
    -v /etc/forj:/etc/forj:ro forj-ingress:v0.2.0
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

The [GoForj CLI preview](https://github.com/goforj/goforj/pull/453) handles the Docker steps above. Run this from your GoForj project to deploy over SSH.

```sh
forj deploy \
  --host deploy@192.0.2.1 \
  --domain shop.example.com
```

Check the route with `forj deploy:status`. Run `forj deploy` again to ship the next version.

## Benchmarks

When you [switch versions](docs/docker.md#switch-versions), new requests go to the new container while active requests finish on the old one.

- The **default image** served [1,055,000 requests](bench/observations/forj-deploy-856b4f73/report.md) with **zero misses or retries** during a deployment and rollback.
- The [pooled HTTP/1.1 image](docs/docker.md#pooled-http11) handled **449,360 HTTP redirects per second** with 512 clients. Each proxy in the comparison had two CPUs and the same backend.

<picture>
  <source media="(max-width: 600px)" srcset="docs/images/throughput-compact.svg">
  <img src="docs/images/throughput.svg" alt="Requests per second for pooled GoForj, Traefik, Caddy and NGINX. GoForj led on redirects and mixed API requests. NGINX narrowly led on HTTPS.">
</picture>

<p align="center">
  <a href="BENCHMARKS.md">Results</a> ·
  <a href="BENCHMARKS.md#sustained-traffic">22-hour test</a> ·
  <a href="BENCHMARKS.md#run-the-comparison">Reproduce</a>
</p>

## Guides

- [Manage apps and routes](docs/docker.md)
- [Configure HTTPS and certificates](docs/https.md)
- [Forward TCP and UDP](docs/ports.md)
- [Choose an image](docs/docker.md#choose-an-image) or [migrate from NGINX](docs/migrate-nginx.md)
- [Test locally](docs/docker.md#test-from-source) · [Benchmark](bench/README.md) · [Release images](docs/releasing.md)

[MIT license](LICENSE)
