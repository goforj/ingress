package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// BenchmarkNativeHTTPS profiles the real forwarding path with persistent TLS clients.
func BenchmarkNativeHTTPS(b *testing.B) {
	body := strings.Repeat("a", 1024)
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, body) }))
	defer backend.Close()
	e := new(edge)
	if err := e.publish([]route{{Project: "app", Domain: "example.com", Upstream: "app:3000"}}); err != nil {
		b.Fatal(err)
	}
	e.current.Load().hosts["example.com"].Transport.(*http.Transport).DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, network, backend.Listener.Addr().String())
	}
	srv := httptest.NewTLSServer(e)
	defer srv.Close()
	client := srv.Client()
	client.Transport.(*http.Transport).TLSClientConfig.ServerName = "example.com"
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			req, err := http.NewRequest("GET", srv.URL, nil)
			if err != nil {
				b.Error(err)
				return
			}
			req.Host = "example.com"
			res, err := client.Do(req)
			if err != nil {
				b.Error(err)
				return
			}
			n, err := io.Copy(io.Discard, res.Body)
			res.Body.Close()
			if n != 1024 || err != nil {
				b.Errorf("received %d bytes, %v", n, err)
				return
			}
		}
	})
}
