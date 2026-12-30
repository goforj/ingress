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

	"github.com/goforj/ingress/internal/http1"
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

// TestDriverThroughProxy exercises the same request and response streams used during a lab run.
func TestDriverThroughProxy(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(fixture))
	defer backend.Close()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := http1.Server(forwarder(backend.Listener.Addr().String()))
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

// TestDriverConnectionLifetime distinguishes a requested reconnect from a failed exchange.
func TestDriverConnectionLifetime(t *testing.T) {
	for _, tc := range []struct {
		name, mode, reply string
		reuse, valid      bool
	}{
		{"keep alive", "api", "HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\n01", true, true},
		{"close", "api", "HTTP/1.1 200 OK\r\nConnection: close\r\nContent-Length: 2\r\n\r\n01", false, true},
		{"close delimited", "api", "HTTP/1.0 200 OK\r\n\r\n01", false, true},
		{"redirect", "redirect", "HTTP/1.1 308 Redirect\r\nConnection: close\r\nLocation: https://fixture.test/\r\nContent-Length: 0\r\n\r\n", false, true},
		{"truncated", "api", "HTTP/1.1 200 OK\r\nConnection: close\r\nContent-Length: 2\r\n\r\n0", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			left, right := net.Pipe()
			defer left.Close()
			go func() {
				defer right.Close()
				io.ReadFull(right, make([]byte, len(get.header)))
				io.WriteString(right, tc.reply)
			}()
			c := client{conn: left, reader: bufio.NewReader(left), buf: make([]byte, 2048)}
			req := get
			req.want = payload[:2]
			_, err := c.exchange(req, tc.mode)
			if (err == nil) != tc.valid || (c.conn != nil) != tc.reuse {
				t.Fatalf("reuse=%t, error=%v", c.conn != nil, err)
			}
		})
	}
}

// TestDriverResume keeps reconnects outside completed requests and preserves idle trials.
func TestDriverResume(t *testing.T) {
	var c client
	calls := 0
	dial := func(c *client) error {
		calls++
		left, right := net.Pipe()
		t.Cleanup(func() { right.Close() })
		c.conn = left
		return nil
	}
	defer c.disconnect()
	if err := c.resume(true, dial); err == nil || calls != 0 {
		t.Fatal("reconnected an idle client")
	}
	for _, hold := range []bool{false, false, true} {
		if err := c.resume(hold, dial); err != nil || calls != 1 {
			t.Fatalf("hold=%v: dialed %d times, err=%v", hold, calls, err)
		}
	}
	c.disconnect()
	if err := c.resume(false, func(*client) error { return io.EOF }); err != io.EOF {
		t.Fatalf("lost dial failure: %v", err)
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

// TestPermanentRedirect checks each proxy's exact permanent GET response and destination.
func TestPermanentRedirect(t *testing.T) {
	for _, tc := range []struct {
		mode, code, target string
		valid              bool
	}{
		{"redirect", "308", "https://fixture.test/", true},
		{"redirect301", "301", "https://fixture.test/", true},
		{"redirect", "301", "https://fixture.test/", false},
		{"redirect301", "308", "https://fixture.test/", false},
		{"redirect301", "301", "https://wrong.test/", false},
	} {
		left, right := net.Pipe()
		go func() {
			defer right.Close()
			io.ReadFull(right, make([]byte, len(get.header)))
			io.WriteString(right, "HTTP/1.1 "+tc.code+" Redirect\r\nLocation: "+tc.target+"\r\nContent-Length: 0\r\n\r\n")
		}()
		c := client{conn: left, reader: bufio.NewReader(left)}
		_, err := c.exchange(get, tc.mode)
		left.Close()
		if (err == nil) != tc.valid {
			t.Fatalf("%+v: %v", tc, err)
		}
	}
}
