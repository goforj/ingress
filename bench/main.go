// Package main compares a pooled HTTP/1.1 implementation on the private lab network.
package main

import (
	"io"
	"log"
	"os"
	"sync"
	"time"

	"github.com/valyala/fasthttp"
)

// forwarder restricts the experiment to the private fixture and one preconfigured upstream.
func forwarder(addr string) fasthttp.RequestHandler {
	upstream := &fasthttp.HostClient{
		Addr:                      addr,
		MaxConns:                  1024,
		MaxIdleConnDuration:       time.Minute,
		MaxIdemponentCallAttempts: 1,
		NoDefaultUserAgentHeader:  true,
		ReadTimeout:               4 * time.Second,
		WriteTimeout:              4 * time.Second,
	}
	return func(ctx *fasthttp.RequestCtx) {
		if !ctx.IsGet() && !ctx.IsPost() && !ctx.IsPut() {
			ctx.Error("unsupported method", 405)
			return
		}
		req := &ctx.Request
		req.Header.Set("X-Forwarded-Host", string(req.Host()))
		req.Header.Set("X-Forwarded-For", ctx.RemoteIP().String())
		scheme := "http"
		if ctx.IsTLS() {
			scheme = "https"
		}
		req.Header.Set("X-Forwarded-Proto", scheme)
		req.URI().SetScheme("http")
		req.SetHost(addr)
		req.Header.Del("Connection")
		// Keep small replies pooled. Unknown lengths include event streams that must flush before EOF.
		resp := fasthttp.AcquireResponse()
		resp.StreamBody = true
		resp.StreamBodyIf = streamResponse
		if err := upstream.Do(req, resp); err != nil {
			fasthttp.ReleaseResponse(resp)
			ctx.Error("backend unavailable", 502)
			return
		}
		resp.Header.Del("Connection")
		if !resp.IsBodyStream() {
			resp.CopyTo(&ctx.Response)
			fasthttp.ReleaseResponse(resp)
			return
		}
		resp.Header.CopyTo(&ctx.Response.Header)
		ctx.Response.SetBodyStream(&responseStream{resp.BodyStream(), resp}, resp.Header.ContentLength())
		ctx.Response.ImmediateHeaderFlush = true
	}
}

// streamResponse prevents a large download from retaining a full response per connection.
func streamResponse(h *fasthttp.ResponseHeader) bool {
	return h.ContentLength() < 0 || h.ContentLength() > 65536
}

// proxyServer shares streaming settings between the lab and local correctness tests.
func proxyServer(handler fasthttp.RequestHandler) *fasthttp.Server {
	return &fasthttp.Server{
		Handler:               handler,
		StreamRequestBody:     true,
		MaxRequestBodySize:    65536,
		Concurrency:           2048,
		NoDefaultServerHeader: true,
		IdleTimeout:           time.Minute,
	}
}

// serveProxy isolates the experimental server from the shipping ingress binary.
func serveProxy() {
	handler := forwarder("backend:7000")
	go func() { log.Fatal(proxyServer(handler).ListenAndServe(":8080")) }()
	log.Fatal(proxyServer(handler).ListenAndServeTLS(":8443", "/cert/cert.pem", "/cert/key.pem"))
}

// main only accepts roles on the private benchmark network.
func main() {
	if len(os.Args) < 2 {
		log.Fatal("missing benchmark role")
	}
	switch os.Args[1] {
	case "backend":
		serveBackend()
	case "proxy":
		go serveTransport()
		serveProxy()
	case "client":
		runClient()
	default:
		log.Fatal("expected backend, proxy or client")
	}
}

// responseStream owns the upstream response until the downstream writer finishes.
type responseStream struct {
	io.Reader
	response *fasthttp.Response
}

// Close releases the upstream connection even when the downstream client disconnects.
func (s *responseStream) Close() error {
	fasthttp.ReleaseResponse(s.response)
	return nil
}

// SupportsBodyWriteTo allows the chunk encoder to use the same reader with a larger buffer.
func (s *responseStream) SupportsBodyWriteTo() bool { return true }

var streamBuffers = sync.Pool{New: func() any { return new([32768]byte) }}

// WriteTo forwards each available read immediately so small events never wait for a full buffer.
func (s *responseStream) WriteTo(w io.Writer) (int64, error) {
	buf := streamBuffers.Get().(*[32768]byte)
	defer streamBuffers.Put(buf)
	return io.CopyBuffer(w, s.Reader, buf[:])
}
