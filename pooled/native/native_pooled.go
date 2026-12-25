//go:build pooled

package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/url"
	"runtime"
	"slices"
	"strings"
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
	// Return writers and body buffers to their pools between TLS requests.
	f.ReduceMemoryUsage = true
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

// redirectService keeps the management listener separate from the pooled public listener.
func (e *edge) redirectService(s *http.Server) (func() error, func(context.Context) error) {
	f := e.redirectServer(s)
	start := func() error {
		l, err := net.Listen("tcp4", s.Addr)
		if err != nil {
			return err
		}
		return pooled.ServeRedirects(f, l, e.tryRedirect)
	}
	return start, f.ShutdownWithContext
}

// redirectServer shares the public listener between redirects and certificate challenges.
func (e *edge) redirectServer(s *http.Server) *fasthttp.Server {
	f := pooled.Server(e.redirectHandler(s.Handler))
	f.ReadTimeout = s.ReadHeaderTimeout
	// Return the writer to the pool before yielding to other connections.
	f.ReduceMemoryUsage = true
	// With few peers the scheduling cost outweighs the saved nonblocking read.
	yieldAbove := uint32(2 * runtime.GOMAXPROCS(0))
	f.ConnState = func(_ net.Conn, state fasthttp.ConnState) {
		if state == fasthttp.StateIdle && f.GetCurrentConcurrency() > yieldAbove {
			runtime.Gosched()
		}
	}
	return f
}

// redirectHandler handles ordinary paths without acquiring a backend or parsing a second URL.
// The certificate manager retains ownership of challenges and complex request targets.
func (e *edge) redirectHandler(plain http.Handler) fasthttp.RequestHandler {
	fallback := fasthttpadaptor.NewFastHTTPHandler(plain)
	return func(ctx *fasthttp.RequestCtx) {
		if e.tryRedirect(&ctx.Request.Header, &ctx.Response) {
			return
		}
		if _, err := url.ParseRequestURI(string(ctx.Request.Header.RequestURI())); err != nil {
			ctx.Error("Bad Request", http.StatusBadRequest)
			return
		}
		fallback(ctx)
	}
}

// tryRedirect handles only local redirects that need no certificate or backend I/O.
func (e *edge) tryRedirect(h *fasthttp.RequestHeader, resp *fasthttp.Response) bool {
	target := h.RequestURI()
	path, query, _ := bytes.Cut(target, []byte("?"))
	if !simplePath(path) || !asciiQuery(query) || bytes.HasPrefix(path, []byte("/.well-known/acme-challenge/")) {
		return false
	}
	hosts := e.current.Load().hosts
	host := h.Host()
	if hosts[string(host)] == nil {
		host = []byte(hostName(string(host)))
		if hosts[string(host)] == nil {
			return false
		}
	}
	// SetBytesV copies the location, so the scratch space can also escape the link.
	var buf [512]byte
	location := append(buf[:0], "https://"...)
	location = append(location, host...)
	location = append(location, target...)
	resp.SetStatusCode(http.StatusPermanentRedirect)
	resp.Header.SetBytesV("Location", location)
	if h.IsGet() || h.IsHead() {
		resp.Header.SetContentType("text/html; charset=utf-8")
	}
	if h.IsGet() {
		resp.AppendBodyString(`<a href="`)
		if len(query) == 0 {
			resp.AppendBody(location)
		} else {
			resp.AppendBody(fasthttp.AppendHTMLEscapeBytes(buf[:0], resp.Header.Peek("Location")))
		}
		resp.AppendBodyString("\">Permanent Redirect</a>.\n\n")
	}
	return true
}

// simplePath limits direct HTML output to unreserved URL characters and slashes.
func simplePath(path []byte) bool {
	if len(path) == 0 || path[0] != '/' {
		return false
	}
	for i := 1; i < len(path); i++ {
		c := path[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("/-._~", c) >= 0 {
			continue
		}
		return false
	}
	return true
}

// asciiQuery leaves non-ASCII escaping and malformed targets to the standard redirect handler.
func asciiQuery(query []byte) bool {
	for _, c := range query {
		if c < 0x21 || c > 0x7e {
			return false
		}
	}
	return true
}
