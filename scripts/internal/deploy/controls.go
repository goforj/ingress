package deploy

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/goforj/ingress/scripts/internal/lab"
)

// routing keeps each workload's private endpoint and trusted certificate together.
type routing struct{ net, edge, cert string }

// staticProxy isolates each control workload so a failed proxy cannot poison another.
func (r *runner) staticProxy(stack *cleanup, root string, projects map[string]string, engine string) (routing, error) {
	suffix, e := unique(6)
	if e != nil {
		return routing{}, e
	}
	net, e := r.network(stack, "control-"+suffix)
	if e != nil {
		return routing{}, e
	}
	directory := filepath.Join(root, engine)
	if e = os.Mkdir(directory, 0700); e != nil {
		return routing{}, e
	}
	cert := filepath.Join(directory, "cert.pem")
	if _, e = r.run(
		"", nil, "openssl", "req", "-x509", "-newkey", "ec", "-pkeyopt",
		"ec_paramgen_curve:prime256v1", "-nodes", "-days", "2", "-keyout",
		filepath.Join(directory, "key.pem"), "-out", cert, "-subj", "/CN=shop.lab.test", "-addext",
		"subjectAltName=DNS:shop.lab.test,DNS:ledger.lab.test",
	); e != nil {
		return routing{}, e
	}
	text, config, args, e := controlConfig(projects, engine)
	if e != nil {
		return routing{}, e
	}
	if e = write(filepath.Join(directory, config), text); e != nil {
		return routing{}, e
	}
	create := []string{"--network", net}
	create = append(create, aliases...)
	create = append(create, limits...)
	create = append(create, args...)
	edge, e := r.create(stack, create...)
	if e != nil {
		return routing{}, e
	}
	if _, e = r.docker("cp", directory, edge+":/fixture"); e != nil {
		return routing{}, e
	}
	for _, name := range []string{"shop", "ledger"} {
		if _, e = r.docker("network", "connect", projects[name]+"-ingress", edge); e != nil {
			return routing{}, e
		}
	}
	if _, e = r.docker("start", edge); e != nil {
		return routing{}, e
	}
	probe, e := r.create(
		stack, "--network", net, "--entrypoint", "sh", lab.Caddy, "-ec",
		`for app in shop ledger; do test "$(curl -fsS --retry 5 --retry-all-errors --max-time 3 --cacert /root.crt https://$app.lab.test/api/v1/hello)" = "$app-v1"; done`,
	)
	if e != nil {
		return routing{}, e
	}
	if _, e = r.docker("cp", cert, probe+":/root.crt"); e != nil {
		return routing{}, e
	}
	if _, e = r.docker("start", "-a", probe); e != nil {
		return routing{}, e
	}
	code, e := r.docker("wait", probe)
	if e != nil {
		return routing{}, e
	}
	if code != "0" {
		return routing{}, fmt.Errorf("static control did not route both Apps")
	}
	return routing{net, edge, cert}, nil
}

// controlConfig preserves the pinned proxy transports and both App routes.
func controlConfig(projects map[string]string, engine string) (string, string, []string, error) {
	var b strings.Builder
	switch engine {
	case "caddy":
		b.WriteString("{\n admin off\n auto_https off\n}\n")
		for _, name := range []string{"shop", "ledger"} {
			fmt.Fprintf(&b, `%s.lab.test {
 tls /fixture/cert.pem /fixture/key.pem
 reverse_proxy %s-web:3000 {
  transport http {
   compression off
   keepalive_idle_conns_per_host 1024
  }
 }
}
`, name, projects[name])
		}
		return b.String(), "Caddyfile", []string{"--entrypoint", "caddy", lab.Caddy, "run", "--config", "/fixture/Caddyfile"}, nil
	case "nginx":
		b.WriteString("worker_processes auto;\nevents { worker_connections 8192; }\nhttp {\n")
		for _, name := range []string{"shop", "ledger"} {
			fmt.Fprintf(&b, `upstream %s { server %s-web:3000; keepalive 1024; }
server {
 listen 443 ssl;
 http2 on;
 server_name %s.lab.test;
 ssl_certificate /fixture/cert.pem;
 ssl_certificate_key /fixture/key.pem;
 location / {
  proxy_pass http://%s;
  proxy_http_version 1.1;
  proxy_set_header Connection "";
  proxy_set_header Host $host;
  proxy_buffering off;
 }
}
`, name, projects[name], name, name)
		}
		b.WriteString("}\n")
		return b.String(), "nginx.conf", []string{"--entrypoint", "nginx", lab.Nginx, "-c", "/fixture/nginx.conf", "-g", "daemon off;"}, nil
	case "traefik":
		b.WriteString("tls:\n  certificates:\n    - certFile: /fixture/cert.pem\n      keyFile: /fixture/key.pem\nhttp:\n  routers:\n")
		for _, name := range []string{"shop", "ledger"} {
			fmt.Fprintf(&b, "    %s: {entryPoints: [secure], rule: \"Host(`%s.lab.test`)\", service: %s, tls: {}}\n", name, name, name)
		}
		b.WriteString("  services:\n")
		for _, name := range []string{"shop", "ledger"} {
			fmt.Fprintf(&b, "    %s: {loadBalancer: {servers: [{url: \"http://%s-web:3000\"}]}}\n", name, projects[name])
		}
		return b.String(), "routes.yml", []string{
			"--entrypoint", "traefik", lab.Traefik, "--entrypoints.secure.address=:443",
			"--serverstransport.maxidleconnsperhost=1024",
			"--providers.file.filename=/fixture/routes.yml", "--providers.file.watch=false",
			"--global.checknewversion=false", "--global.sendanonymoususage=false",
		}, nil
	}
	return "", "", nil, fmt.Errorf("unknown static control %q", engine)
}
