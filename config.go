package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
)

// render creates one self-contained snapshot so routes and configuration cannot diverge.
func render(routes []route) ([]byte, string, error) {
	directory, err := issuer()
	if err != nil {
		return nil, "", err
	}
	slices.SortFunc(routes, func(a, b route) int {
		if a.Project == b.Project {
			return strings.Compare(a.Listen, b.Listen)
		}
		return strings.Compare(a.Project, b.Project)
	})
	seen := map[string]bool{}
	for _, r := range routes {
		if err := r.validate(); err != nil {
			return nil, "", err
		}
		if seen[r.key()] || (r.Listen == "" && seen[r.Project]) {
			return nil, "", fmt.Errorf("duplicate project or domain for %s", r.Project)
		}
		seen[r.key()] = true
		if r.Listen == "" {
			seen[r.Project] = true
		}
	}
	encoded, err := json.Marshal(routes)
	if err != nil {
		return nil, "", err
	}
	var out strings.Builder
	fmt.Fprintf(&out, "# routes %s\n", encoded)
	if native() {
		return []byte(out.String()), fmt.Sprintf("%x", sha256.Sum256([]byte(out.String()))), nil
	}
	out.WriteString(`load_module /usr/lib/nginx/modules/ngx_http_acme_module.so;
user nginx;
worker_processes auto;
worker_shutdown_timeout 30s;
events { worker_connections 4096; }
http {
 server_tokens off;
 access_log off;
 server_names_hash_bucket_size 256;
 resolver 127.0.0.11 ipv6=off valid=2s;
 resolver_timeout 3s;
 map $http_upgrade $upgrade_connection { default upgrade; '' ''; }
 server { listen 80 default_server; return 404; }
 server { listen 443 ssl default_server; ssl_reject_handshake on; }
`)
	if len(routes) > 0 {
		fmt.Fprintf(&out, " acme_issuer managed {\n  uri %s;\n", directory)
		if _, err := os.Stat("/etc/ingress/ca.pem"); err == nil {
			out.WriteString("  ssl_trusted_certificate /etc/ingress/ca.pem;\n")
		} else if !os.IsNotExist(err) {
			return nil, "", err
		}
		out.WriteString(`  state_path /data/acme;
  accept_terms_of_service;
 }
 acme_shared_zone zone=certificates:8m;
 ssl_session_cache shared:sessions:10m;
`)
	}
	for _, r := range routes {
		// Use unique upstream zones so a replacement cannot inherit the old endpoint.
		id := fmt.Sprintf("app_%x", sha256.Sum256([]byte(r.Project+" "+r.Upstream)))[:24]
		fmt.Fprintf(&out, ` upstream %[1]s {
  zone %[1]s 64k;
  server %[2]s resolve;
  keepalive 128;
 }
 server {
  listen 80;
  server_name %[3]s;
  location / { return 308 https://$host$request_uri; }
 }
 server {
  listen 443 ssl;
  http2 on;
  server_name %[3]s;
  acme_certificate managed;
  ssl_certificate $acme_certificate;
  ssl_certificate_key $acme_certificate_key;
  ssl_certificate_cache max=4;
  if ($ssl_server_name != $host) { return 421; }
  location / {
   proxy_pass http://%[1]s;
   proxy_http_version 1.1;
   proxy_set_header Host $host;
   proxy_set_header X-Real-IP $remote_addr;
   proxy_set_header X-Forwarded-For $remote_addr;
   proxy_set_header X-Forwarded-Host $host;
   proxy_set_header X-Forwarded-Port 443;
   proxy_set_header X-Forwarded-Proto https;
   proxy_set_header Forwarded "";
   proxy_set_header Upgrade $http_upgrade;
   proxy_set_header Connection $upgrade_connection;
   proxy_read_timeout 300s;
  }
 }
`, id, r.Upstream, r.Domain)
	}
	version := fmt.Sprintf("%x", sha256.Sum256([]byte(out.String())))
	fmt.Fprintf(&out, " server { listen 127.0.0.1:18081; return 200 '%s'; }\n}\n", version)
	return []byte(out.String()), version, nil
}
