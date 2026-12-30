"""Pinned controls and supported workloads for the four-proxy lab."""

TRAEFIK = "traefik:v3.8.3@sha256:1b619d8d1a5b81c0669c88bb131d09e8fbf578f5105e6d4bc516121ef7db0a09"
CADDY = "caddy:2.11.9-alpine@sha256:003a97808e781aa9f7e75cc2f43d34d461099031faf5e20faefb9f61126836f0"
NGINX = "nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce"
NAMES = {"go": "GoForj", "traefik": "Traefik", "caddy": "Caddy", "nginx": "NGINX"}


def engines(mode):
    # The official Caddy image has no Layer 4 plugin.
    if mode in ("tcp", "udp", "hold", "hold50k"):
        return ("go", "traefik", "nginx")
    return tuple(NAMES)


def control(engine, native):
    http, https = (80, 443) if native else (8080, 8443)
    if engine == "caddy":
        action = "redir https://{host}{uri} 308" if native else "import upstream"
        return (
            "Caddyfile",
            f"""{{
    admin off
    auto_https off
    servers {{
        protocols h1
    }}
}}
(upstream) {{
    reverse_proxy backend:7000 {{
        transport http {{
            compression off
            keepalive_idle_conns_per_host 1024
        }}
    }}
}}
http://:{http} {{
    {action}
}}
https://:{https} {{
    tls /cert/cert.pem /cert/key.pem
    import upstream
}}
""",
            ["--entrypoint", "caddy", "run", "--config", "/Caddyfile"],
        )
    args = [
        "--entrypoint",
        "traefik",
        f"--entrypoints.web.address=:{http}",
        f"--entrypoints.secure.address=:{https}",
        "--entrypoints.stream.address=:9000/tcp",
        "--entrypoints.packet.address=:9000/udp",
        "--entrypoints.packet.udp.timeout=5s",
        "--serverstransport.maxidleconnsperhost=1024",
        "--providers.file.filename=/routes.yml",
        "--providers.file.watch=false",
        "--global.checknewversion=false",
        "--global.sendanonymoususage=false",
    ]
    if native:
        args.append("--entrypoints.web.http.redirections.entrypoint.to=secure")
    return (
        "routes.yml",
        """tls:
  certificates:
    - certFile: /cert/cert.pem
      keyFile: /cert/key.pem
http:
  routers:
    plain: {entryPoints: [web], rule: "Host(`fixture.test`)", service: app}
    https: {entryPoints: [secure], rule: "Host(`fixture.test`)", service: app, tls: {}}
  services:
    app:
      loadBalancer:
        servers: [{url: "http://backend:7000"}]
tcp:
  routers:
    relay: {entryPoints: [stream], rule: "HostSNI(`*`)", service: app}
  services:
    app:
      loadBalancer:
        servers: [{address: "backend:7000"}]
udp:
  routers:
    relay: {entryPoints: [packet], service: app}
  services:
    app:
      loadBalancer:
        servers: [{address: "backend:7000"}]
""",
        args,
    )
