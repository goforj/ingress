//go:build !pooled

package main

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// capacityVariant identifies the forwarding implementation in saved diagnostics.
const capacityVariant = "native"

// capacityProxy exercises native route lookup and forwarding with a trusted local certificate.
func capacityProxy(t *testing.T, origin string) (string, *tls.Config) {
	t.Helper()
	e := new(edge)
	if err := e.publish([]route{{Project: "app", Domain: "example.com", Upstream: "origin:7000"}}); err != nil {
		t.Fatal(err)
	}
	p := e.current.Load().hosts["example.com"]
	p.Transport.(*http.Transport).DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, network, origin)
	}
	t.Cleanup(p.closeIdle)
	s := httptest.NewUnstartedServer(e)
	s.Config.ReadHeaderTimeout = 10 * time.Second
	s.Config.IdleTimeout = time.Minute
	s.StartTLS()
	t.Cleanup(s.Close)
	cfg := s.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	cfg.ServerName = "example.com"
	return s.Listener.Addr().String(), cfg
}
