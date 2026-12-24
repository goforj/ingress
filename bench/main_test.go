package main

import (
	"bytes"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/valyala/fasthttp"
)

// TestForwarding verifies both schemes over real sockets and changes the backend response on each request.
func TestForwarding(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Backend", "ok")
		if r.URL.Path == "/missing" {
			w.WriteHeader(http.StatusNotFound)
		}
		fmt.Fprintf(w, "%s %s %s %s %s", r.Method, r.URL.RequestURI(), r.Header.Get("X-Forwarded-Host"), r.Header.Get("X-Forwarded-Proto"), r.Header.Get("X-Forwarded-For"))
	}))
	defer backend.Close()
	handle := forwarder(backend.Listener.Addr().String())
	authority := httptest.NewTLSServer(http.NotFoundHandler())
	defer authority.Close()
	for _, scheme := range []string{"http", "https"} {
		t.Run(scheme, func(t *testing.T) {
			var listener net.Listener
			listener, err := net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			if scheme == "https" {
				listener = tls.NewListener(listener, authority.TLS.Clone())
			}
			server := fasthttp.Server{Handler: handle}
			done := make(chan error, 1)
			go func() { done <- server.Serve(listener) }()
			client := &http.Client{Transport: authority.Client().Transport, Timeout: 3 * time.Second}
			defer func() { client.CloseIdleConnections(); listener.Close(); <-done }()
			for _, tc := range []struct {
				method, path string
				status       int
			}{
				{"GET", "/load?q=3", 200}, {"GET", "/missing?x=4", 404}, {"DELETE", "/unsupported", 405},
			} {
				req, err := http.NewRequest(tc.method, scheme+"://"+listener.Addr().String()+tc.path, nil)
				if err != nil {
					t.Fatal(err)
				}
				req.Host = "fixture.test"
				req.Header.Set("X-Forwarded-Proto", "wrong")
				res, err := client.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				body, err := io.ReadAll(res.Body)
				res.Body.Close()
				if err != nil || res.StatusCode != tc.status {
					t.Fatalf("%s %d, %v: %s", tc.path, res.StatusCode, err, body)
				}
				if tc.method == "GET" && (string(body) != "GET "+tc.path+" fixture.test "+scheme+" 127.0.0.1" || res.Header.Get("X-Backend") != "ok") {
					t.Fatalf("%s: %s", scheme, body)
				}
			}
		})
	}
}

// TestUnavailableBackend ensures a failed connection does not look like a successful response.
func TestUnavailableBackend(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	listener.Close()
	var ctx fasthttp.RequestCtx
	ctx.Request.SetRequestURI("/")
	ctx.Request.Header.SetHost("fixture.test")
	forwarder(addr)(&ctx)
	if ctx.Response.StatusCode() != 502 {
		t.Fatalf("got %d", ctx.Response.StatusCode())
	}
}

// TestConcurrentResponses detects a pooled response leaking data from another client.
func TestConcurrentResponses(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Request-ID", r.URL.Query().Get("id"))
		io.WriteString(w, r.URL.Path)
	}))
	defer backend.Close()
	auth := httptest.NewTLSServer(http.NotFoundHandler())
	defer auth.Close()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := fasthttp.Server{Handler: forwarder(backend.Listener.Addr().String())}
	done := make(chan error, 1)
	go func() { done <- server.Serve(tls.NewListener(listener, auth.TLS.Clone())) }()
	client := &http.Client{Transport: auth.Client().Transport, Timeout: 10 * time.Second}
	defer func() { client.CloseIdleConnections(); listener.Close(); <-done }()
	var wg sync.WaitGroup
	for i := range 32 {
		wg.Go(func() {
			for j := range 32 {
				id := fmt.Sprintf("%d-%d", i, j)
				path := "/" + id + string(bytes.Repeat([]byte("x"), (i*31+j)%700))
				resp, err := client.Get("https://" + listener.Addr().String() + path + "?id=" + id)
				if err != nil {
					t.Error(err)
					return
				}
				body, err := io.ReadAll(resp.Body)
				resp.Body.Close()
				if err != nil || resp.StatusCode != 200 || string(body) != path || resp.Header.Get("X-Request-ID") != id {
					t.Errorf("response mismatch for %s: %v", id, err)
					return
				}
			}
		})
	}
	wg.Wait()
}
