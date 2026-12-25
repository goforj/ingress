package pooled

import (
	"bufio"
	"bytes"
	"io"
	"net"
	"net/http"
	"testing"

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

// TestStreamCopy verifies that large chunks survive framing and failed writes stop upstream reads.
func TestStreamCopy(t *testing.T) {
	for _, size := range []int{-1, len(payload)} {
		resp := fasthttp.AcquireResponse()
		resp.SetBodyStream(bytes.NewReader(payload), size)
		var out fasthttp.Response
		stream := &responseStream{resp.BodyStream(), resp, nil}
		if !stream.SupportsBodyWriteTo() {
			t.Fatal("stream must opt into chunked WriteTo")
		}
		out.SetBodyStream(stream, size)
		var wire bytes.Buffer
		w := bufio.NewWriter(&wire)
		if err := out.Write(w); err != nil {
			t.Fatal(err)
		}
		if err := w.Flush(); err != nil {
			t.Fatal(err)
		}
		res, err := http.ReadResponse(bufio.NewReader(&wire), nil)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil || !bytes.Equal(data, payload) {
			t.Fatalf("size %d received %d bytes, error %v", size, len(data), err)
		}
	}
	src := bytes.NewReader(payload)
	stream := &responseStream{Reader: io.LimitReader(src, int64(len(payload)))}
	r, w := io.Pipe()
	r.Close()
	defer w.Close()
	if n, err := stream.WriteTo(w); err != io.ErrClosedPipe || n != 0 || src.Len() == 0 {
		t.Fatalf("unexpected failed copy: %d bytes, %v, %d unread", n, err, src.Len())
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
