# Run Ingress on Docker

These examples use the `forj-ingress` proxy from the [Docker setup](../README.md#serve-an-app) and a running container called `shop-app`.

[Connect an app](#connect-a-container) · [Switch versions](#switch-versions) · [Install a release](#prebuilt-images) · [Test from source](#test-from-source)

## Connect a container

Use a separate network per project. Pick a container name or alias that's unique across all networks attached to Ingress. If Docker Compose already provides both, use your existing network and service name.

For a container called `shop-app` listening on port 3000, create a network and give the container the alias `shop-web`.

```sh
docker network create shop-ingress
docker network connect --alias shop-web shop-ingress shop-app
```

Now [connect Ingress and register the hostname](../README.md#connect-an-app). For each additional app, repeat the same steps with its own network, project, domain and upstream name.

## Manage routes

A project owns one hostname. Registering another for that project replaces its old route. Other projects cannot claim the name while the route exists.

```sh
docker exec forj-ingress ingress list
# [{"project":"shop","domain":"shop.example.com","upstream":"shop-web:3000"}]
```

Run `docker exec forj-ingress ingress health` to check that the proxy has an active configuration. Management commands require trusted Docker access.

### Switch versions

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

### Remove a route

Remove a project's routes before disconnecting its network. Removing a route leaves the app and certificate state in place.

```sh
docker exec forj-ingress ingress remove --project shop --domain shop.example.com &&
  docker network disconnect shop-ingress forj-ingress
```

### Replace the proxy

When recreating the proxy, reuse its data volume and reconnect each network. Ingress uses Docker DNS to resolve aliases. It expects direct client connections and replaces incoming forwarding headers with the peer address and request details.

## HTTPS on the host

Both Go images use [CertMagic](https://github.com/caddyserver/certmagic) to issue and renew certificates. Default HTTPS needs no configuration file. [Configure the host](https.md) to choose a challenge, use Cloudflare DNS or supply your own certificate.

If you used an earlier Go preview, switching from `/data/go-acme` to `/data/certmagic` requires new certificate orders. [Plan the cutover](migrate-nginx.md#update-an-existing-go-image).

## Install or update Ingress

The [Docker quickstart](../README.md#start-ingress-once-per-host) and [GoForj CLI](../README.md#deploy-with-goforj) build the same Dockerfile. On a new host, `forj deploy --domain shop.example.com` verifies the pinned source and starts the proxy. Every app on the host shares that proxy.

Deploying an app leaves the running proxy in place. Schedule a maintenance window to [update Ingress](migrate-nginx.md#update-an-existing-go-image) or [migrate a v0.1.0 host from NGINX](migrate-nginx.md). Replacing the proxy interrupts connections to every app.

### Prebuilt images

To skip the build, download the [release archive](https://github.com/goforj/ingress/releases/tag/v0.3.0) for the Docker host, verify its checksum and load it. No registry login is required.

```sh
version=v0.3.0
arch=$(docker version --format '{{.Server.Arch}}')
archive="ingress-$arch.tar.gz"
release="https://github.com/goforj/ingress/releases/download/$version"
curl -fsSLO "$release/$archive" &&
  curl -fsSL "$release/SHA256SUMS" | grep -F "  $archive" | sha256sum -c - &&
  docker load -i "$archive" &&
  docker tag "ghcr.io/goforj/ingress:$version" "forj-ingress:$version"
```

Start the proxy with the [`docker run` command](../README.md#start-ingress-once-per-host).

### HTTP behavior and limits

Ingress negotiates HTTP/1.1 or HTTP/2 for each TLS connection. It reuses upstream connections and buffers, streams large transfers and forwards WebSocket upgrades automatically. The app receives the original method, including WebDAV methods such as `PROPFIND`. Ingress rejects `CONNECT` on HTTPS.

- Each public HTTP listener accepts up to 8,192 concurrent connections. HTTP/1.1 request and response headers must fit in a 16 KiB buffer, including the start line.
- The HTTP/1.1 pool for each route opens up to 2,048 connections on demand. If all are busy, a request waits up to 250 ms for a free connection before returning 502.
- Persistent connections idle for up to one minute. The HTTP/1.1 pool allows up to five minutes between reads from the app. For a quiet event stream, send a heartbeat more often than that.

## Test from source

Run the full checks with Go 1.27 or later, a C compiler and Python 3.10 or later. The proxy and load generator still build with Go 1.26. These checks run without Docker.

```sh
./bench/verify
```

### Try HTTPS, TCP and UDP

On a Linux Docker host with Go and OpenSSL, test HTTPS and raw ports privately. The HTTPS test uses a temporary ACME server for HTTP-01, TLS-ALPN-01 and certificate rotation. It publishes no host ports.

```sh
docker build -t forj-ingress:dev .
./smoke.sh forj-ingress:dev
./bench/smoke-ports forj-ingress:dev
```

Set `TEST_RENEWAL=1` on the HTTPS test to wait for a five-minute certificate to renew.

[Release Ingress](releasing.md) · [MIT license](../LICENSE)
