package main

import (
	"bufio"
	"bytes"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/valyala/fasthttp"
)

// TestFixtureIntegrity prevents an incomplete or corrupted upload from counting as a success.
func TestFixtureIntegrity(t *testing.T) {
	for _, tc := range []struct {
		path   string
		data   []byte
		status int
	}{
		{"/submit", payload[:4096], 201},
		{"/submit", payload[:4095], 400},
		{"/submit", payload[:4097], 400},
		{"/submit", make([]byte, 4096), 400},
		{"/upload", payload, 201},
		{"/upload", payload[:len(payload)-1], 400},
	} {
		w := httptest.NewRecorder()
		fixture(w, httptest.NewRequest("PUT", tc.path, bytes.NewReader(tc.data)))
		if w.Code != tc.status {
			t.Fatalf("%s with %d bytes: got %d, want %d", tc.path, len(tc.data), w.Code, tc.status)
		}
	}
}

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

// TestDriverThroughProxy exercises the same request and response streams used during a lab run.
func TestDriverThroughProxy(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(fixture))
	defer backend.Close()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := proxyServer(forwarder(backend.Listener.Addr().String()))
	done := make(chan error, 1)
	go func() { done <- srv.Serve(l) }()
	defer func() { l.Close(); <-done }()
	conn, err := net.Dial("tcp4", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	c := client{conn: conn, reader: bufio.NewReader(conn), buf: make([]byte, 16384)}
	for _, mode := range []string{"api", "upload", "download", "events", "http"} {
		for _, req := range operations(mode) {
			if _, err := c.exchange(req, mode); err != nil {
				t.Fatalf("%s: %v", mode, err)
			}
		}
	}
}

// TestDriverRejectsBadReplies covers invalid framing, status, truncation and wrong bytes.
func TestDriverRejectsBadReplies(t *testing.T) {
	for _, reply := range []string{
		"not HTTP",
		"HTTP/1.1 404 Not Found\r\nContent-Length: 0\r\n\r\n",
		"HTTP/1.1 200 OK\r\nContent-Length: 3\r\n\r\n0",
		"HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\nzz",
		"HTTP/1.1 200 OK\r\nContent-Length: 3\r\n\r\n012",
	} {
		left, right := net.Pipe()
		go func() {
			defer right.Close()
			io.ReadFull(right, make([]byte, len(get.header)))
			io.WriteString(right, reply)
		}()
		c := client{conn: left, reader: bufio.NewReader(left), buf: make([]byte, 2048)}
		req := get
		req.want = payload[:2]
		_, err := c.exchange(req, "http")
		left.Close()
		if err == nil {
			t.Fatal("counted an invalid response")
		}
	}
}

// TestLatencyBuckets checks nearest-rank rounding and the overflow bucket.
func TestLatencyBuckets(t *testing.T) {
	var h histogram
	for range 99 {
		h.record(10 * time.Microsecond)
	}
	h.record(time.Second)
	if h.percentile(100, 99) != 10 || h.percentile(100, 100) != 500000 {
		t.Fatal("unexpected percentiles")
	}
}

// TestStreamCopy verifies that large chunks survive framing and failed writes stop upstream reads.
func TestStreamCopy(t *testing.T) {
	for _, size := range []int{-1, len(payload)} {
		resp := fasthttp.AcquireResponse()
		resp.SetBodyStream(bytes.NewReader(payload), size)
		var out fasthttp.Response
		stream := &responseStream{resp.BodyStream(), resp}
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
