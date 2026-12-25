//go:build pooled

package main

import (
	"crypto/tls"
	"testing"
)

// capacityVariant identifies the forwarding implementation in saved diagnostics.
const capacityVariant = "pooled"

// capacityProxy reuses the real pooled TLS multiplexer and live route fixture.
func capacityProxy(t *testing.T, origin string) (string, *tls.Config) {
	t.Helper()
	e, addr, cfg, _ := pooledTestEdge(t)
	publishFixture(t, e, "origin", origin)
	t.Cleanup(e.current.Load().hosts["example.com"].closeIdle)
	return addr, cfg
}
