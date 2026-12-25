//go:build pooled

package main

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"slices"
	"time"

	"github.com/goforj/ingress/pooled"
	"github.com/valyala/fasthttp"
	"github.com/valyala/fasthttp/fasthttpadaptor"
	"golang.org/x/net/http2"
)

type routePool struct {
	client  *fasthttp.HostClient
	release func()
}

// newRoutePool leaves long-lived responses free of the benchmark's four-second timeout.
func newRoutePool(addr string, release func()) routePool {
	c := pooled.NewClient(addr)
	c.WriteTimeout = 5 * time.Minute
	return routePool{client: c, release: release}
}

// closeIdle discards sockets for a retired deployment.
func (p routePool) closeIdle() { p.client.CloseIdleConnections() }

// pooledHandler resolves every request again when a persistent connection spans a reload.
func (e *edge) pooledHandler() fasthttp.RequestHandler {
	fallback := fasthttpadaptor.NewFastHTTPHandler(e)
	return func(ctx *fasthttp.RequestCtx) {
		tc, ok := ctx.Conn().(*tls.Conn)
		if !ok {
			ctx.SetStatusCode(http.StatusMisdirectedRequest)
			return
		}
		// Reuse the TLS name when Host already has its canonical spelling.
		host := hostName(tc.ConnectionState().ServerName)
		raw := ctx.Request.Header.Host()
		if string(raw) != host && hostName(string(raw)) != host {
			ctx.SetStatusCode(http.StatusMisdirectedRequest)
			return
		}
		if len(ctx.Request.Header.Peek("Upgrade")) > 0 {
			fallback(ctx)
			return
		}
		p := e.acquire(host)
		if p == nil {
			ctx.Error("404 page not found", http.StatusNotFound)
			return
		}
		if !pooled.Forward(ctx, p.pool.client, host, p.pool.release) {
			p.pool.release()
		}
	}
}

// startPooled shares certificate selection and HTTP/2 handling with the standard server.
func (e *edge) startPooled(s *http.Server) (*fasthttp.Server, error) {
	h2 := new(http2.Server)
	if err := http2.ConfigureServer(s, h2); err != nil {
		return nil, err
	}
	f := pooled.Server(e.pooledHandler())
	f.TLSConfig = s.TLSConfig.Clone()
	f.ReadTimeout = s.ReadHeaderTimeout
	f.HeaderReceived = func(*fasthttp.RequestHeader) fasthttp.RequestConfig {
		return fasthttp.RequestConfig{ReadTimeout: 5 * time.Minute}
	}
	protocols := slices.Clone(f.TLSConfig.NextProtos)
	f.NextProto("h2", func(c net.Conn) error {
		h2.ServeConn(c, &http2.ServeConnOpts{BaseConfig: s, Handler: s.Handler})
		return nil
	})
	f.TLSConfig.NextProtos = protocols
	return f, nil
}

// tlsService drains multiplexed connections and the HTTP/1.1 listener on the same deadline.
func (e *edge) tlsService(s *http.Server) (func() error, func(context.Context) error, error) {
	f, err := e.startPooled(s)
	if err != nil {
		return nil, nil, err
	}
	start := func() error {
		l, err := net.Listen("tcp", s.Addr)
		if err != nil {
			return err
		}
		return f.Serve(tls.NewListener(l, f.TLSConfig))
	}
	stop := func(ctx context.Context) error {
		return errors.Join(s.Shutdown(ctx), f.ShutdownWithContext(ctx))
	}
	return start, stop, nil
}
