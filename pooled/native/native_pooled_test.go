//go:build pooled

package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/goforj/ingress/pooled"
	"github.com/valyala/fasthttp"
	"golang.org/x/crypto/acme/autocert"
	"golang.org/x/net/websocket"
)

// TestPooledReadBudget preserves extended reads for bodies and special protocol handoffs.
func TestPooledReadBudget(t *testing.T) {
	server, err := new(edge).startPooled(&http.Server{TLSConfig: &tls.Config{}, ReadHeaderTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		head string
		want time.Duration
	}{
		{"GET / HTTP/1.1\r\nHost: example.com\r\nContent-Length: 7\r\n\r\n", 5 * time.Minute},
		{"POST / HTTP/1.1\r\nHost: example.com\r\nContent-Length: 7\r\n\r\n", 5 * time.Minute},
		{"GET / HTTP/1.1\r\nHost: example.com\r\nTransfer-Encoding: chunked\r\n\r\n", 5 * time.Minute},
		{"GET / HTTP/1.1\r\nHost: example.com\r\nExpect: 100-continue\r\n\r\n", 5 * time.Minute},
		{"GET / HTTP/1.1\r\nHost: example.com\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n", 5 * time.Minute},
	} {
		var header fasthttp.RequestHeader
		if err := header.Read(bufio.NewReader(strings.NewReader(tc.head))); err != nil {
			t.Fatal(err)
		}
		got := server.HeaderReceived(&header)
		if got.ReadTimeout != tc.want || got.WriteTimeout != 0 || got.MaxRequestBodySize != 0 || server.ReadTimeout != time.Second {
			t.Fatal(tc.head, got)
		}
	}
}

// TestPooledReadBudgetTLS keeps slow bodies and backend responses independent of the header deadline.
func TestPooledReadBudgetTLS(t *testing.T) {
	e, addr, cfg, _ := pooledTestEdgeTimeout(t, 100*time.Millisecond)
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			time.Sleep(300 * time.Millisecond)
		}
		if r.Method == "POST" {
			io.Copy(w, r.Body)
			return
		}
		io.WriteString(w, "done")
	}))
	defer origin.Close()
	publishFixture(t, e, "origin", origin.Listener.Addr().String())
	c, err := tls.Dial("tcp4", addr, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(3 * time.Second))
	r := bufio.NewReader(c)
	read := func(want string) {
		t.Helper()
		resp, err := http.ReadResponse(r, nil)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || resp.StatusCode != 200 || string(body) != want {
			t.Fatal(resp.StatusCode, string(body), err)
		}
	}
	io.WriteString(c, "POST / HTTP/1.1\r\nHost: example.com\r\nContent-Length: 7\r\n\r\n")
	time.Sleep(300 * time.Millisecond)
	io.WriteString(c, "payload")
	read("payload")
	io.WriteString(c, "GET /slow HTTP/1.1\r\nHost: example.com\r\n\r\nGET / HTTP/1.1\r\nHost: example.com\r\n\r\n")
	read("done")
	read("done")
	io.WriteString(c, "GET / HTTP/1.1\r\nHost: example.com\r\n\r\n")
	read("done")
	partial, err := tls.Dial("tcp4", addr, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer partial.Close()
	partial.SetDeadline(time.Now().Add(time.Second))
	io.WriteString(partial, "GET / HTTP/1.1\r\nHost: ")
	resp, err := http.ReadResponse(bufio.NewReader(partial), nil)
	if err == nil {
		resp.Body.Close()
		if resp.StatusCode != http.StatusRequestTimeout && resp.StatusCode != http.StatusBadRequest {
			t.Fatal("partial header did not time out", resp.StatusCode)
		}
	}
	if timeout, ok := err.(net.Error); ok && timeout.Timeout() {
		t.Fatal("server did not enforce the partial-header deadline", err)
	}
}

// pooledTestEdge runs the real TLS multiplexer with a local certificate and ephemeral ports.
func pooledTestEdge(t *testing.T) (*edge, string, *tls.Config, func()) {
	t.Helper()
	return pooledTestEdgeTimeout(t, time.Second)
}

// pooledTestEdgeTimeout makes header and body deadlines distinguishable in focused TLS checks.
func pooledTestEdgeTimeout(t *testing.T, timeout time.Duration) (*edge, string, *tls.Config, func()) {
	t.Helper()
	authority := httptest.NewTLSServer(http.NotFoundHandler())
	defer authority.Close()
	e := new(edge)
	cfg := authority.TLS.Clone()
	cfg.NextProtos = []string{"h2", "http/1.1", "acme-tls/1"}
	base := &http.Server{Handler: e, TLSConfig: cfg, ReadHeaderTimeout: timeout, IdleTimeout: time.Minute}
	srv, err := e.startPooled(base)
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(tls.NewListener(l, srv.TLSConfig)) }()
	stop := sync.OnceFunc(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := base.Shutdown(ctx); err != nil {
			t.Error(err)
		}
		if err := srv.ShutdownWithContext(ctx); err != nil {
			t.Error(err)
		}
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	t.Cleanup(stop)
	client := authority.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	client.ServerName = "example.com"
	return e, l.Addr().String(), client, stop
}

// publishFixture redirects the Docker alias to a loopback test server for both transports.
func publishFixture(t *testing.T, e *edge, alias, addr string) {
	t.Helper()
	e.reload.Lock()
	defer e.reload.Unlock()
	if err := e.publish([]route{{Project: "app", Domain: "example.com", Upstream: alias + ":7000"}}); err != nil {
		t.Fatal(err)
	}
	p := e.current.Load().hosts["example.com"]
	p.pool.client.Dial = func(string) (net.Conn, error) { return net.Dial("tcp", addr) }
	p.Transport.(*http.Transport).DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, network, addr)
	}
}

// TestPooledTLS exercises ALPN, SNI enforcement and a live route change on persistent connections.
func TestPooledTLS(t *testing.T) {
	e, addr, cfg, _ := pooledTestEdge(t)
	old := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "example.com" || r.Header.Get("X-Forwarded-Proto") != "https" {
			t.Errorf("forwarded %s %v", r.Host, r.Header)
		}
		io.WriteString(w, "old")
	}))
	defer old.Close()
	next := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "new") }))
	defer next.Close()
	publishFixture(t, e, "first", old.Listener.Addr().String())
	for _, proto := range []int{1, 2} {
		tr := &http.Transport{TLSClientConfig: cfg.Clone(), ForceAttemptHTTP2: proto == 2}
		client := &http.Client{Transport: tr, Timeout: 3 * time.Second}
		defer client.CloseIdleConnections()
		check := func(host, want string, code int) {
			t.Helper()
			req, _ := http.NewRequest("GET", "https://"+addr+"/", nil)
			req.Host = host
			resp, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			data, err := io.ReadAll(resp.Body)
			if err != nil || resp.ProtoMajor != proto || resp.StatusCode != code || strings.TrimSpace(string(data)) != want {
				t.Fatalf("HTTP/%d got %s %s %q, %v", proto, resp.Proto, resp.Status, data, err)
			}
		}
		check("wrong.example.com", "", 421)
		if proto == 1 {
			check("EXAMPLE.com.:443", "old", 200)
		}
		check("example.com", "old", 200)
		publishFixture(t, e, "second", next.Listener.Addr().String())
		check("example.com", "new", 200)
		e.reload.Lock()
		err := e.publish(nil)
		e.reload.Unlock()
		if err != nil {
			t.Fatal(err)
		}
		check("example.com", "404 page not found", 404)
		publishFixture(t, e, "first", old.Listener.Addr().String())
	}
}

// TestPooledStreamDrain keeps the retired route referenced through the last event.
func TestPooledStreamDrain(t *testing.T) {
	e, addr, cfg, stop := pooledTestEdge(t)
	finish := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "one\n")
		w.(http.Flusher).Flush()
		<-finish
		io.WriteString(w, "two\n")
	}))
	defer upstream.Close()
	defer func() {
		select {
		case <-finish:
		default:
			close(finish)
		}
	}()
	publishFixture(t, e, "old", upstream.Listener.Addr().String())
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: cfg}, Timeout: 3 * time.Second}
	defer client.CloseIdleConnections()
	req, _ := http.NewRequest("GET", "https://"+addr+"/", nil)
	req.Host = "example.com"
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	br := bufio.NewReader(res.Body)
	if line, err := br.ReadString('\n'); err != nil || line != "one\n" {
		t.Fatalf("first event %q %v", line, err)
	}
	publishFixture(t, e, "new", upstream.Listener.Addr().String())
	if e.drained("example.com") {
		t.Fatal("stream drained before EOF")
	}
	stopped := make(chan struct{})
	go func() { stop(); close(stopped) }()
	select {
	case <-stopped:
		t.Fatal("shutdown interrupted active stream")
	case <-time.After(25 * time.Millisecond):
	}
	close(finish)
	if data, err := io.ReadAll(br); err != nil || string(data) != "two\n" {
		t.Fatalf("last event %q %v", data, err)
	}
	<-stopped
	if !e.drained("example.com") {
		t.Fatal("completed stream retained old route")
	}
}

// TestPooledUpgrade keeps a real WebSocket session on its original route until close.
func TestPooledUpgrade(t *testing.T) {
	e, addr, cfg, _ := pooledTestEdge(t)
	upstream := httptest.NewServer(websocket.Handler(func(ws *websocket.Conn) {
		defer ws.Close()
		ws.SetDeadline(time.Now().Add(5 * time.Second))
		var msg string
		for websocket.Message.Receive(ws, &msg) == nil {
			if err := websocket.Message.Send(ws, msg); err != nil {
				return
			}
		}
	}))
	defer upstream.Close()
	publishFixture(t, e, "old", upstream.Listener.Addr().String())
	c, err := tls.Dial("tcp", addr, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(4 * time.Second))
	config, err := websocket.NewConfig("wss://example.com/socket", "https://example.com")
	if err != nil {
		t.Fatal(err)
	}
	ws, err := websocket.NewClient(config, c)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	publishFixture(t, e, "new", upstream.Listener.Addr().String())
	if e.drained("example.com") {
		t.Fatal("tunnel drained before close")
	}
	if err := websocket.Message.Send(ws, "echo"); err != nil {
		t.Fatal(err)
	}
	var reply string
	if err := websocket.Message.Receive(ws, &reply); err != nil || reply != "echo" {
		t.Fatalf("echo %q %v", reply, err)
	}
	ws.Close()
	deadline := time.Now().Add(time.Second)
	for !e.drained("example.com") {
		if time.Now().After(deadline) {
			t.Fatal("closed socket retained old route")
		}
		time.Sleep(time.Millisecond)
	}
}

// TestPooledPlaintext rejects requests that cannot be matched to a negotiated TLS name.
func TestPooledPlaintext(t *testing.T) {
	var ctx fasthttp.RequestCtx
	ctx.Init(new(fasthttp.Request), nil, nil)
	new(edge).pooledHandler()(&ctx)
	if got := ctx.Response.StatusCode(); got != http.StatusMisdirectedRequest {
		t.Fatalf("plaintext status = %d", got)
	}
}

// TestPooledRedirects compares the pooled listener to the certificate manager on the same routes.
func TestPooledRedirects(t *testing.T) {
	e := new(edge)
	if err := e.publish([]route{{Project: "app", Domain: "example.com", Upstream: "web:3000"}}); err != nil {
		t.Fatal(err)
	}
	_, plain, err := e.certificates()
	if err != nil {
		t.Fatal(err)
	}
	handler := e.redirectHandler(plain)
	check := func(host, method, path string) {
		t.Helper()
		req := httptest.NewRequest(method, path, nil)
		req.Host = host
		want := httptest.NewRecorder()
		plain.ServeHTTP(want, req)
		var ctx fasthttp.RequestCtx
		ctx.Init(new(fasthttp.Request), nil, nil)
		ctx.Request.Header.SetMethod(method)
		ctx.Request.Header.SetHost(host)
		ctx.Request.SetRequestURI(path)
		handler(&ctx)
		got := &ctx.Response
		contentType := want.Header().Get("Content-Type")
		if got.StatusCode() != want.Code ||
			string(got.Header.Peek("Location")) != want.Header().Get("Location") ||
			string(got.Body()) != want.Body.String() ||
			(contentType != "" && string(got.Header.ContentType()) != contentType) {
			t.Errorf("%s %s got %s, want %d %v %q", method, path, got.String(), want.Code, want.Header(), want.Body.String())
		}
	}
	for _, path := range []string{
		"/", "/assets/App_1.0-rc~", "/a%2Fb?x=1&y=2", "/page?", "/search?q=<tag>",
		"/posts?q=a+b&sort=asc&quotes=%22", "/search?q=\"'&x=>", "/search?q=café",
		"/" + strings.Repeat("segment/", 100) + "?a=b&c=d", "/?" + strings.Repeat("&", 600),
		"/.well-known/acme-challenge/missing?x=1", "/.well-known/%61cme-challenge/missing",
	} {
		check("example.com", "GET", path)
		check("EXAMPLE.COM.:80", "GET", path)
	}
	check("example.com", "HEAD", "/page?x=1&y=2")
	check("example.com", "POST", "/submit?x=y")
	var bad fasthttp.RequestCtx
	bad.Request.SetRequestURI("/%zz")
	handler(&bad)
	if bad.Response.StatusCode() != http.StatusBadRequest {
		t.Fatal(bad.Response.StatusCode())
	}
	if err := e.publish(nil); err != nil {
		t.Fatal(err)
	}
	check("example.com", "GET", "/page")
}

// TestPooledTLSBufferReuse alternates response sizes so a reused buffer cannot leak a previous client's data.
func TestPooledTLSBufferReuse(t *testing.T) {
	e, addr, cfg, _ := pooledTestEdge(t)
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		if _, err := w.Write(body); err != nil {
			t.Error(err)
		}
	}))
	defer backend.Close()
	publishFixture(t, e, "echo", backend.Listener.Addr().String())
	var clients sync.WaitGroup
	for i := range 8 {
		clients.Go(func() {
			client := &http.Client{Transport: &http.Transport{TLSClientConfig: cfg.Clone()}, Timeout: 5 * time.Second}
			defer client.CloseIdleConnections()
			trace := &httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) {
				if !info.Reused {
					t.Errorf("client %d opened another TLS connection", i)
				}
			}}
			for j, size := range []int{65536, 3, 65537, 1, 8192, 33} {
				want := strings.Repeat(string(rune('A'+i)), size-1) + strconv.Itoa(j)
				req, err := http.NewRequest("POST", "https://"+addr+"/", strings.NewReader(want))
				if err != nil {
					t.Error(err)
					return
				}
				req.Host = "example.com"
				if j > 0 {
					req = req.WithContext(httptrace.WithClientTrace(req.Context(), trace))
				}
				resp, err := client.Do(req)
				if err != nil {
					t.Error(err)
					return
				}
				got, err := io.ReadAll(resp.Body)
				resp.Body.Close()
				if err != nil || resp.ProtoMajor != 1 || resp.StatusCode != 200 || string(got) != want {
					t.Errorf("client %d request %d: %s %s, got %d bytes, want %d, error %v", i, j, resp.Proto, resp.Status, len(got), size, err)
					return
				}
			}
		})
	}
	clients.Wait()
}

// BenchmarkPooledRedirect separates handler allocations from network and client overhead.
func BenchmarkPooledRedirect(b *testing.B) {
	e := new(edge)
	if err := e.publish([]route{{Project: "app", Domain: "example.com", Upstream: "app:3000"}}); err != nil {
		b.Fatal(err)
	}
	handler := e.redirectHandler(e)
	for _, tc := range []struct{ name, target string }{
		{"root", "/"}, {"path", "/docs/reference/deployments/install"},
		{"long", "/" + strings.Repeat("section/", 24)}, {"query", "/posts?page=1&limit=10"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			var ctx fasthttp.RequestCtx
			ctx.Init(new(fasthttp.Request), nil, nil)
			ctx.Request.Header.SetHost("example.com")
			ctx.Request.SetRequestURI(tc.target)
			b.ReportAllocs()
			for b.Loop() {
				ctx.Response.Reset()
				handler(&ctx)
			}
			if ctx.Response.StatusCode() != http.StatusPermanentRedirect || string(ctx.Response.Header.Peek("Location")) != "https://example.com"+tc.target {
				b.Fatal("unexpected redirect")
			}
		})
	}
}

// TestRedirectKeepAlive checks that each idle transition preserves the next request's routing.
func TestRedirectKeepAlive(t *testing.T) {
	e := new(edge)
	if err := e.publish([]route{{Project: "app", Domain: "example.com", Upstream: "web:3000"}}); err != nil {
		t.Fatal(err)
	}
	// Three open connections exercise both sides of the two-per-processor threshold.
	previous := runtime.GOMAXPROCS(1)
	defer runtime.GOMAXPROCS(previous)
	server := e.redirectServer(&http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})})
	for i := range 3 {
		client, peer := net.Pipe()
		done := make(chan error, 1)
		go func() { done <- server.ServeConn(peer) }()
		t.Cleanup(func() {
			client.Close()
			if err := <-done; err != nil && err != io.ErrClosedPipe {
				t.Error(err)
			}
		})
		checkRedirectSequence(t, client, i == 2)
	}
}

// checkRedirectSequence verifies the ACME fallback between two redirects on one socket.
func checkRedirectSequence(t *testing.T, client net.Conn, pipeline bool) {
	t.Helper()
	if err := client.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(client)
	// Exceed the redirect writer capacity while staying within the request header limit.
	longPath := "/" + strings.Repeat("a", 2048)
	requests := []struct {
		path     string
		status   int
		location string
	}{
		{"/first", 308, "https://example.com/first"},
		{longPath, 308, "https://example.com" + longPath},
		{"/.well-known/acme-challenge/token", 204, ""},
		{"/last?q=1", 308, "https://example.com/last?q=1"},
	}
	batchSize := 1
	if pipeline {
		batchSize = len(requests)
	}
	for batch := range slices.Chunk(requests, batchSize) {
		var pending strings.Builder
		for _, tc := range batch {
			pending.WriteString("GET " + tc.path + " HTTP/1.1\r\nHost: example.com\r\n\r\n")
		}
		if _, err := io.WriteString(client, pending.String()); err != nil {
			t.Fatal(err)
		}
		for _, tc := range batch {
			resp, err := http.ReadResponse(reader, nil)
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(resp.Body)
			resp.Body.Close()
			if err != nil {
				t.Fatal(err)
			}
			var wantBody string
			if tc.location != "" {
				wantBody = `<a href="` + tc.location + `">Permanent Redirect</a>.` + "\n\n"
			}
			if string(body) != wantBody {
				t.Fatalf("unexpected redirect body for %d-byte target", len(tc.path))
			}
			if resp.StatusCode != tc.status || resp.Header.Get("Location") != tc.location {
				t.Fatalf("%s returned %d with location %q", tc.path, resp.StatusCode, resp.Header.Get("Location"))
			}
		}
	}
}

// TestPooledHTTPChallenge preserves HTTP-01 cache responses and ownership across a live route reload.
func TestPooledHTTPChallenge(t *testing.T) {
	e := new(edge)
	routes := []route{{Project: "app", Domain: "example.com", Upstream: "app:3000"}}
	if err := e.publish(routes); err != nil {
		t.Fatal(err)
	}
	cache := autocert.DirCache(t.TempDir())
	if err := cache.Put(context.Background(), "test-token+http-01", []byte("test-key-authorization")); err != nil {
		t.Fatal(err)
	}
	manager := &autocert.Manager{Cache: cache, HostPolicy: e.allow}
	f := e.redirectServer(&http.Server{Handler: manager.HTTPHandler(e), ReadHeaderTimeout: time.Second})
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- pooled.ServeRedirects(f, l, e.tryRedirect) }()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := f.ShutdownWithContext(ctx); err != nil {
			t.Error(err)
		}
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	for range 2 * runtime.GOMAXPROCS(0) {
		idle, err := net.Dial("tcp4", l.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer idle.Close()
	}
	c, err := net.Dial("tcp4", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(3 * time.Second))
	r := bufio.NewReader(c)
	request := func(path string, status int, body string) {
		t.Helper()
		if _, err := io.WriteString(c, "GET "+path+" HTTP/1.1\r\nHost: example.com\r\n\r\n"); err != nil {
			t.Fatal(err)
		}
		resp, err := http.ReadResponse(r, nil)
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || resp.StatusCode != status || string(got) != body {
			t.Fatalf("%s returned %d %q, error %v", path, resp.StatusCode, got, err)
		}
	}
	request("/first", 308, "<a href=\"https://example.com/first\">Permanent Redirect</a>.\n\n")
	if err := e.publish(nil); err != nil {
		t.Fatal(err)
	}
	request("/removed", 404, "404 page not found\n")
	if err := e.publish(routes); err != nil {
		t.Fatal(err)
	}
	request("/restored", 308, "<a href=\"https://example.com/restored\">Permanent Redirect</a>.\n\n")
	request("/.well-known/acme-challenge/test-token", 200, "test-key-authorization")
	if err := e.publish(nil); err != nil {
		t.Fatal(err)
	}
	request("/.well-known/acme-challenge/test-token", 403, "unregistered domain\n")
}
