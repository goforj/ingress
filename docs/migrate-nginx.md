# Move a shared Docker host from NGINX to Go

Use a maintenance window for this change. The proxy serves every app on the host. GoForj leaves an existing proxy in place because replacing it stops active connections, including WebSockets.

The v0.1.0 image reloads NGINX workers when a route changes. In a [deployment under load](../bench/observations/forj-deploy-7cd30aa/report.md), clients lost four POST responses. A missing response cannot tell you whether a write committed. Check the application's records before resubmitting a write.

## Before the cutover

Run these commands on the Docker host from a checkout of the Ingress release tag. This example assumes the CLI created `forj-ingress` with the standard volume and public ports. Pause deployments for all projects. Record the output privately and back up the `forj-ingress-data` volume, including keys and ACME state.

```sh
docker inspect -f '{{index .Config.Labels "dev.goforj.proxy"}} {{.Image}}' forj-ingress
docker inspect -f '{{range .Mounts}}{{println .Name .Destination}}{{end}}' forj-ingress
docker inspect -f '{{range $n, $_ := .NetworkSettings.Networks}}{{println $n}}{{end}}' forj-ingress
docker exec forj-ingress ingress list
docker build --target native -t forj-ingress:go .
```

Confirm the owner is `nginx-v1` and the mount is `forj-ingress-data /data`. For custom installations, preserve your own port bindings, networks, aliases, issuer settings and trusted root. Leave the management label off standalone containers.

Go reads the saved routes. It obtains new certificates in `/data/certmagic` and leaves NGINX's `/data/acme` cache in place. Confirm that the issuer can reach every hostname and that you have capacity for new orders. For private ACME, supply the same `INGRESS_ACME_DIRECTORY` and mount the trusted root at `/etc/ingress/ca.pem` when starting Go.

## Switch during maintenance

Drain writes and wait for long requests to finish. Keep the original container stopped for recovery. Stop at the first error. Never run both engines against the same volume at once.

```sh
docker stop -t 35 forj-ingress
docker rename forj-ingress forj-ingress-nginx
docker run -d --pull=never --name forj-ingress \
  --label dev.goforj.proxy=go-v1 --restart unless-stopped --stop-timeout 35 \
  -p 80:80 -p 443:443 -v forj-ingress-data:/data -v /etc/forj:/etc/forj:ro forj-ingress:go
```

Reconnect each project network from the inventory. Docker already attaches the default bridge. Replace the example networks and domains with yours.

```sh
docker network connect shop-production-ingress forj-ingress
docker network connect ledger-production-ingress forj-ingress
docker exec forj-ingress ingress health
docker exec forj-ingress ingress list
docker exec forj-ingress ingress status --domain shop.example.com
docker exec forj-ingress ingress status --domain ledger.example.com
```

Compare the route list with the original. The Go proxy starts certificate management for each registered hostname on startup. Retry `status` until each hostname shows its issuer and expiry. From outside the Docker host, check a known read-only endpoint on every app and verify its response. For example, run `curl -fsS https://shop.example.com/-/ready`. Resume deployments only after all checks pass.

## Roll back before resuming deployments

If a route, certificate or app check fails, stop the new proxy and put the original container back. Confirm which container owns each name before running these commands. If the new container never started, skip its stop and rename steps as appropriate.

```sh
docker stop -t 35 forj-ingress
docker rename forj-ingress forj-ingress-go
docker rename forj-ingress-nginx forj-ingress
docker start forj-ingress
docker exec forj-ingress ingress list
```

Check each domain and app again. Keep the volume and backup. Once the migration is final, retire the unused stopped container without deleting the volume.

## Update an existing Go image

Use the same maintenance window, backup, route inventory and verification steps for either Go build. A regular `forj deploy` keeps the installed proxy.

**Check certificate storage before stopping the proxy.** Earlier previews used `/data/go-acme`. The first CertMagic build leaves that directory intact for rollback and needs a new certificate for every managed name. Check that the CA can validate each domain and that you have capacity for new orders. If you use [host TLS settings](https.md), prepare them before starting the replacement. Later CertMagic builds reuse the cache in `/data/certmagic` when the issuer and volume stay the same.

Confirm the owner and variant. The example below uses the pooled image.

```sh
docker inspect -f '{{index .Config.Labels "dev.goforj.proxy"}} {{index .Config.Labels "dev.goforj.ingress.variant"}}' forj-ingress
# go-v1 pooled
docker build --target pooled -t forj-ingress:pooled .
```

Use the following commands in place of the NGINX cutover. For standard Go, build `--target native` with the tag `forj-ingress:go`, omit the variant label and use that tag in `docker run`.

```sh
docker stop -t 35 forj-ingress
docker rename forj-ingress forj-ingress-previous
docker run -d --pull=never --name forj-ingress \
  --label dev.goforj.proxy=go-v1 --label dev.goforj.ingress.variant=pooled \
  --restart unless-stopped --stop-timeout 35 \
  -p 80:80 -p 443:443 -v forj-ingress-data:/data -v /etc/forj:/etc/forj:ro forj-ingress:pooled
```

Reconnect the project networks and verify every domain as above. To roll back, use `forj-ingress-previous` in place of `forj-ingress-nginx` in the rollback commands.
