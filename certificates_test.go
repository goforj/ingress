package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/caddyserver/certmagic"
	"github.com/libdns/cloudflare"
	"github.com/mholt/acmez/v3"
	"github.com/mholt/acmez/v3/acme"
)

// certificateEdge lets tests prepare new routes without ever enabling an external ACME request.
func certificateEdge(t *testing.T) (*edge, string) {
	t.Helper()
	t.Setenv("INGRESS_ACME_DIRECTORY", "https://ca.lab.test/directory")
	dir := t.TempDir()
	path := filepath.Join(dir, "ingress.yml")
	e := new(edge)
	certs, err := e.newCertificates(path, dir, filepath.Join(dir, "ca.pem"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(certs.cache.Stop)
	e.certs = certs
	if err := e.publish(nil); err != nil {
		t.Fatal(err)
	}
	return e, path
}

// policyFile writes each version separately so a rejected reload can be checked against the previous one.
func policyFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}

// challengeStorage mimics an order that another instance of the same ACME client started.
type challengeStorage struct{ certmagic.Storage }

// Load presents the test challenge through CertMagic's distributed solver without a live CA.
func (s challengeStorage) Load(ctx context.Context, key string) ([]byte, error) {
	if strings.HasSuffix(key, "/challenge_tokens/example.com.json") {
		return []byte(`{"type":"http-01","identifier":{"type":"dns","value":"example.com"},"token":"test-token","keyAuthorization":"test-key-authorization"}`), nil
	}
	return s.Storage.Load(ctx, key)
}

// pendingStorage holds an order at the first storage read so cancellation needs no external ACME server.
type pendingStorage struct {
	certmagic.Storage
	started chan context.Context
}

// Load exposes the certificate manager's lifetime without letting it start a real order.
func (s pendingStorage) Load(ctx context.Context, _ string) ([]byte, error) {
	select {
	case s.started <- ctx:
		<-ctx.Done()
	case <-ctx.Done():
	}
	return nil, ctx.Err()
}

// TestCertificateJobLifetime checks that handoffs preserve an order and policy changes retire it.
func TestCertificateJobLifetime(t *testing.T) {
	e, path := certificateEdge(t)
	started := make(chan context.Context)
	e.certs.storage = pendingStorage{e.certs.storage, started}
	e.certs.jobs = make(map[string]context.CancelFunc)
	defer func() { e.certs.activate(e.current.Load().sites, nil) }()
	order := func() context.Context {
		t.Helper()
		select {
		case ctx := <-started:
			return ctx
		case <-time.After(5 * time.Second):
			t.Fatal("certificate management did not start")
			return nil
		}
	}
	routes := []route{{Project: "shop", Domain: "shop.example.com", Upstream: "shop:3000"}}
	if err := e.publish(routes); err != nil {
		t.Fatal(err)
	}
	initial := order()
	routes[0].Upstream = "replacement:3000"
	if err := e.publish(routes); err != nil {
		t.Fatal(err)
	}
	policyFile(t, path, "tls: {}")
	if err := e.reloadTLS(path); err != nil || initial.Err() != nil {
		t.Fatal("handoff or equivalent policy interrupted a pending order", err)
	}
	policyFile(t, path, "tls: {zones: {example.com: {challenge: http-01}}}")
	if err := e.reloadTLS(path); err != nil || !errors.Is(initial.Err(), context.Canceled) {
		t.Fatal("old order survived a policy change", err)
	}
	replacement := order()
	if err := e.publish(nil); err != nil || !errors.Is(replacement.Err(), context.Canceled) || len(e.certs.jobs) != 0 {
		t.Fatal("order survived route withdrawal", err)
	}
}

// TestChallengePolicy checks HTTP and TLS challenge selection and continued access during handoff.
func TestChallengePolicy(t *testing.T) {
	e, path := certificateEdge(t)
	e.certs.storage = challengeStorage{e.certs.storage}
	name := "example.com"
	routes := []route{{Project: "shop", Domain: name, Upstream: "shop:8000"}, {Project: "two", Domain: "two.example.com", Upstream: "two:8000"}}
	if err := e.publish(routes); err != nil {
		t.Fatal(err)
	}
	request := func(status int) {
		t.Helper()
		w := httptest.NewRecorder()
		e.servePlain(w, httptest.NewRequest("GET", "http://example.com/.well-known/acme-challenge/test-token", nil))
		if w.Code != status || status == 200 && w.Body.String() != "test-key-authorization" {
			t.Fatalf("challenge response %d, %q", w.Code, w.Body.String())
		}
	}
	request(200)
	auto := e.current.Load().sites[name].auto
	if auto != e.current.Load().sites["two.example.com"].auto || auto.issuer.DisableHTTPChallenge || auto.issuer.DisableTLSALPNChallenge || auto.issuer.DNS01Solver != nil || auto.issuer.CA != "https://ca.lab.test/directory" {
		t.Fatal("expected one automatic issuer for both sites")
	}
	if cfg, err := e.renewalConfig(certmagic.Certificate{Names: []string{name}}); err != nil || cfg != auto.manager {
		t.Fatal("renewal ignored active route")
	}
	routes[0].Upstream = "replacement:8000"
	if err := e.publish(routes); err != nil || e.current.Load().sites[name].auto != auto {
		t.Fatal("handoff replaced the certificate manager", err)
	}
	policyFile(t, path, "tls:\n  email: ops@example.com\n  zones:\n    example.com: {challenge: http-01}\n    two.example.com: {challenge: tls-alpn-01}\n")
	if err := e.reloadTLS(path); err != nil {
		t.Fatal(err)
	}
	sites := e.current.Load().sites
	httpOnly, tlsOnly := sites[name].auto.issuer, sites["two.example.com"].auto.issuer
	if httpOnly.Email != "ops@example.com" || !httpOnly.DisableTLSALPNChallenge || httpOnly.DisableHTTPChallenge || tlsOnly.DisableTLSALPNChallenge || !tlsOnly.DisableHTTPChallenge {
		t.Fatal("unexpected challenge selection")
	}
	request(200)
	if _, err := e.getCertificate(&tls.ClientHelloInfo{ServerName: name, SupportedProtos: []string{acmez.ACMETLS1Protocol}}); err == nil {
		t.Fatal("HTTP-only name served an ALPN challenge")
	}
	if err := e.reloadTLS(path); err != nil || e.current.Load().sites[name].auto != sites[name].auto {
		t.Fatal("identical reload discarded a live order", err)
	}
	if err := e.publish(nil); err != nil {
		t.Fatal(err)
	}
	request(404)
	if _, err := e.renewalConfig(certmagic.Certificate{Names: []string{name}}); err == nil {
		t.Fatal("removed name can renew")
	}
}

// TestWithdrawnDNSPolicy blocks delayed jobs and DNS writes after a secret rotation or removal.
func TestWithdrawnDNSPolicy(t *testing.T) {
	e, path := certificateEdge(t)
	name := "shop.example.com"
	t.Setenv("CF_TEST_TOKEN", "first")
	policyFile(t, path, "tls: {zones: {example.com: {dns: {provider: cloudflare, token_env: CF_TEST_TOKEN}}}}")
	if err := e.reloadTLS(path); err != nil {
		t.Fatal(err)
	}
	if err := e.publish([]route{{Project: "shop", Domain: name, Upstream: "shop:3000"}}); err != nil {
		t.Fatal(err)
	}
	event := func(a *automation) error {
		return a.manager.OnEvent(t.Context(), "cert_obtaining", map[string]any{"identifier": name})
	}
	stale := func(a *automation) {
		t.Helper()
		if event(a) == nil {
			t.Fatal("stale renewal attempted")
		}
		challenge := acme.Challenge{Identifier: acme.Identifier{Type: "dns", Value: name}}
		if err := a.issuer.DNS01Solver.Present(t.Context(), challenge); err == nil || err.Error() != "certificate policy withdrawn" {
			t.Fatalf("stale DNS write was not rejected: %v", err)
		}
	}
	first := e.current.Load().sites[name].auto
	solver := first.issuer.DNS01Solver.(*routeDNS)
	if !first.issuer.DisableHTTPChallenge || !first.issuer.DisableTLSALPNChallenge || solver.DNSProvider.(*cloudflare.Provider).APIToken != "first" {
		t.Fatal("DNS does not have exclusive control of the challenge")
	}
	if event(first) != nil || first.manager.ShouldEmitFunc("tls_get_certificate") || first.manager.OnEvent(t.Context(), "cert_obtained", nil) != nil {
		t.Fatal("unexpected event handling")
	}
	t.Setenv("CF_TEST_TOKEN", "next")
	if err := e.reloadTLS(path); err != nil {
		t.Fatal(err)
	}
	second := e.current.Load().sites[name].auto
	if event(second) != nil || first == second {
		t.Fatal("did not activate replacement DNS token")
	}
	stale(first)
	if err := e.publish(nil); err != nil {
		t.Fatal(err)
	}
	stale(second)
}

// suppliedPolicy reuses the test server's matching example.com key pair for SNI tests.
func suppliedPolicy(t *testing.T, dir string) string {
	t.Helper()
	server := httptest.NewTLSServer(http.NotFoundHandler())
	defer server.Close()
	pair := server.TLS.Certificates[0]
	key, err := x509.MarshalPKCS8PrivateKey(pair.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	certPath, keyPath := filepath.Join(dir, "site.crt"), filepath.Join(dir, "site.key")
	policyFile(t, certPath, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: pair.Certificate[0]})))
	policyFile(t, keyPath, string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key})))
	return "tls:\n  zones:\n    example.com:\n      certificate: " + certPath + "\n      key: " + keyPath + "\n"
}

// TestManagedSessionWithdrawal checks both certificate lookup and TLS tickets against the live route.
func TestManagedSessionWithdrawal(t *testing.T) {
	e, _ := certificateEdge(t)
	const host = "example.com"
	if err := e.publish([]route{{Project: "demo", Domain: host, Upstream: "demo:3000"}}); err != nil {
		t.Fatal(err)
	}
	source := httptest.NewTLSServer(http.NotFoundHandler())
	defer source.Close()
	manager := e.registeredSite(host).auto.manager
	if _, err := manager.CacheUnmanagedTLSCertificate(t.Context(), source.TLS.Certificates[0], nil); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	server.TLS = e.tlsConfig()
	server.StartTLS()
	defer server.Close()
	roots := x509.NewCertPool()
	roots.AddCert(source.Certificate())
	client := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{
		DisableKeepAlives: true,
		TLSClientConfig: &tls.Config{
			RootCAs: roots, ServerName: host, MinVersion: tls.VersionTLS13,
			ClientSessionCache: tls.NewLRUClientSessionCache(1),
		},
	}}
	for _, resume := range []bool{false, true} {
		resp, err := client.Get(server.URL)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.TLS.DidResume != resume {
			t.Fatalf("expected session resumption %t", resume)
		}
	}
	if err := e.publish(nil); err != nil {
		t.Fatal(err)
	}
	if resp, err := client.Get(server.URL); err == nil {
		resp.Body.Close()
		t.Fatal("resumed TLS session for a withdrawn name")
	}
}

// TestAtomicTLSReload keeps the prior snapshot when an explicit policy is missing, malformed or mismatched.
func TestAtomicTLSReload(t *testing.T) {
	e, path := certificateEdge(t)
	r := route{Project: "shop", Domain: "example.com", Upstream: "shop:3000"}
	if err := e.publish([]route{r}); err != nil {
		t.Fatal(err)
	}
	text := suppliedPolicy(t, filepath.Dir(path))
	policyFile(t, path, text)
	if err := e.reloadTLS(path); err != nil {
		t.Fatal(err)
	}
	before := e.current.Load()
	get := e.tlsConfig().GetCertificate
	if _, err := get(&tls.ClientHelloInfo{ServerName: "EXAMPLE.COM"}); err != nil {
		t.Fatal(err)
	}
	if _, err := get(&tls.ClientHelloInfo{ServerName: "no.example.com"}); err == nil {
		t.Fatal("zone authorized an unknown name")
	}
	if _, err := e.renewalConfig(certmagic.Certificate{Names: []string{r.Domain}}); err == nil {
		t.Fatal("PEM host was eligible for renewal")
	}
	if err := e.publish([]route{r, {Project: "uncovered", Domain: "uncovered.nested.example.com", Upstream: "other:3000"}}); err == nil {
		t.Fatal("PEM does not cover added route")
	}
	policyFile(t, path, "tls: {unknown: value}")
	if err := e.reloadTLS(path); err == nil {
		t.Fatal("invalid configuration accepted")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := e.reloadTLS(path); err == nil || before != e.current.Load() {
		t.Fatal("missing configuration reverted to ACME")
	}
	policyFile(t, path, "tls: {}")
	if err := e.reloadTLS(path); err != nil || e.current.Load().sites[r.Domain].auto == nil {
		t.Fatal("explicit automatic reset failed", err)
	}
	r.Domain = "uncovered.nested.example.com"
	if err := e.publish([]route{r}); err != nil {
		t.Fatal(err)
	}
	before = e.current.Load()
	policyFile(t, path, text)
	if err := e.reloadTLS(path); err == nil || before != e.current.Load() {
		t.Fatal("invalid certificate replaced the working route")
	}
}

// TestRouteTLSRace verifies handshakes observe one complete snapshot during reloads and withdrawals.
func TestRouteTLSRace(t *testing.T) {
	e, path := certificateEdge(t)
	policyFile(t, path, suppliedPolicy(t, filepath.Dir(path)))
	if err := e.reloadTLS(path); err != nil {
		t.Fatal(err)
	}
	routes := []route{{Project: "shop", Domain: "example.com", Upstream: "shop:3000"}}
	cfg := e.tlsConfig()
	state := tls.ConnectionState{ServerName: "example.com", DidResume: true}
	if err := e.publish(routes); err != nil {
		t.Fatal(err)
	}
	if err := cfg.VerifyConnection(state); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 120 {
				pair, err := cfg.GetCertificate(&tls.ClientHelloInfo{ServerName: "example.com"})
				if err == nil && pair.Leaf.VerifyHostname("example.com") != nil {
					t.Error("served wrong certificate")
				}
			}
		})
	}
	for range 12 {
		if err := e.reloadTLS(path); err != nil {
			t.Fatal(err)
		}
		if err := e.publish(nil); err != nil {
			t.Fatal(err)
		}
		if err := cfg.VerifyConnection(state); err == nil {
			t.Fatal("withdrawn name resumed")
		}
		if err := e.publish(routes); err != nil {
			t.Fatal(err)
		}
	}
	wg.Wait()
}

// TestCertificateStartup prevents malformed config and private trust roots from activating.
func TestCertificateStartup(t *testing.T) {
	var e edge
	dir := t.TempDir()
	path, ca := filepath.Join(dir, "ingress.yml"), filepath.Join(dir, "ca.pem")
	policyFile(t, path, "tls: [bad]")
	if _, err := e.newCertificates(path, dir, ca); err == nil {
		t.Fatal("accepted invalid configuration")
	}
	policyFile(t, path, "tls: {}")
	policyFile(t, ca, "bad")
	if _, err := e.newCertificates(path, dir, ca); err == nil {
		t.Fatal("accepted invalid private root")
	}
	if _, err := e.newCertificates(path, dir, dir); err == nil {
		t.Fatal("accepted directory as private root")
	}
	suppliedPolicy(t, dir)
	c, err := e.newCertificates(path, dir, filepath.Join(dir, "site.crt"))
	if err != nil || c.roots == nil {
		t.Fatal("valid CA rejected", err)
	}
	c.cache.Stop()
}

// TestBindBeforeIssuance ensures a busy listener cannot trigger new orders or leave a partial server.
func TestBindBeforeIssuance(t *testing.T) {
	e, _ := certificateEdge(t)
	if err := e.publish([]route{{Project: "shop", Domain: "shop.example.com", Upstream: "shop:3000"}}); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	err = e.runServers(t.Context(), []*http.Server{{Addr: "127.0.0.1:0"}, {Addr: l.Addr().String()}})
	if err == nil || errors.Is(err, context.Canceled) || e.certs.jobs != nil {
		t.Fatal("started certificate management before binding all ports", err)
	}
}
