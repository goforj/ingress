package lab

import (
	_ "embed"
	"fmt"
	"strings"
)

// images keeps the shell smoke test and both Go runners on the same digests.
//
//go:embed images.env
var images string

var (
	// Traefik pins the proxy with HTTP and Layer 4 support.
	Traefik = image("TRAEFIK")
	// Caddy pins the unmodified HTTP proxy and private test issuer.
	Caddy = image("CADDY")
	// Nginx pins the HTTP and stream control for the four-way comparison.
	Nginx = image("NGINX")
)

// image reads literal assignments only. A missing pin invalidates the build.
func image(name string) string {
	for line := range strings.Lines(images) {
		if tag, ok := strings.CutPrefix(line, name+"="); ok {
			return strings.TrimSpace(tag)
		}
	}
	panic("missing image pin for " + name)
}

// Engines returns the report order. Stock Caddy has no Layer 4 plugin.
func Engines(mode string) []string {
	switch mode {
	case "tcp", "udp", "hold", "hold50k":
		return []string{"go", "traefik", "nginx"}
	default:
		return []string{"go", "traefik", "caddy", "nginx"}
	}
}

// Label gives CLI output, tables and charts consistent proxy names.
func Label(engine string) string {
	switch engine {
	case "go":
		return "GoForj"
	case "traefik":
		return "Traefik"
	case "caddy":
		return "Caddy"
	case "nginx":
		return "NGINX"
	}
	return engine
}

// Control configures Caddy or Traefik for the same backend as the measured
// proxy. Only the standalone development fixture forwards unencrypted HTTP.
func Control(engine string, native bool) (filename, config string, args []string) {
	http, https := 8080, 8443
	action := "import upstream"
	if native {
		http, https = 80, 443
		action = "redir https://{host}{uri} 308"
	}
	if engine == "caddy" {
		return "Caddyfile", fmt.Sprintf(caddyfile, http, action, https),
			[]string{"--entrypoint", "caddy", "run", "--config", "/Caddyfile"}
	}
	args = []string{
		"--entrypoint", "traefik",
		fmt.Sprintf("--entrypoints.web.address=:%d", http),
		fmt.Sprintf("--entrypoints.secure.address=:%d", https),
		"--entrypoints.stream.address=:9000/tcp",
		"--entrypoints.packet.address=:9000/udp",
		"--entrypoints.packet.udp.timeout=5s",
		"--serverstransport.maxidleconnsperhost=1024",
		"--providers.file.filename=/routes.yml",
		"--providers.file.watch=false",
		"--global.checknewversion=false",
		"--global.sendanonymoususage=false",
	}
	if native {
		args = append(args, "--entrypoints.web.http.redirections.entrypoint.to=secure")
	}
	return "routes.yml", routes, args
}

// caddyfile holds Caddy to the HTTP/1.1 protocol used by the benchmark clients.
const caddyfile = `{
    admin off
    auto_https off
    servers {
        protocols h1
    }
}
(upstream) {
    reverse_proxy backend:7000 {
        transport http {
            compression off
            keepalive_idle_conns_per_host 1024
        }
    }
}
http://:%d {
    %s
}
https://:%d {
    tls /cert/cert.pem /cert/key.pem
    import upstream
}
`

// routes keeps the stream listeners on the same backend as the web routes.
const routes = `tls:
  certificates:
    - certFile: /cert/cert.pem
      keyFile: /cert/key.pem
http:
  routers:
    plain: {entryPoints: [web], rule: "Host(` + "`fixture.test`" + `)", service: app}
    https: {entryPoints: [secure], rule: "Host(` + "`fixture.test`" + `)", service: app, tls: {}}
  services:
    app:
      loadBalancer:
        servers: [{url: "http://backend:7000"}]
tcp:
  routers:
    relay: {entryPoints: [stream], rule: "HostSNI(` + "`*`" + `)", service: app}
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
`

// NginxConfig keeps remote benchmarks and long-running soaks on the same fixture.
//
//go:embed nginx.conf
var NginxConfig string
