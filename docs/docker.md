# Run Ingress on Docker

These examples use the `forj-ingress` proxy from the [Docker setup](../README.md#serve-an-app) and a running container called `shop-app`.

[Connect an app](#connect-a-container) · [Switch versions](#switch-versions) · [Choose an image](#choose-an-image) · [Test from source](#test-from-source)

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

## Choose an image

Start with standard Go. Choose the pooled build after checking its HTTP/1.1 limits against your app's traffic.

| Image | Docker build | GoForj CLI | Traffic |
|---|---|---|---|
| [Standard Go](../README.md#start-ingress-once-per-host) | Default | Default on new hosts | HTTP, HTTPS, WebSockets, TCP, UDP |
| [Pooled Go](#pooled-http11) | `--target pooled` | `--ingress pooled` | Same protocols, with HTTP/1.1 limits |
| [NGINX v0.1.0](https://github.com/goforj/ingress/releases/tag/v0.1.0) | Release archive | Existing hosts | HTTP, HTTPS, WebSockets |

**Existing hosts keep their proxy.** An NGINX v0.1.0 reload can interrupt requests, including POSTs. [Plan a host-wide migration](migrate-nginx.md) before switching to Go.

### Select an image with the GoForj CLI

On a fresh host, the [GoForj CLI preview](../README.md#deploy-with-goforj) verifies the pinned source and builds the standard Go image.

Use `--ingress native` or `--ingress pooled` to require that engine. If a different one already serves the host, the CLI stops the deployment and leaves the running proxy in place.

To use a trusted Go image already on a fresh host, set `FORJ_INGRESS_IMAGE` for the first deployment and omit `--ingress`. This bypasses the verified build. For NGINX compatibility testing, build this checkout with `--target nginx`.

### Prebuilt images

Run this on the Docker host to download the matching [release archive](https://github.com/goforj/ingress/releases/tag/v0.2.0), verify its checksum and load the image. No registry login is required. For the pooled build, change the second line to `suffix='-pooled'`.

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

Start the proxy with the [`docker run` command](../README.md#start-ingress-once-per-host).

### Pooled HTTP/1.1

The pooled build reuses buffers and upstream connections. HTTP/2 and protocol upgrades use Go's standard reverse proxy. [Compare the two Go images](../bench/README.md#compare-the-two-go-images).

- The pooled path accepts GET, HEAD, POST, PUT, PATCH, DELETE and OPTIONS. Other HTTP/1.1 methods return 405.
- The listener accepts 2,048 concurrent connections. Each route can open 2,048 upstream connections. When all are busy, a request waits up to 250 ms before returning 502.
- Earlier builds limited each route to 1,024 upstream connections. [Update the image](migrate-nginx.md#update-an-existing-go-image) during maintenance to raise the limit.

Build with `--target pooled` or set `suffix='-pooled'` in the [archive download](#prebuilt-images). Use `forj-ingress:v0.2.0-pooled` as the image tag in the [startup commands](../README.md#start-ingress-once-per-host).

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

[Release images](releasing.md) · [MIT license](../LICENSE)
