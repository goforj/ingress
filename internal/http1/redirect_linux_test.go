package http1

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/valyala/fasthttp"
)

// redirectFixture exercises the public listener and its shutdown with real sockets.
func redirectFixture(t *testing.T, configure func(*fasthttp.Server), direct func(*fasthttp.RequestHeader, *fasthttp.Response) bool) (string, func()) {
	t.Helper()
	return redirectFixtureAt(t, 0, configure, direct)
}

// redirectFixtureAt exercises both listener paths at a chosen sharing threshold.
func redirectFixtureAt(t *testing.T, shareAbove int32, configure func(*fasthttp.Server), direct func(*fasthttp.RequestHeader, *fasthttp.Response) bool) (string, func()) {
	t.Helper()
	s := Server(func(ctx *fasthttp.RequestCtx) {
		if direct(&ctx.Request.Header, &ctx.Response) {
			return
		}
		var body bytes.Buffer
		if err := ctx.Request.BodyWriteTo(&body); err != nil {
			t.Errorf("read fallback request body: %v", err)
		}
		ctx.SetStatusCode(http.StatusOK)
		ctx.SetBodyString(string(ctx.Method()) + " " + string(ctx.RequestURI()) + " " + body.String())
	})
	s.ReadTimeout = 300 * time.Millisecond
	s.IdleTimeout = 300 * time.Millisecond
	if configure != nil {
		configure(s)
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- serveRedirects(s, l, direct, shareAbove) }()
	stopped := false
	stop := func() {
		if stopped {
			return
		}
		stopped = true
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := s.ShutdownWithContext(ctx); err != nil {
			t.Error(err)
		}
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-ctx.Done():
			t.Error("listener did not stop")
		}
	}
	t.Cleanup(stop)
	return l.Addr().String(), stop
}

// redirectDial gives every socket operation a deadline so failures cannot stall the suite.
func redirectDial(t *testing.T, addr string) net.Conn {
	t.Helper()
	c, err := net.DialTimeout("tcp4", addr, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	if err := c.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	return c
}

// redirectRead verifies complete framing before a connection is reused.
func redirectRead(t *testing.T, r *bufio.Reader, status int, body string) {
	t.Helper()
	resp, err := http.ReadResponse(r, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil || resp.StatusCode != status || string(got) != body {
		t.Fatalf("response status=%d body=%q error=%v, want status=%d body=%q", resp.StatusCode, got[:min(len(got), 100)], err, status, body[:min(len(body), 100)])
	}
}

// TestRedirectListenerHandoff preserves complete bytes across mixed persistent requests.
func TestRedirectListenerHandoff(t *testing.T) {
	var enabled atomic.Bool
	enabled.Store(true)
	addr, _ := redirectFixture(t, nil, func(h *fasthttp.RequestHeader, resp *fasthttp.Response) bool {
		if !h.IsGet() || string(h.Host()) != "fast.test" || !enabled.Load() {
			return false
		}
		resp.SetStatusCode(http.StatusPermanentRedirect)
		resp.SetBodyString("redirect")
		return true
	})
	for _, mode := range []string{"ordinary", "split", "pipeline", "body", "long", "oversized", "unknown", "reload"} {
		t.Run(mode, func(t *testing.T) {
			c := redirectDial(t, addr)
			r := bufio.NewReader(c)
			io.WriteString(c, "GET /first HTTP/1.1\r\nHost: fast.test\r\n\r\n")
			redirectRead(t, r, 308, "redirect")
			req := "GET /next HTTP/1.1\r\nHost: fast.test\r\n\r\n"
			body := "GET /next "
			status := 200
			switch mode {
			case "ordinary":
				status, body = 308, "redirect"
			case "split":
				status, body = 308, "redirect"
				io.WriteString(c, req[:12])
				time.Sleep(20 * time.Millisecond)
				req = req[12:]
			case "pipeline":
				status, body = 308, "redirect"
				req += req
			case "body":
				req = "POST /next HTTP/1.1\r\nHost: fast.test\r\nContent-Length: 4\r\n\r\ndata"
				body = "POST /next data"
			case "long", "oversized":
				size := 12 << 10
				status, body = 308, "redirect"
				if mode == "oversized" {
					size = headerBuffer + 1
					status, body = 431, "Too big request header"
				}
				req = "GET /next HTTP/1.1\r\nHost: fast.test\r\nX-Large: " + strings.Repeat("x", size) + "\r\n\r\n"
			case "unknown":
				req = strings.ReplaceAll(req, "fast.test", "unknown.test")
			case "reload":
				enabled.Store(false)
				defer enabled.Store(true)
			}
			io.WriteString(c, req)
			redirectRead(t, r, status, body)
			if mode == "pipeline" {
				redirectRead(t, r, status, body)
			}
		})
	}
}

// TestRedirectListenerIdle closes untouched and previously active sockets on schedule.
func TestRedirectListenerIdle(t *testing.T) {
	addr, stop := redirectFixture(t, nil, func(h *fasthttp.RequestHeader, resp *fasthttp.Response) bool {
		resp.SetStatusCode(308)
		return true
	})
	for _, first := range []bool{false, true} {
		c := redirectDial(t, addr)
		if first {
			io.WriteString(c, "GET / HTTP/1.1\r\nHost: fast.test\r\n\r\n")
			redirectRead(t, bufio.NewReader(c), 308, "")
		}
		start := time.Now()
		var b [1]byte
		_, err := c.Read(b[:])
		if err != io.EOF || time.Since(start) > time.Second {
			t.Fatalf("idle close error=%v elapsed=%s", err, time.Since(start))
		}
	}
	stop()
}

// TestRedirectListenerBackpressure checks the unwritten suffix before a delegated request.
func TestRedirectListenerBackpressure(t *testing.T) {
	payload := strings.Repeat("abcdefgh", 1<<20)
	addr, _ := redirectFixture(t, func(s *fasthttp.Server) {
		s.ReadTimeout = 3 * time.Second
		s.IdleTimeout = 3 * time.Second
	}, func(h *fasthttp.RequestHeader, resp *fasthttp.Response) bool {
		if string(h.RequestURI()) != "/large" {
			return false
		}
		resp.SetStatusCode(308)
		resp.SetBodyString(payload)
		return true
	})
	c := redirectDial(t, addr)
	if err := c.(*net.TCPConn).SetReadBuffer(32768); err != nil {
		t.Fatal(err)
	}
	io.WriteString(c, "GET /large HTTP/1.1\r\nHost: fast.test\r\n\r\n")
	time.Sleep(50 * time.Millisecond)
	r := bufio.NewReader(c)
	redirectRead(t, r, 308, payload)
	io.WriteString(c, "GET /after HTTP/1.1\r\nHost: fast.test\r\n\r\n")
	redirectRead(t, r, 200, "GET /after ")
}

// TestRedirectListenerAdmission counts worker connections against fallback admission.
func TestRedirectListenerAdmission(t *testing.T) {
	addr, _ := redirectFixture(t, func(s *fasthttp.Server) {
		s.Concurrency = 2
		s.IdleTimeout = 3 * time.Second
	}, func(h *fasthttp.RequestHeader, resp *fasthttp.Response) bool {
		resp.SetStatusCode(308)
		return true
	})
	for range 2 {
		c := redirectDial(t, addr)
		io.WriteString(c, "GET / HTTP/1.1\r\nHost: fast.test\r\n\r\n")
		redirectRead(t, bufio.NewReader(c), 308, "")
	}
	c := redirectDial(t, addr)
	redirectRead(t, bufio.NewReader(c), 503, "The connection cannot be served because Server.Concurrency limit exceeded")
}

// TestRedirectListenerDrain lets accepted fallback work finish during listener shutdown.
func TestRedirectListenerDrain(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	addr, stop := redirectFixture(t, func(s *fasthttp.Server) {
		s.Handler = func(ctx *fasthttp.RequestCtx) {
			close(entered)
			<-release
			ctx.SetBodyString("done")
		}
	}, func(*fasthttp.RequestHeader, *fasthttp.Response) bool { return false })
	c := redirectDial(t, addr)
	io.WriteString(c, "GET / HTTP/1.1\r\nHost: fast.test\r\n\r\n")
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("fallback did not start")
	}
	done := make(chan struct{})
	go func() { stop(); close(done) }()
	select {
	case <-done:
		t.Error("shutdown returned before the active request finished")
	case <-time.After(30 * time.Millisecond):
	}
	close(release)
	redirectRead(t, bufio.NewReader(c), 200, "done")
	<-done
}

// TestRedirectListenerConcurrent detects context state leaking between persistent clients.
func TestRedirectListenerConcurrent(t *testing.T) {
	addr, _ := redirectFixture(t, nil, func(h *fasthttp.RequestHeader, resp *fasthttp.Response) bool {
		resp.SetBodyString(string(h.Host()) + string(h.RequestURI()))
		return true
	})
	for worker := range 32 {
		t.Run(strconv.Itoa(worker), func(t *testing.T) {
			t.Parallel()
			for round := range 8 {
				c := redirectDial(t, addr)
				r := bufio.NewReader(c)
				host := strconv.Itoa(worker) + ".test"
				for request := range 8 {
					path := "/" + strconv.Itoa(round) + "/" + strconv.Itoa(request)
					if _, err := io.WriteString(c, "GET "+path+" HTTP/1.1\r\nHost: "+host+"\r\n\r\n"); err != nil {
						t.Fatal(err)
					}
					redirectRead(t, r, 200, host+path)
				}
				c.Close()
			}
		})
	}
}

// TestRedirectListenerPartialTimeout starts the header timeout after an idle connection sends data.
func TestRedirectListenerPartialTimeout(t *testing.T) {
	for _, shared := range []bool{false, true} {
		addr, _ := redirectFixture(t, func(s *fasthttp.Server) {
			s.ReadTimeout = 80 * time.Millisecond
			s.IdleTimeout = time.Second
			if !shared {
				s.Concurrency = 0
			}
		}, func(h *fasthttp.RequestHeader, resp *fasthttp.Response) bool {
			resp.SetStatusCode(308)
			return true
		})
		c := redirectDial(t, addr)
		r := bufio.NewReader(c)
		io.WriteString(c, "GET / HTTP/1.1\r\nHost: fast.test\r\n\r\n")
		redirectRead(t, r, 308, "")
		io.WriteString(c, "GET /next HTTP/1.1\r\nHost: ")
		start := time.Now()
		redirectRead(t, r, 400, "Error when parsing request")
		if time.Since(start) > time.Second/2 {
			t.Fatal("partial header used the idle timeout")
		}
	}
}

// TestRedirectListenerHeaderLimit retains the server's configured header capacity on both paths.
func TestRedirectListenerHeaderLimit(t *testing.T) {
	for _, size := range []int{512, 8192} {
		t.Run(strconv.Itoa(size), func(t *testing.T) {
			addr, _ := redirectFixture(t, func(s *fasthttp.Server) { s.ReadBufferSize = size }, func(h *fasthttp.RequestHeader, resp *fasthttp.Response) bool {
				resp.SetStatusCode(308)
				return true
			})
			for _, length := range []int{1024, 5000} {
				c := redirectDial(t, addr)
				io.WriteString(c, "GET / HTTP/1.1\r\nHost: fast.test\r\nX-Large: "+strings.Repeat("a", length)+"\r\n\r\n")
				status, body := 308, ""
				if length > size {
					status, body = 431, "Too big request header"
				}
				redirectRead(t, bufio.NewReader(c), status, body)
				c.Close()
			}
		})
	}
}

// TestRedirectListenerFlushDrain waits for a partially written response before completing shutdown.
func TestRedirectListenerFlushDrain(t *testing.T) {
	payload := strings.Repeat("abcdefgh", 1<<20)
	prepared := make(chan struct{})
	addr, stop := redirectFixture(t, func(s *fasthttp.Server) {
		s.ReadTimeout = 3 * time.Second
		s.IdleTimeout = 3 * time.Second
	}, func(h *fasthttp.RequestHeader, resp *fasthttp.Response) bool {
		resp.SetBodyString(payload)
		close(prepared)
		return true
	})
	c := redirectDial(t, addr)
	if err := c.(*net.TCPConn).SetReadBuffer(32768); err != nil {
		t.Fatal(err)
	}
	io.WriteString(c, "GET / HTTP/1.1\r\nHost: fast.test\r\n\r\n")
	select {
	case <-prepared:
	case <-time.After(time.Second):
		t.Fatal("response did not start")
	}
	done := make(chan struct{})
	go func() { stop(); close(done) }()
	select {
	case <-done:
		t.Error("shutdown returned before the buffered response finished")
	case <-time.After(30 * time.Millisecond):
	}
	redirectRead(t, bufio.NewReader(c), 200, payload)
	<-done
}

// TestRedirectListenerIdleShutdown closes sockets still owned by the worker.
func TestRedirectListenerIdleShutdown(t *testing.T) {
	addr, stop := redirectFixture(t, nil, func(h *fasthttp.RequestHeader, resp *fasthttp.Response) bool {
		resp.SetStatusCode(308)
		return true
	})
	c := redirectDial(t, addr)
	io.WriteString(c, "GET / HTTP/1.1\r\nHost: fast.test\r\n\r\n")
	redirectRead(t, bufio.NewReader(c), 308, "")
	stop()
	var b [1]byte
	if _, err := c.Read(b[:]); err != io.EOF {
		t.Fatalf("shutdown read error: %v", err)
	}
}

// TestRedirectListenerPolicies preserves optional policies that require connection state.
func TestRedirectListenerPolicies(t *testing.T) {
	policies := map[string]func(*fasthttp.Server){
		"header callback": func(s *fasthttp.Server) {
			s.HeaderReceived = func(*fasthttp.RequestHeader) fasthttp.RequestConfig { return fasthttp.RequestConfig{} }
		},
		"per-IP limit":      func(s *fasthttp.Server) { s.MaxConnsPerIP = 2 },
		"request limit":     func(s *fasthttp.Server) { s.MaxRequestsPerConn = 2 },
		"close connection":  func(s *fasthttp.Server) { s.DisableKeepalive = true },
		"TCP keepalive":     func(s *fasthttp.Server) { s.TCPKeepalive = true },
		"close on shutdown": func(s *fasthttp.Server) { s.CloseOnShutdown = true },
		"server header":     func(s *fasthttp.Server) { s.NoDefaultServerHeader = false },
		"server name":       func(s *fasthttp.Server) { s.Name = "custom" },
		"date header":       func(s *fasthttp.Server) { s.NoDefaultDate = true },
		"content type":      func(s *fasthttp.Server) { s.NoDefaultContentType = true },
		"header spelling":   func(s *fasthttp.Server) { s.DisableHeaderNamesNormalizing = true },
	}
	for name, configure := range policies {
		t.Run(name, func(t *testing.T) {
			var accepted atomic.Int32
			addr, _ := redirectFixture(t, func(s *fasthttp.Server) {
				configure(s)
				s.ConnState = func(_ net.Conn, state fasthttp.ConnState) {
					if state == fasthttp.StateNew {
						accepted.Add(1)
					}
				}
			}, func(_ *fasthttp.RequestHeader, resp *fasthttp.Response) bool {
				resp.SetStatusCode(308)
				return true
			})
			c := redirectDial(t, addr)
			io.WriteString(c, "GET / HTTP/1.1\r\nHost: fast.test\r\n\r\n")
			redirectRead(t, bufio.NewReader(c), 308, "")
			if accepted.Load() != 1 {
				t.Fatal("server policy bypassed connection bookkeeping")
			}
		})
	}
}

// TestRedirectListenerDescriptors releases pollers and client sockets on each shutdown.
func TestRedirectListenerDescriptors(t *testing.T) {
	cycle := func(connect bool) {
		var server *fasthttp.Server
		addr, stop := redirectFixture(t, func(s *fasthttp.Server) { server = s }, func(_ *fasthttp.RequestHeader, resp *fasthttp.Response) bool {
			resp.SetStatusCode(308)
			return true
		})
		if !connect {
			deadline := time.Now().Add(time.Second)
			for server.GetOpenConnectionsCount() < 0 && time.Now().Before(deadline) {
				time.Sleep(time.Millisecond)
			}
			if server.GetOpenConnectionsCount() < 0 {
				t.Fatal("listener did not start")
			}
			stop()
			return
		}
		c := redirectDial(t, addr)
		io.WriteString(c, "GET / HTTP/1.1\r\nHost: fast.test\r\n\r\n")
		redirectRead(t, bufio.NewReader(c), 308, "")
		stop()
		c.Close()
	}
	cycle(true)
	before, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Skipf("descriptor inventory unavailable: %v", err)
	}
	for range 8 {
		cycle(true)
		cycle(false)
	}
	after, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(before) {
		t.Fatalf("descriptor count changed from %d to %d", len(before), len(after))
	}
}

// TestRedirectListenerMixedAdmission shares the global cap between raw sockets and poller sockets.
func TestRedirectListenerMixedAdmission(t *testing.T) {
	var closed atomic.Int32
	addr, _ := redirectFixtureAt(t, 2, func(s *fasthttp.Server) {
		s.Concurrency = 3
		s.IdleTimeout = time.Second
		s.ConnState = func(_ net.Conn, state fasthttp.ConnState) {
			if state == fasthttp.StateClosed {
				closed.Add(1)
			}
		}
	}, func(_ *fasthttp.RequestHeader, resp *fasthttp.Response) bool { resp.SetStatusCode(308); return true })
	clients := make([]net.Conn, 0, 3)
	for range 3 {
		c := redirectDial(t, addr)
		io.WriteString(c, "GET / HTTP/1.1\r\nHost: fast.test\r\n\r\n")
		redirectRead(t, bufio.NewReader(c), 308, "")
		clients = append(clients, c)
	}
	c := redirectDial(t, addr)
	redirectRead(t, bufio.NewReader(c), 503, "The connection cannot be served because Server.Concurrency limit exceeded")
	clients[0].Close()
	deadline := time.Now().Add(time.Second)
	for closed.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if closed.Load() == 0 {
		t.Fatal("raw connection did not release admission")
	}
	replacement := redirectDial(t, addr)
	io.WriteString(replacement, "GET / HTTP/1.1\r\nHost: fast.test\r\n\r\n")
	redirectRead(t, bufio.NewReader(replacement), 308, "")
}
