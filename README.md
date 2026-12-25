# GoForj Ingress

Run one NGINX container for multiple Docker Projects. NGINX terminates TLS, obtains and renews certificates through ACME, and proxies HTTP and WebSocket requests. The Go CLI runs on demand through `docker exec`. The container needs no Docker socket.

## Install the image

Download the [v0.1.0 release](https://github.com/goforj/ingress/releases/tag/v0.1.0) on the Docker host. These public archives work without a registry login. Use `arm64` for Linux ARM64 or `amd64` for Linux x86-64.

```sh
arch=amd64
release=https://github.com/goforj/ingress/releases/download/v0.1.0
curl -fLO "$release/ingress-$arch.tar.gz"
curl -fsSL "$release/SHA256SUMS" | grep " ingress-$arch.tar.gz$" | sha256sum -c - &&
  docker load -i "ingress-$arch.tar.gz"
```

## Serve an App

Use a Linux Docker host with ports 80 and 443 available. Point your domain at the host and allow inbound TCP on both ports. Registration uses the Let's Encrypt production directory by default and accepts its [subscriber agreement](https://letsencrypt.org/repository/). Use a domain you control.

The example assumes an App container named `shop-app` already listens on port 3000. Replace `shop.example.com` with your domain. Create the shared proxy once.

```sh
docker run -d --name forj-ingress --restart unless-stopped \
  -p 80:80 -p 443:443 -v forj-ingress-data:/data \
  ghcr.io/goforj/ingress:v0.1.0
```

Connect a separate network for each Project. Use a unique alias on the shared proxy.

```sh
docker network create shop-ingress
docker network connect --alias shop-web shop-ingress shop-app
docker network connect shop-ingress forj-ingress
docker exec forj-ingress ingress register --project shop \
  --domain shop.example.com --upstream shop-web:3000
```

Registration checks the upstream TCP port and waits for NGINX to activate the configuration. Certificate issuance runs asynchronously. Check both the certificate and a public application endpoint.

```sh
docker exec forj-ingress ingress status --domain shop.example.com
curl -fsS https://shop.example.com/
```

## Manage routes

`list` returns JSON. Use `check` with the same arguments as `register` to check ownership before deploying. A Project owns one domain. Registering another name for that Project replaces the previous route. Other Projects cannot claim an owned domain.

```sh
docker exec forj-ingress ingress list
docker exec forj-ingress ingress remove --project shop --domain shop.example.com
docker network disconnect shop-ingress forj-ingress
```

The management commands require trusted Docker access. Removing a route keeps certificate state and leaves the App running. Keep the data volume private and back it up before replacing the proxy. It contains private keys, ACME account state and route configuration. Keep the same volume and reconnect the Project networks when recreating the proxy.

The proxy expects direct client connections. It replaces inbound forwarding headers with the peer address and request details. The default network resolver is Docker's embedded DNS. For a private ACME server, set `INGRESS_ACME_DIRECTORY` to its HTTPS directory URL and mount the trusted root at `/etc/ingress/ca.pem`.

## Try the native Go server

Build the experimental image on a fresh Docker host from this checkout.

```sh
docker build --target native -t forj-ingress:go .
```

The Compose deployment branch of GoForj accepts this image on the first deployment. Run the following in your Project checkout.

```sh
FORJ_INGRESS_IMAGE=forj-ingress:go forj deploy --host deploy@shop.example.com --domain shop.example.com
```

Use a trusted build. The CLI uses the local image in place of the verified release archive and reuses the container on later deployments. Existing managed proxies stay in place.

The native server uses Go's HTTP reverse proxy for HTTP/1.1 and HTTP/2 clients. It starts ACME issuance on the first TLS handshake for a registered name and stores certificates under `/data/go-acme`. The first connection may need a retry. During a route update, active requests finish on their current upstream. On shutdown the server allows up to 30 seconds for HTTP requests to finish. Upgraded connections such as WebSockets must reconnect after a restart.

### Try pooled HTTP/1.1 forwarding

Build this experimental variant on the deployment host to reuse request buffers and upstream connections across HTTP/1.1 requests.

```sh
docker build --target pooled -t forj-ingress:pooled .
```

For the first deployment, set `FORJ_INGRESS_IMAGE=forj-ingress:pooled` in the command above. Both Go images use the same routes, certificate storage, TCP and UDP listeners, and management commands. HTTP/2 and protocol upgrades such as WebSockets still use Go's standard reverse proxy.

The pooled path accepts GET, HEAD, POST, PUT, PATCH, DELETE and OPTIONS. Other HTTP/1.1 methods receive 405. It allows up to 2,048 concurrent connections on the TLS server and 1,024 upstream connections per route. Use `forj-ingress:go` for the standard HTTP implementation. Changing the image on an existing host requires recreating the proxy with its data volume, published ports and Project networks.

## Forward TCP and UDP

Use the native Go image. Docker must publish each protocol and port when the container starts. For a fresh host that also needs HTTPS, create the shared container once before the first deployment.

```sh
docker run -d --name forj-ingress --restart unless-stopped --stop-timeout 35 \
  --label dev.goforj.proxy=go-v1 -v forj-ingress-data:/data \
  -p 80:80 -p 443:443 -p 9000:9000/tcp -p 9000:9000/udp \
  forj-ingress:go
```

This example exposes both protocols on port 9000. Choose the ports you intend to make public. The default `forj deploy --domain` setup publishes only 80 and 443. To add a host port later, recreate the container with the same volume and reconnect its networks.

Suppose the proxy and the App share a Docker network and the App listens on both protocols at `game-server:7000`. Register each listener independently.

```sh
docker exec forj-ingress ingress register --project game --listen tcp:9000 --upstream game-server:7000
docker exec forj-ingress ingress register --project game --listen udp:9000 --upstream game-server:7000
docker exec forj-ingress ingress list
```

Repeat `register` with a new upstream to switch traffic. Established TCP streams stay on their original upstream. UDP drops old associations when the upstream changes. A UDP listener supports 1,024 active client addresses and expires idle associations after five seconds. UDP registration checks address resolution. Verify the service with a real client.

Remove a single listener without changing HTTPS or the other protocol.

```sh
docker exec forj-ingress ingress remove --project game --listen udp:9000
```

The raw listeners forward IPv4 traffic unchanged. The application handles encryption and authentication. TCP ports 80, 443 and 18081 are reserved. A Project can own multiple listeners and one HTTPS hostname. Keep its network connected until all of its listeners have been removed.

## Test locally

```sh
go test ./...
docker build -t forj-ingress:dev .
./smoke.sh
```

For the native image, run `./smoke.sh forj-ingress:go`. Set `TEST_RENEWAL=1` to wait for a five-minute test certificate to renew.

The HTTPS smoke test uses a private ACME server on a temporary Docker network. Run `./bench/smoke-ports` on a Linux Docker host with Go 1.26 or later and OpenSSL to test TCP and UDP on the native image. Both tests leave host ports unpublished.

The lab and both Go images share the TCP and UDP relays. The lab uses a fixed backend. The deployed images refresh Docker DNS and select the upstream from the live route table.

The pooled module requires Go 1.26 or later. The build overlay keeps the standard server compatible with Go 1.25. Run these checks from the repository root to exercise the shared forwarding code and its integration with TLS and live routes.

```sh
go -C pooled test -race ./...
GOWORK="$PWD/pooled.work" go test -race -tags pooled -overlay=pooled/overlay.json ./...
./smoke.sh forj-ingress:pooled
./bench/smoke-ports forj-ingress:pooled
```

To measure Go and NGINX on the same private Docker network, [run the ingress benchmarks](bench/README.md) or [read the recorded Linux results](bench/records/linux-amd64-stream/report.md).
