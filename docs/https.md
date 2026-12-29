# Configure HTTPS on the Docker host

For most apps, [register the hostname](../README.md#4-register-the-hostname) and you're done. Both Go images use [CertMagic](https://github.com/caddyserver/certmagic) to obtain and renew Let's Encrypt certificates. The proxy can answer HTTP-01 on port 80 and TLS-ALPN-01 on port 443.

If you need different validation or already have a certificate, configure the shared proxy once. Apps keep their usual deployment command.

```sh
forj deploy --host deploy@server.example.com --domain shop.example.com
```

## Choose how to serve a domain

The Go proxy reads `/etc/forj/ingress.yml` from the Docker host. New managed proxies and the [standalone example](../README.md#2-start-the-shared-proxy) mount `/etc/forj` read-only. Keep this directory under the host operator's control. Put only ingress files there. If a domain requires a specific policy, install it before registering that domain.

This example uses Cloudflare for `example.com` and its subdomains. The more specific entry for `shop.example.com` uses a certificate you supply. Other domains keep automatic HTTPS.

```yaml
tls:
  email: ops@example.com
  zones:
    example.com:
      dns:
        provider: cloudflare
        token_file: /etc/forj/secrets/cloudflare
    shop.example.com:
      certificate: /etc/forj/certs/shop.pem
      key: /etc/forj/certs/shop.key
```

The account email is optional. Write zones as lowercase DNS names. The longest matching name wins at a DNS label boundary. A zone never creates a route or authorizes a wildcard. Only registered hostnames can request certificates or receive traffic.

Choose one entry per zone.

| Entry | When to use it |
|---|---|
| `challenge: auto` | Override a parent zone's policy with automatic validation. |
| `challenge: http-01` | Let the CA validate over HTTP on port 80. |
| `challenge: tls-alpn-01` | Let the CA connect directly to the proxy over TLS on port 443. |
| `dns` | Let the CA validate a temporary DNS TXT record. Cloudflare is the supported provider. |
| `certificate` and `key` | Supply a PEM certificate chain and matching private key. You own renewal. |

For DNS validation, give the [Cloudflare provider](https://github.com/libdns/cloudflare#authenticating) a token with zone read and DNS write access. Protect the token file and private keys with restrictive permissions. Keep credentials out of the Project, Compose files and command line. If you manage the proxy container yourself, you can replace `token_file` with `token_env: CLOUDFLARE_API_TOKEN` to read an existing environment variable inside that container.

## Apply a change

After changing the YAML, token file or PEM files, run these commands on the Docker host. Replace the example domain with a registered name.

```sh
docker kill --signal HUP forj-ingress
docker logs --tail 20 forj-ingress
docker exec forj-ingress ingress status --domain shop.example.com
```

Look for `TLS configuration reloaded`. A rejected reload leaves the previous configuration serving traffic. Correct the file before restarting the proxy. An invalid file prevents startup. Use `tls: {}` to restore the defaults explicitly. A reload changes the policy for future orders and renewals. An existing managed certificate can remain valid until renewal.

The proxy checks that a supplied key matches its certificate and that the leaf is valid for each registered name. Verify the full chain from a client that trusts your issuer. The `status` command checks the certificate over loopback inside the proxy.

For a private ACME server, set `INGRESS_ACME_DIRECTORY` to the HTTPS directory URL on the proxy container and mount the CA's root certificate at `/etc/ingress/ca.pem`. Changing either requires recreating the proxy. See the [maintenance and rollback instructions](migrate-nginx.md#update-an-existing-go-image).
