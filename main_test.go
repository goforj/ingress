package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"slices"
	"testing"
)

// TestOwnership protects other Projects and disallows stale deletion after a rename.
func TestOwnership(t *testing.T) {
	a := route{Project: "shop", Domain: "shop.example.com", Upstream: "shop-web:3000"}
	b := route{Project: "billing", Domain: "billing.example.com", Upstream: "billing-web:3001"}
	old := []route{a, b}
	for _, remove := range []bool{false, true} {
		conflict := b
		conflict.Domain = a.Domain
		if _, err := change(old, conflict, remove); err == nil {
			t.Fatal("domain collision")
		}
	}
	renamed := a
	renamed.Domain = "new.example.com"
	if _, err := change(old, renamed, true); err == nil {
		t.Fatal("stale deletion")
	}
	next, err := change(old, renamed, false)
	if err != nil || !slices.Equal(next, []route{b, renamed}) {
		t.Fatal(next, err)
	}
	for range 2 {
		next, err = change(next, renamed, true)
		if err != nil || !slices.Equal(next, []route{b}) {
			t.Fatal(next, err)
		}
	}
}

// TestInput confines the rendered configuration to literal service names and valid hosts.
func TestInput(t *testing.T) {
	for _, bad := range []route{
		{Project: "", Domain: "test.example", Upstream: "app:80"}, {Project: "a/b", Domain: "test.example", Upstream: "app:80"},
		{Project: "a", Domain: "localhost", Upstream: "app:80"}, {Project: "a", Domain: "127.0.0.1", Upstream: "app:80"}, {Project: "a", Domain: "*.test", Upstream: "app:80"},
		{Project: "a", Domain: "a.\nfoo", Upstream: "app:80"}, {Project: "a", Domain: "test.example", Upstream: "app;:80"},
		{Project: "a", Domain: "test.example", Upstream: "app:0"}, {Project: "a", Domain: "test.example", Upstream: "app:65536"},
		{Project: "a", Domain: "test.example", Upstream: "app:+80"}, {Project: "a", Domain: "test.example", Upstream: "localhost:80"},
		{Project: "a", Domain: "test.example", Upstream: "app"}, {Project: "a", Domain: "test.example", Upstream: "app:hi"},
	} {
		if _, err := change(nil, bad, false); err == nil {
			t.Fatal(bad)
		}
		if _, _, err := render([]route{bad}); err == nil {
			t.Fatal(bad)
		}
	}
	for _, raw := range []string{"http://issuer.test/directory", "https://issuer.test/a;", "https://issuer.test/\n", "://"} {
		t.Setenv("INGRESS_ACME_DIRECTORY", raw)
		if _, _, err := render(nil); err == nil {
			t.Fatal(raw)
		}
	}
	for _, args := range [][]string{nil, {"invalid"}, {"list", "extra"}, {"list", "--unknown"}, {"status", "--domain", "bad"}} {
		if run(args) == nil {
			t.Fatal(args)
		}
	}
}

// TestDrainDomain directs operators to the required hostname before contacting the proxy.
func TestDrainDomain(t *testing.T) {
	for _, args := range [][]string{{"drain"}, {"drain", "--domain", "localhost"}} {
		err := run(args)
		if err == nil || err.Error() != "drain requires a valid --domain, for example --domain shop.example.com" {
			t.Fatalf("%v returned %v", args, err)
		}
	}
}

// TestSnapshot verifies that route order cannot trigger a reload or lose an owner's data.
func TestSnapshot(t *testing.T) {
	t.Setenv("INGRESS_ACME_DIRECTORY", "")
	a := route{Project: "shop", Domain: "shop.example.com", Upstream: "shop-web:3000"}
	b := route{Project: "billing", Domain: "billing.example.com", Upstream: "billing-web:3001"}
	data, id, err := render([]route{a, b})
	if err != nil {
		t.Fatal(err)
	}
	want := "# routes [{\"project\":\"billing\",\"domain\":\"billing.example.com\",\"upstream\":\"billing-web:3001\"},{\"project\":\"shop\",\"domain\":\"shop.example.com\",\"upstream\":\"shop-web:3000\"}]\n"
	if string(data) != want || id != fmt.Sprintf("%x", sha256.Sum256(data)) {
		t.Fatalf("snapshot changed: %s (%s)", data, id)
	}
	routes, err := decodeRoutes(data)
	if err != nil || !slices.Equal(routes, []route{b, a}) {
		t.Fatal(routes, err)
	}
	again, id2, err := render(routes)
	if err != nil || !bytes.Equal(data, again) || id != id2 {
		t.Fatal("unstable snapshot")
	}
	for _, bad := range []string{"", "missing\n", "# routes null\n", "# routes [\n", "# routes [{}]\n"} {
		if _, err := decodeRoutes([]byte(bad)); err == nil {
			t.Fatal(bad)
		}
	}
	if _, _, err := render([]route{a, a}); err == nil {
		t.Fatal("duplicate entry")
	}
}

// TestV010Snapshot preserves routes stored by the historical NGINX release.
func TestV010Snapshot(t *testing.T) {
	// This snapshot was rendered by v0.1.0, commit a12ef3cdac6aa9661576c8d267aa9ac03923f829.
	const snapshot = `# routes [{"project":"billing","domain":"billing.example.com","upstream":"billing-web:3001"},{"project":"shop","domain":"shop.example.com","upstream":"shop-web:3000"}]
load_module /usr/lib/nginx/modules/ngx_http_acme_module.so;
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
 acme_issuer managed {
  uri https://acme-v02.api.letsencrypt.org/directory;
  state_path /data/acme;
  accept_terms_of_service;
 }
 acme_shared_zone zone=certificates:8m;
 ssl_session_cache shared:sessions:10m;
 upstream app_21e7ecab56f4d91702bc {
  zone app_21e7ecab56f4d91702bc 64k;
  server billing-web:3001 resolve;
  keepalive 128;
 }
 server {
  listen 80;
  server_name billing.example.com;
  location / { return 308 https://$host$request_uri; }
 }
 server {
  listen 443 ssl;
  http2 on;
  server_name billing.example.com;
  acme_certificate managed;
  ssl_certificate $acme_certificate;
  ssl_certificate_key $acme_certificate_key;
  ssl_certificate_cache max=4;
  if ($ssl_server_name != $host) { return 421; }
  location / {
   proxy_pass http://app_21e7ecab56f4d91702bc;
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
 upstream app_cd745b4d9f0dcd891572 {
  zone app_cd745b4d9f0dcd891572 64k;
  server shop-web:3000 resolve;
  keepalive 128;
 }
 server {
  listen 80;
  server_name shop.example.com;
  location / { return 308 https://$host$request_uri; }
 }
 server {
  listen 443 ssl;
  http2 on;
  server_name shop.example.com;
  acme_certificate managed;
  ssl_certificate $acme_certificate;
  ssl_certificate_key $acme_certificate_key;
  ssl_certificate_cache max=4;
  if ($ssl_server_name != $host) { return 421; }
  location / {
   proxy_pass http://app_cd745b4d9f0dcd891572;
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
 server { listen 127.0.0.1:18081; return 200 '97617f02db2016aab83e2f82802903eaaabfb096944573a65cb9402ee6c04885'; }
}
`
	want := []route{
		{Project: "billing", Domain: "billing.example.com", Upstream: "billing-web:3001"},
		{Project: "shop", Domain: "shop.example.com", Upstream: "shop-web:3000"},
	}
	routes, err := decodeRoutes([]byte(snapshot))
	if err != nil || !slices.Equal(routes, want) {
		t.Fatal(routes, err)
	}
	data, _, err := render(routes)
	line, _, _ := bytes.Cut([]byte(snapshot), []byte("\n"))
	if err != nil || !bytes.Equal(data, append(line, '\n')) {
		t.Fatalf("persisted route data changed: %s, %v", data, err)
	}
}
