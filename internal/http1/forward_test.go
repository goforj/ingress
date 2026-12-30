package http1

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/valyala/fasthttp"
)

var payload = bytes.Repeat([]byte("0123456789abcdef"), 65536)

// TestStreamThreshold keeps small responses pooled and starts event delivery before EOF.
func TestStreamThreshold(t *testing.T) {
	for _, tc := range []struct {
		size int
		want bool
	}{{-2, true}, {-1, true}, {0, false}, {65536, false}, {65537, true}} {
		var h fasthttp.ResponseHeader
		h.SetContentLength(tc.size)
		if streamResponse(&h) != tc.want {
			t.Fatalf("unexpected stream decision for %d", tc.size)
		}
	}
}

// readForwardedReply verifies the actual HTTP framing seen by a downstream client.
func readForwardedReply(t *testing.T, response *fasthttp.Response, method string) (*http.Response, []byte) {
	t.Helper()
	var wire bytes.Buffer
	w := bufio.NewWriter(&wire)
	if err := response.Write(w); err != nil {
		t.Fatal(err)
	}
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	res, err := http.ReadResponse(bufio.NewReader(&wire), &http.Request{Method: method})
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res, data
}

// TestForwardStream checks both framing modes and route cleanup after failed writes.
func TestForwardStream(t *testing.T) {
	for _, chunked := range []bool{false, true} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if chunked {
				w.(http.Flusher).Flush()
			} else {
				w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			}
			w.Write(payload)
		}))
		t.Cleanup(server.Close)
		client := NewClient(server.Listener.Addr().String())
		t.Cleanup(client.CloseIdleConnections)
		for _, fail := range []bool{true, false} {
			var ctx fasthttp.RequestCtx
			ctx.Init(new(fasthttp.Request), nil, nil)
			ctx.Request.SetRequestURI("/")
			ctx.Request.Header.SetHost("example.com")
			releases := 0
			if !Forward(&ctx, client, "example.com", func() { releases++ }) || releases != 0 {
				t.Fatalf("stream released early, status %d", ctx.Response.StatusCode())
			}
			if fail {
				reader, writer := io.Pipe()
				reader.Close()
				if err := ctx.Response.Write(bufio.NewWriter(writer)); !errors.Is(err, io.ErrClosedPipe) {
					t.Fatalf("failed write: %v", err)
				}
				writer.Close()
			} else {
				res, data := readForwardedReply(t, &ctx.Response, "GET")
				if (len(res.TransferEncoding) > 0) != chunked || !bytes.Equal(data, payload) {
					t.Fatalf("chunked=%t: received %d bytes, transfer encoding %v", chunked, len(data), res.TransferEncoding)
				}
			}
			ctx.Response.Reset()
			ctx.Response.Reset()
			if releases != 1 {
				t.Fatalf("chunked=%t failed=%t: released %d times", chunked, fail, releases)
			}
		}
	}
}

// TestStreamCopyFailure stops reading the upstream body when a downstream write fails.
func TestStreamCopyFailure(t *testing.T) {
	src := bytes.NewReader(payload)
	stream := &responseStream{Reader: io.LimitReader(src, int64(len(payload)))}
	if !stream.SupportsBodyWriteTo() {
		t.Fatal("chunked downloads must use the pooled writer")
	}
	r, w := io.Pipe()
	r.Close()
	defer w.Close()
	if n, err := stream.WriteTo(w); err != io.ErrClosedPipe || n != 0 || src.Len() == 0 {
		t.Fatalf("unexpected failed copy: %d bytes, %v, %d unread", n, err, src.Len())
	}
}

// TestForwardResponseReuse checks metadata and body ownership when a connection serves multiple requests.
func TestForwardResponseReuse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Reply", "current")
		w.Header().Set("Content-Length", "5")
		io.WriteString(w, "hello")
	}))
	defer server.Close()
	client := NewClient(server.Listener.Addr().String())
	defer client.CloseIdleConnections()
	var ctx fasthttp.RequestCtx
	ctx.Init(new(fasthttp.Request), nil, nil)
	for _, method := range []string{"GET", "HEAD", "GET"} {
		ctx.Request.Reset()
		ctx.Request.Header.SetMethod(method)
		ctx.Request.Header.SetHost("example.com")
		ctx.Request.SetRequestURI("/")
		if Forward(&ctx, client, "example.com", func() { t.Error("buffered reply took ownership of release") }) {
			t.Fatal("unexpected stream")
		}
		res, body := readForwardedReply(t, &ctx.Response, method)
		want := "hello"
		if method == "HEAD" {
			want = ""
		}
		if string(body) != want || res.ContentLength != 5 || res.Header.Get("X-Reply") != "current" {
			t.Fatalf("%s: %v %s", method, res.Header, body)
		}
		ctx.Response.Reset()
	}
}

// TestPeerHeaders preserves IPv4 and IPv6 formatting while replacing untrusted values.
func TestPeerHeaders(t *testing.T) {
	var ctx fasthttp.RequestCtx
	for _, ip := range []net.IP{net.IP{192, 0, 2, 1}, net.ParseIP("::ffff:192.0.2.2"), net.ParseIP("2001:db8::1"), net.ParseIP("ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff"), nil} {
		ctx.SetRemoteAddr(&net.TCPAddr{IP: ip})
		ctx.Request.Header.Set("X-Real-IP", "untrusted")
		ctx.Request.Header.Set("X-Forwarded-For", "untrusted")
		setPeerHeaders(&ctx)
		for _, key := range []string{"X-Real-IP", "X-Forwarded-For"} {
			if got := string(ctx.Request.Header.Peek(key)); got != ip.String() {
				t.Fatalf("%s = %q, want %q", key, got, ip)
			}
		}
	}
}

// BenchmarkPeerHeaders counts allocations after the request header storage has warmed up.
func BenchmarkPeerHeaders(b *testing.B) {
	var ctx fasthttp.RequestCtx
	ctx.SetRemoteAddr(&net.TCPAddr{IP: net.ParseIP("192.0.2.1")})
	setPeerHeaders(&ctx)
	b.ReportAllocs()
	for b.Loop() {
		setPeerHeaders(&ctx)
	}
}

type countedWrites struct {
	net.Conn
	calls int
	wire  bytes.Buffer
}

// Write counts calls at the boundary between the pooled writer and the upstream socket.
func (w *countedWrites) Write(p []byte) (int, error) {
	w.calls++
	return w.wire.Write(p)
}

// TestUpstreamWrites checks that a page-sized POST fits with its headers and larger bodies still flush.
func TestUpstreamWrites(t *testing.T) {
	client := NewClient("web:3000")
	for _, size := range []int{4096, 16384} {
		var req fasthttp.Request
		req.Header.SetMethod("POST")
		req.SetRequestURI("http://web:3000/submit")
		req.Header.Set("X-Forwarded-Host", "example.com")
		req.SetBody(payload[:size])
		var conn countedWrites
		writer := client.AcquireWriter(&conn)
		if err := req.Write(writer); err != nil {
			t.Fatal(err)
		}
		if err := writer.Flush(); err != nil {
			t.Fatal(err)
		}
		client.ReleaseWriter(writer)
		_, body, ok := bytes.Cut(conn.wire.Bytes(), []byte("\r\n\r\n"))
		if !ok || !bytes.Equal(body, payload[:size]) {
			t.Fatalf("%d byte request body changed", size)
		}
		if size == 4096 && conn.calls != 1 {
			t.Errorf("4 KiB POST took %d writes, want one", conn.calls)
		}
	}
}

// BenchmarkStripConnectionHeaders measures both directions on a persistent connection.
func BenchmarkStripConnectionHeaders(b *testing.B) {
	var req fasthttp.RequestHeader
	req.SetHost("example.com")
	req.SetUserAgent("client")
	req.Set("Accept", "application/json")
	var resp fasthttp.ResponseHeader
	resp.SetContentType("application/json")
	resp.SetContentLength(1024)
	resp.Set("Date", "Thu, 24 Dec 2026 00:00:00 GMT")
	measure := func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			stripConnectionHeaders(&req)
			stripConnectionHeaders(&resp)
		}
	}
	b.Run("minimal", measure)
	for _, key := range []string{"Accept-Encoding", "Accept-Language", "Cache-Control", "If-None-Match", "Referer", "X-Request-Id", "X-Trace-Id", "Authorization"} {
		req.Set(key, "value")
	}
	for _, key := range []string{"Cache-Control", "Content-Language", "Etag", "Expires", "Last-Modified", "Vary", "X-Request-Id", "X-Trace-Id"} {
		resp.Set(key, "value")
	}
	b.Run("additional", measure)
}

// TestStripConnectionHeaders exercises both header types, including fields with empty values.
func TestStripConnectionHeaders(t *testing.T) {
	type fields interface {
		hopHeaders
		Add(string, string)
		SetConnectionClose()
		ConnectionClose() bool
		SetTrailer(string) error
	}
	for _, h := range []fields{new(fasthttp.RequestHeader), new(fasthttp.ResponseHeader)} {
		h.Add("X-End", "keep")
		stripConnectionHeaders(h)
		if values := h.PeekAll("X-End"); len(values) != 1 || string(values[0]) != "keep" {
			t.Fatalf("%T lost ordinary field", h)
		}
		h.Add("Connection", "X-One, , X-Two, x-THREE")
		h.SetConnectionClose()
		removed := []string{"X-One", "X-Two", "X-Three", "Proxy-Connection", "Keep-Alive", "Proxy-Authenticate", "Proxy-Authorization", "TE", "Upgrade"}
		for _, key := range removed {
			h.Add(key, "")
			h.Add(key, "second")
		}
		stripConnectionHeaders(h)
		for _, key := range append(removed, "Connection") {
			if values := h.PeekAll(key); len(values) > 0 {
				t.Errorf("%T retained %s: %q", h, key, values)
			}
		}
		if h.ConnectionClose() {
			t.Errorf("%T retained close", h)
		}
		if err := h.SetTrailer("X-Checksum"); err != nil {
			t.Fatal(err)
		}
		h.Add("Keep-Alive", "timeout=5")
		stripConnectionHeaders(h)
		if len(h.PeekAll("Keep-Alive")) != 0 || len(h.PeekTrailerKeys()) != 1 || string(h.PeekTrailerKeys()[0]) != "X-Checksum" {
			t.Errorf("%T trailer handling", h)
		}
		if v := h.PeekAll("X-End"); len(v) != 1 || string(v[0]) != "keep" {
			t.Errorf("%T changed end-to-end header", h)
		}
	}
}

// TestIndependentHopHeaders catches a missed key even when no Connection field is present.
func TestIndependentHopHeaders(t *testing.T) {
	for _, name := range []string{"Proxy-Connection", "Keep-Alive", "Proxy-Authenticate", "Proxy-Authorization", "TE", "Upgrade"} {
		var h fasthttp.ResponseHeader
		h.Add(name, "")
		h.Add(name, "value")
		stripConnectionHeaders(&h)
		if len(h.PeekAll(name)) != 0 {
			t.Errorf("retained %s", name)
		}
	}
}

// TestWireConnectionHeaders checks separately parsed Connection lines and untouched cookie fields.
func TestWireConnectionHeaders(t *testing.T) {
	const raw = "GET / HTTP/1.1\r\nHost: example.com\r\nConnection: X-One\r\nConnection: x-two\r\nX-One: a\r\nX-Two: b\r\n\r\n"
	var h fasthttp.RequestHeader
	if err := h.Read(bufio.NewReader(bytes.NewBufferString(raw))); err != nil {
		t.Fatal(err)
	}
	stripConnectionHeaders(&h)
	if len(h.PeekAll("X-One")) != 0 || len(h.PeekAll("X-Two")) != 0 {
		t.Fatal("retained connection field")
	}
	const cookies = "GET / HTTP/1.1\r\nHost: example.com\r\nCookie: a=b\r\nCookie: c=d\r\n\r\n"
	if err := h.Read(bufio.NewReader(bytes.NewBufferString(cookies))); err != nil {
		t.Fatal(err)
	}
	stripConnectionHeaders(&h)
	if values := h.PeekAll("Cookie"); len(values) != 2 || string(values[0]) != "a=b" || string(values[1]) != "c=d" {
		t.Fatalf("changed cookies %q", values)
	}
}

// TestForwardShortBody discards partial upstream headers and bytes before sending a gateway error.
func TestForwardShortBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "10")
		w.Header().Set("X-Partial", "discard")
		io.WriteString(w, "oops")
	}))
	defer server.Close()
	client := NewClient(server.Listener.Addr().String())
	defer client.CloseIdleConnections()
	var ctx fasthttp.RequestCtx
	ctx.Init(new(fasthttp.Request), nil, nil)
	ctx.Request.Header.SetHost("example.com")
	ctx.Request.SetRequestURI("/")
	if Forward(&ctx, client, "example.com", nil) {
		t.Fatal("short body started a stream")
	}
	if ctx.Response.StatusCode() != 502 || len(ctx.Response.Header.Peek("X-Partial")) != 0 || string(ctx.Response.Body()) != "backend unavailable" {
		t.Fatalf("unexpected gateway response %s", ctx.Response.String())
	}
}

type bufferedReply struct {
	data  []byte
	first *byte
}

// RoundTrip supplies a buffered origin reply without including socket latency in the measurement.
func (reply *bufferedReply) RoundTrip(_ *fasthttp.HostClient, _ *fasthttp.Request, resp *fasthttp.Response) (bool, error) {
	resp.Header.SetContentType("application/octet-stream")
	resp.SetBody(reply.data)
	reply.first = &resp.Body()[0]
	return false, nil
}

// TestForwardBufferOwnership verifies that the downstream response owns the original backing array.
func TestForwardBufferOwnership(t *testing.T) {
	client := NewClient("example.com")
	reply := &bufferedReply{data: payload[:65536]}
	client.Transport = reply
	var ctx fasthttp.RequestCtx
	ctx.Init(new(fasthttp.Request), nil, nil)
	ctx.Request.Header.SetHost("example.com")
	ctx.Request.SetRequestURI("/")
	if Forward(&ctx, client, "example.com", nil) {
		t.Fatal("unexpected stream")
	}
	defer ctx.Response.Reset()
	body := ctx.Response.Body()
	if !bytes.Equal(body, reply.data) || &body[0] != reply.first {
		t.Fatal("expected the original buffered body")
	}
}

// BenchmarkBufferedForward measures how forwarding cost scales up to the streaming threshold.
func BenchmarkBufferedForward(b *testing.B) {
	for _, size := range []int{1024, 65536} {
		b.Run(strconv.Itoa(size), func(b *testing.B) {
			client := NewClient("example.com")
			client.Transport = &bufferedReply{data: payload[:size]}
			var ctx fasthttp.RequestCtx
			ctx.Init(new(fasthttp.Request), nil, nil)
			b.ReportAllocs()
			b.SetBytes(int64(size))
			for b.Loop() {
				ctx.Response.Reset()
				ctx.Request.Reset()
				ctx.Request.Header.SetHost("example.com")
				ctx.Request.SetRequestURI("/")
				if Forward(&ctx, client, "example.com", nil) {
					b.Fatal("unexpected stream")
				}
			}
			if !bytes.Equal(ctx.Response.Body(), payload[:size]) {
				b.Fatal("response content changed")
			}
		})
	}
}

// TestUpstreamCapacity leaves listener capacity for peers when one route saturates.
func TestUpstreamCapacity(t *testing.T) {
	server, client := Server(nil), NewClient("origin:80")
	if server.Concurrency != 8192 || client.MaxConns != 2048 {
		t.Fatalf("HTTP/1.1 listener limit %d, upstream limit %d", server.Concurrency, client.MaxConns)
	}
	if client.ConnsCount() != 0 || client.MaxIdemponentCallAttempts != 1 {
		t.Fatal("upstream capacity must be allocated on demand without replaying requests")
	}
}

// TestUpstreamBurst checks that a short burst waits for reuse without opening more origin sockets.
func TestUpstreamBurst(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok") }))
	defer server.Close()
	client := NewClient(server.Listener.Addr().String())
	client.MaxConns = 1
	defer client.CloseIdleConnections()
	held, err := client.AcquireConn(0, false)
	if err != nil {
		t.Fatal(err)
	}
	var req fasthttp.Request
	var resp fasthttp.Response
	req.SetRequestURI(server.URL)
	done := make(chan error, 1)
	go func() { done <- client.Do(&req, &resp) }()
	select {
	case err := <-done:
		client.ReleaseConn(held)
		t.Fatalf("request did not wait for the busy connection: %v", err)
	case <-time.After(10 * time.Millisecond):
		client.ReleaseConn(held)
	}
	if err := <-done; err != nil || string(resp.Body()) != "ok" {
		t.Fatalf("waiting request: %v, %q", err, resp.Body())
	}
	if client.ConnsCount() != 1 {
		t.Fatal("exceeded the upstream limit")
	}
}

// TestUpstreamSaturation verifies that a stalled origin cannot hold queued requests indefinitely.
func TestUpstreamSaturation(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()
	client := NewClient(server.Listener.Addr().String())
	client.MaxConns = 1
	held, err := client.AcquireConn(0, false)
	if err != nil {
		t.Fatal(err)
	}
	defer client.CloseConn(held)
	if client.MaxConnWaitTimeout <= 0 || client.MaxConnWaitTimeout > time.Second {
		t.Fatalf("invalid wait %s", client.MaxConnWaitTimeout)
	}
	if _, err := client.AcquireConn(0, false); !errors.Is(err, fasthttp.ErrNoFreeConns) {
		t.Fatalf("saturated pool: %v", err)
	}
}

// TestOriginIdleDeadline exercises a stalled read and a fresh budget for the next chunk.
func TestOriginIdleDeadline(t *testing.T) {
	client, server := net.Pipe()
	defer server.Close()
	c := &originConn{Conn: client, idle: 10 * time.Millisecond}
	defer c.Close()
	var buf [1]byte
	var timeout net.Error
	if _, err := c.Read(buf[:]); !errors.As(err, &timeout) || !timeout.Timeout() {
		t.Fatalf("stalled origin: %v", err)
	}
	c.idle = time.Second
	go server.Write([]byte("x"))
	if n, err := c.Read(buf[:]); n != 1 || buf[0] != 'x' || err != nil {
		t.Fatalf("read after idle deadline: %d, %v", n, err)
	}
	c.Close()
	if _, err := c.Read(buf[:]); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("closed connection: %v", err)
	}
}
