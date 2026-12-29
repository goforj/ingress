package main

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestNativeRouteSwap proves old requests finish while new requests use the new upstream.
func TestNativeRouteSwap(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	old := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-release
		io.WriteString(w, "old")
	}))
	defer old.Close()
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	next := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "shop.example.com" || r.Header.Get("X-Forwarded-For") != "192.0.2.1" || r.Header.Get("Forwarded") != "" || r.Header.Get("X-Forwarded-Proto") != "https" || r.Header.Get("X-Forwarded-Port") != "443" || r.Header.Get("X-Real-IP") != "192.0.2.1" || r.Header.Get("X-Forwarded-Host") != r.Host {
			t.Errorf("incorrect forwarding headers %v", r.Header)
		}
		io.WriteString(w, "new")
	}))
	defer next.Close()
	e, _ := certificateEdge(t)
	r := route{Project: "shop", Domain: "shop.example.com", Upstream: "shop-web:3000"}
	publish := func(addr string) {
		if err := e.publish([]route{r}); err != nil {
			t.Fatal(err)
		}
		e.current.Load().hosts[r.Domain].Transport.(*http.Transport).DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, network, addr)
		}
	}
	publish(old.Listener.Addr().String())
	call := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", "https://shop.example.com:443/", nil)
		req.TLS.ServerName = r.Domain
		req.Header.Set("X-Forwarded-For", "stale")
		req.Header.Set("Forwarded", "stale")
		w := httptest.NewRecorder()
		e.ServeHTTP(w, req)
		return w
	}
	out := make(chan *httptest.ResponseRecorder, 1)
	go func() { out <- call() }()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("upstream not reached")
	}
	r.Upstream = "other-web:3000"
	publish(next.Listener.Addr().String())
	if e.drained(r.Domain) || !e.drained("unrelated.test") {
		t.Fatal("wrong drain state")
	}
	if err := e.publish([]route{r, r}); err == nil {
		t.Fatal("accepted invalid snapshot")
	}
	if w := call(); w.Body.String() != "new" {
		t.Fatal(w.Body.String())
	}
	close(release)
	if w := <-out; w.Body.String() != "old" {
		t.Fatal(w.Body.String())
	}
	if !e.drained(r.Domain) {
		t.Fatal("old request still tracked")
	}
	if err := e.publish([]route{}); err != nil {
		t.Fatal(err)
	}
	if call().Code != 404 || e.registeredSite(r.Domain) != nil {
		t.Fatal("still serving removed domain")
	}
}

// TestNativeHosts limits redirects, forwarding and certificate requests to the active domain.
func TestNativeHosts(t *testing.T) {
	e, _ := certificateEdge(t)
	if err := e.publish([]route{{Project: "shop", Domain: "shop.example.com", Upstream: "shop-web:3000"}}); err != nil {
		t.Fatal(err)
	}
	cfg, handler := e.tlsConfig(), http.HandlerFunc(e.servePlain)
	if _, err := cfg.GetCertificate(&tls.ClientHelloInfo{ServerName: "absent.example.com"}); err == nil {
		t.Fatal("unregistered name accepted")
	}
	if e.registeredSite("SHOP.example.com.") == nil || e.registeredSite("shop.example.com:443") != nil {
		t.Fatal("unexpected SNI normalization")
	}
	for _, tc := range []struct {
		host   string
		status int
	}{{"http://shop.example.com/a?q=1", 308}, {"http://other.example.com/", 404}, {"https://shop.example.com/", 421}} {
		req := httptest.NewRequest("GET", tc.host, nil)
		if req.TLS != nil {
			req.TLS.ServerName = "other.example.com"
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != tc.status || w.Code == 308 && w.Header().Get("Location") != "https://shop.example.com/a?q=1" {
			t.Fatalf("%s %d %v", tc.host, w.Code, w.Header())
		}
	}
	for _, path := range []string{"/", "/reload"} {
		w := httptest.NewRecorder()
		e.control(w, httptest.NewRequest("GET", path, nil))
		if path == "/" && w.Body.String() != e.current.Load().version || path != "/" && w.Code != 404 {
			t.Fatal(w.Code)
		}
	}
	t.Setenv("INGRESS_ACME_DIRECTORY", "bad")
	if _, err := e.newCertificates(policyPath, t.TempDir(), ""); err == nil {
		t.Fatal("invalid issuer")
	}
}

// TestNativeShutdown checks that the server waits for an active response before exiting.
func TestNativeShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	entered, release := make(chan struct{}), make(chan struct{})
	srv := &http.Server{Addr: "127.0.0.1:0", Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(entered)
		<-release
		io.WriteString(w, "finished")
	})}
	addr := make(chan string, 1)
	srv.BaseContext = func(l net.Listener) context.Context { addr <- l.Addr().String(); return context.Background() }
	done := make(chan error, 1)
	go func() { done <- new(edge).runServers(ctx, []*http.Server{srv}) }()
	var host string
	select {
	case host = <-addr:
	case err := <-done:
		t.Fatal(err)
	case <-time.After(3 * time.Second):
		t.Fatal("listen timeout")
	}
	result := make(chan string, 1)
	go func() {
		resp, err := http.Get("http://" + host)
		if err != nil {
			result <- err.Error()
			return
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		result <- string(body)
	}()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("request timeout")
	}
	cancel()
	select {
	case err := <-done:
		t.Fatalf("aborted early: %v", err)
	case <-time.After(30 * time.Millisecond):
	}
	close(release)
	if text := <-result; strings.TrimSpace(text) != "finished" {
		t.Fatal(text)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
