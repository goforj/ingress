//go:build !pooled

package main

import (
	"context"
	"net/http"
)

type routePool struct{}

// newRoutePool leaves connection management to the standard transport.
func newRoutePool(string, func()) routePool { return routePool{} }

// closeIdle has no additional sockets to retire in the standard image.
func (routePool) closeIdle() {}

// tlsService keeps the standard server as the default for native builds.
func (e *edge) tlsService(s *http.Server) (func() error, func(context.Context) error, error) {
	return func() error { return s.ListenAndServeTLS("", "") }, s.Shutdown, nil
}

// redirectService keeps ACME and redirects on the standard HTTP listener.
func (e *edge) redirectService(s *http.Server) (func() error, func(context.Context) error) {
	return s.ListenAndServe, s.Shutdown
}
