package main

import (
	"bytes"
	"slices"
	"strings"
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

// TestSnapshot verifies that route order cannot trigger a reload or lose an owner's data.
func TestSnapshot(t *testing.T) {
	t.Setenv("INGRESS_ACME_DIRECTORY", "")
	a := route{Project: "shop", Domain: "shop.example.com", Upstream: "shop-web:3000"}
	b := route{Project: "billing", Domain: "billing.example.com", Upstream: "billing-web:3001"}
	data, id, err := render([]route{a, b})
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{id, defaultIssuer, "proxy_set_header Upgrade", "ssl_reject_handshake on", "shop-web:3000 resolve", "proxy_set_header X-Forwarded-For $remote_addr"} {
		if !strings.Contains(string(data), part) {
			t.Fatal(part)
		}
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
