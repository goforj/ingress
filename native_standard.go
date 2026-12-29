//go:build !pooled

package main

import (
	"context"
	"net"
	"net/http"
)

const redirectNetwork = "tcp"

type routePool struct{}

// newRoutePool leaves connection management to the standard transport.
func newRoutePool(string, func()) routePool { return routePool{} }

// closeIdle has no additional sockets to retire in the standard image.
func (routePool) closeIdle() {}

// tlsService keeps the standard server as the default for native builds.
func (e *edge) tlsService(s *http.Server) (func(net.Listener) error, func(context.Context) error, error) {
	return func(l net.Listener) error { return s.ServeTLS(l, "", "") }, s.Shutdown, nil
}

// redirectService keeps ACME and redirects on the standard HTTP listener.
func (e *edge) redirectService(s *http.Server) (func(net.Listener) error, func(context.Context) error) {
	return s.Serve, s.Shutdown
}
