// Package http1 forwards HTTP/1.1 traffic through route-specific connection pools.
package http1

import (
	"io"
	"net"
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

// originLimit bounds one pool without letting a slow app occupy the entire host.
const originLimit = 2048

// listenerLimit leaves room for other apps and idle keep-alive connections.
// The server allocates workers on demand, including on small Docker hosts.
const listenerLimit = 4 * originLimit

// headerBuffer leaves room for application cookies and several Set-Cookie fields.
const headerBuffer = 16 << 10

// originConn limits time waiting for the next upstream bytes, not the lifetime of an event stream.
type originConn struct {
	net.Conn
	idle time.Duration
}

// Read refreshes the deadline on progress so a silent backend cannot pin a retired route forever.
func (c *originConn) Read(p []byte) (int, error) {
	if err := c.SetReadDeadline(time.Now().Add(c.idle)); err != nil {
		return 0, err
	}
	return c.Conn.Read(p)
}

// dialOrigin uses Docker DNS for both IPv4 and IPv6 networks.
func dialOrigin(addr string) (net.Conn, error) {
	c, err := fasthttp.DialDualStack(addr)
	if err != nil {
		return nil, err
	}
	return &originConn{Conn: c, idle: 5 * time.Minute}, nil
}

// NewClient owns a single upstream connection pool for one route.
func NewClient(addr string) *fasthttp.HostClient {
	return &fasthttp.HostClient{
		Addr: addr, Dial: dialOrigin,
		// Leave room for forwarding headers alongside a 4 KiB body in one upstream write.
		WriteBufferSize:           8 << 10,
		ReadBufferSize:            headerBuffer,
		MaxConns:                  originLimit,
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
	if ctx.IsConnect() {
		ctx.Error("unsupported method", 405)
		return false
	}
	req := &ctx.Request
	if len(req.Header.Peek("Upgrade")) > 0 {
		ctx.Error("unsupported protocol upgrade", 501)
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
	body := resp.BodyStream()
	if len(resp.Header.PeekTrailerKeys()) != 0 {
		body = &trailerReader{body, &resp.Header, &ctx.Response.Header}
	}
	ctx.Response.SetBodyStream(&responseStream{body, resp, release}, resp.Header.ContentLength())
	ctx.Response.ImmediateHeaderFlush = true
	return true
}

// BufferedResponseLimit caps the response held in memory before the client can read it.
const BufferedResponseLimit = 64 << 10

// streamResponse prevents a large download from retaining a full response per connection.
func streamResponse(h *fasthttp.ResponseHeader) bool {
	return h.ContentLength() < 0 || h.ContentLength() > BufferedResponseLimit
}

// Server keeps streaming behavior consistent between Ingress and the lab.
func Server(handler fasthttp.RequestHandler) *fasthttp.Server {
	return &fasthttp.Server{
		Handler: handler,
		// Parsing a multipart form would rewrite boundaries and field order on the way to the app.
		DisablePreParseMultipartForm: true,
		ReadBufferSize:               headerBuffer,
		StreamRequestBody:            true,
		MaxRequestBodySize:           65536,
		Concurrency:                  listenerLimit,
		NoDefaultServerHeader:        true,
		IdleTimeout:                  time.Minute,
	}
}

// trailerReader copies declared trailer values only after the origin has finished the stream.
type trailerReader struct {
	io.Reader
	from, to *fasthttp.ResponseHeader
}

// Read publishes trailers before the downstream writer terminates its final chunk.
func (r *trailerReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if err == io.EOF {
		for _, key := range r.to.PeekTrailerKeys() {
			for _, value := range r.from.PeekAllTrailer(string(key)) {
				r.to.AddBytesKV(key, value)
			}
		}
	}
	return n, err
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
