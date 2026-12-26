// Package pooled forwards HTTP/1.1 traffic through route-specific connection pools.
package pooled

import (
	"io"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/valyala/fasthttp"
)

type hopHeaders interface {
	PeekAll(string) [][]byte
	PeekKeys() [][]byte
	PeekTrailerKeys() [][]byte
	Del(string)
}

// hopNames uses the canonical spelling returned by fasthttp, including Te for TE.
var hopNames = []string{"Connection", "Proxy-Connection", "Keep-Alive", "Proxy-Authenticate", "Proxy-Authorization", "Te", "Upgrade"}

// needsStripping avoids repeated normalization and deletion on persistent connections.
// PeekKeys parses cookies and omits trailer values, so leave both to the full cleanup.
func needsStripping(h hopHeaders) bool {
	if len(h.PeekTrailerKeys()) != 0 {
		return true
	}
	if req, ok := h.(*fasthttp.RequestHeader); ok && len(req.PeekAll("Cookie")) != 0 {
		return true
	}
	for _, key := range h.PeekKeys() {
		for _, name := range hopNames {
			if string(key) == name {
				return true
			}
		}
	}
	return false
}

// stripConnectionHeaders removes per-hop metadata before borrowing another connection.
// fasthttp owns the transfer framing for streamed bodies.
func stripConnectionHeaders(h hopHeaders) {
	if !needsStripping(h) {
		return
	}
	for _, v := range h.PeekAll("Connection") {
		for token := range strings.SplitSeq(string(v), ",") {
			if name := strings.TrimSpace(token); name != "" {
				h.Del(name)
			}
		}
	}
	for _, name := range hopNames {
		h.Del(name)
	}
}

// connectionLimit allows one upstream request per admitted HTTP/1.1 connection.
// A lower route cap makes slow requests queue even while the listener has capacity.
const connectionLimit = 2048

// NewClient owns a single upstream connection pool for one route.
func NewClient(addr string) *fasthttp.HostClient {
	return &fasthttp.HostClient{
		Addr: addr,
		// Leave room for forwarding headers alongside a 4 KiB body in one upstream write.
		WriteBufferSize:           8 << 10,
		MaxConns:                  connectionLimit,
		MaxConnWaitTimeout:        250 * time.Millisecond,
		MaxIdleConnDuration:       time.Minute,
		MaxIdemponentCallAttempts: 1,
		NoDefaultUserAgentHeader:  true,
		DisablePathNormalizing:    true,
	}
}

// setPeerHeaders formats the address once into stack space for both copied header values.
func setPeerHeaders(ctx *fasthttp.RequestCtx) {
	ip := ctx.RemoteIP()
	addr, ok := netip.AddrFromSlice(ip)
	var buf [39]byte
	var value []byte
	if ok {
		value = addr.Unmap().AppendTo(buf[:0])
	} else {
		value = []byte(ip.String())
	}
	ctx.Request.Header.SetBytesV("X-Real-IP", value)
	ctx.Request.Header.SetBytesV("X-Forwarded-For", value)
}

// Forward returns true when the stream now owns release. Buffered replies can
// release the route once the proxy has read the entire upstream response.
func Forward(ctx *fasthttp.RequestCtx, upstream *fasthttp.HostClient, host string, release func()) bool {
	switch string(ctx.Method()) {
	case "GET", "POST", "PUT", "HEAD", "PATCH", "DELETE", "OPTIONS":
	default:
		ctx.Error("unsupported method", 405)
		return false
	}
	req := &ctx.Request
	if len(req.Header.Peek("Upgrade")) > 0 {
		ctx.Error("upgrades require native ingress", 501)
		return false
	}
	stripConnectionHeaders(&req.Header)
	req.Header.Del("Forwarded")
	setPeerHeaders(ctx)
	req.Header.Set("X-Forwarded-Host", host)
	scheme, port := "http", "80"
	if ctx.IsTLS() {
		scheme, port = "https", "443"
	}
	req.Header.Set("X-Forwarded-Port", port)
	req.Header.Set("X-Forwarded-Proto", scheme)
	req.URI().SetScheme("http")
	req.SetHost(host)

	// Keep small replies pooled. Unknown lengths include event streams that must flush before EOF.
	resp := fasthttp.AcquireResponse()
	resp.StreamBody = true
	resp.StreamBodyIf = streamResponse
	if err := upstream.Do(req, resp); err != nil {
		fasthttp.ReleaseResponse(resp)
		ctx.Error("backend unavailable", 502)
		return false
	}
	stripConnectionHeaders(&resp.Header)
	if !resp.IsBodyStream() {
		// Exchange backing arrays before returning the upstream response to its pool.
		// CopyTo still preserves HEAD framing and response metadata with an empty body.
		body := resp.SwapBody(nil)
		resp.CopyTo(&ctx.Response)
		spare := ctx.Response.SwapBody(body)
		resp.SwapBody(spare)
		fasthttp.ReleaseResponse(resp)
		return false
	}
	resp.Header.CopyTo(&ctx.Response.Header)
	ctx.Response.SetBodyStream(&responseStream{resp.BodyStream(), resp, release}, resp.Header.ContentLength())
	ctx.Response.ImmediateHeaderFlush = true
	return true
}

// streamResponse prevents a large download from retaining a full response per connection.
func streamResponse(h *fasthttp.ResponseHeader) bool {
	return h.ContentLength() < 0 || h.ContentLength() > 65536
}

// Server keeps streaming behavior consistent between the pooled image and the lab.
func Server(handler fasthttp.RequestHandler) *fasthttp.Server {
	return &fasthttp.Server{
		Handler:               handler,
		StreamRequestBody:     true,
		MaxRequestBodySize:    65536,
		Concurrency:           connectionLimit,
		NoDefaultServerHeader: true,
		IdleTimeout:           time.Minute,
	}
}

// responseStream owns the upstream response until the downstream writer finishes.
type responseStream struct {
	io.Reader
	response *fasthttp.Response
	release  func()
}

// Close releases the upstream connection even when the downstream client disconnects.
func (s *responseStream) Close() error {
	fasthttp.ReleaseResponse(s.response)
	if s.release != nil {
		s.release()
	}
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
