package main

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestHTTPCompatibility checks application-visible bytes across both negotiated protocols.
func TestHTTPCompatibility(t *testing.T) {
	e, addr, cfg, _ := testTLSEdge(t)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			return
		}
		w.Header().Set("X-Method", r.Method)
		w.Header().Set("X-Request-Trailer", r.Trailer.Get("X-Receipt"))
		w.Header().Set("X-Token", r.Header.Get("X-Token"))
		if r.URL.Path == "/reply" {
			w.Header().Set("X-Big", strings.Repeat("z", 12<<10))
		}
		if r.URL.Path == "/trailers" || r.URL.Path == "/download" {
			w.Header().Set("Trailer", "X-Checksum")
			w.WriteHeader(http.StatusOK)
			w.(http.Flusher).Flush()
			w.Header().Set("X-Checksum", "verified")
			w.Header().Add("X-Checksum", "second")
		}
		w.Write(data)
	}))
	defer upstream.Close()
	publishFixture(t, e, "shop", upstream.Listener.Addr().String())
	form := "--example\r\nContent-Disposition: form-data; name=\"attachment\"; filename=\"a.txt\"\r\nContent-Type: text/plain\r\n\r\nfirst\r\n--example\r\nContent-Disposition: form-data; name=\"name\"\r\nX-Field: keep\r\n\r\nsecond\r\n--example--\r\n"
	for _, proto := range []int{1, 2} {
		c := &http.Client{Transport: &http.Transport{TLSClientConfig: cfg.Clone(), ForceAttemptHTTP2: proto == 2}, Timeout: 4 * time.Second}
		defer c.CloseIdleConnections()
		for _, test := range []struct{ method, path, body string }{
			{"PROPFIND", "/webdav", "<propfind/>"},
			{"MKCOL", "/collection", ""},
			{"POST", "/multipart", form},
			{"POST", "/trailers", "hello"},
			{"GET", "/reply", ""},
			{"GET", "/download", ""},
			{"PUT", "/large", strings.Repeat("x", 128<<10)},
			{"GET", "/token", ""},
		} {
			t.Run("HTTP"+strconv.Itoa(proto)+test.path, func(t *testing.T) {
				req, err := http.NewRequest(test.method, "https://"+addr+test.path, strings.NewReader(test.body))
				if err != nil {
					t.Fatal(err)
				}
				req.Host = "example.com"
				if test.path == "/multipart" {
					req.Header.Set("Content-Type", "multipart/form-data; boundary=example")
				}
				if test.path == "/token" {
					req.Header.Set("X-Token", strings.Repeat("x", 12<<10))
				}
				if test.path == "/trailers" {
					req.ContentLength = -1
					req.Trailer = http.Header{"X-Receipt": {"received"}}
				}
				res, err := c.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				defer res.Body.Close()
				got, err := io.ReadAll(res.Body)
				if err != nil || res.ProtoMajor != proto || res.StatusCode != 200 || res.Header.Get("X-Method") != test.method || !bytes.Equal(got, []byte(test.body)) {
					t.Fatalf("%s %s got %s, method %q, %d bytes, %v", test.method, res.Proto, res.Status, res.Header.Get("X-Method"), len(got), err)
				}
				if test.path == "/trailers" && res.Header.Get("X-Request-Trailer") != "received" {
					t.Errorf("request trailer %q", res.Header.Get("X-Request-Trailer"))
				}
				if (test.path == "/trailers" || test.path == "/download") && !slices.Equal(res.Trailer.Values("X-Checksum"), []string{"verified", "second"}) {
					t.Errorf("response trailers %q", res.Trailer.Values("X-Checksum"))
				}
				if test.path == "/reply" && len(res.Header.Get("X-Big")) != 12<<10 {
					t.Fatal("large response header lost")
				}
				if req.Header.Get("X-Token") != res.Header.Get("X-Token") {
					t.Fatal("request token lost")
				}
			})
		}
	}
}

// TestUploadRejectedEarly verifies the client can stop sending when the app rejects the upload.
func TestUploadRejectedEarly(t *testing.T) {
	e, addr, cfg, _ := testTLSEdge(t)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Connection", "close")
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		w.(http.Flusher).Flush()
	}))
	defer upstream.Close()
	publishFixture(t, e, "origin", upstream.Listener.Addr().String())
	c, err := tls.Dial("tcp", addr, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err = io.WriteString(c, "PUT /upload HTTP/1.1\r\nHost: example.com\r\nContent-Length: 16777216\r\n\r\n"+"x"); err != nil {
		t.Fatal(err)
	}
	resp, err := http.ReadResponse(bufio.NewReader(c), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatal(resp.Status)
	}
}

// TestUploadStreamResponse makes sure the proxy does not buffer the entire result of an upload.
func TestUploadStreamResponse(t *testing.T) {
	e, addr, cfg, _ := testTLSEdge(t)
	finish := make(chan struct{})
	data := strings.Repeat("y", 128<<10)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			t.Error(err)
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		io.WriteString(w, data[:1024])
		w.(http.Flusher).Flush()
		<-finish
		io.WriteString(w, data[1024:])
	}))
	defer upstream.Close()
	release := sync.OnceFunc(func() { close(finish) })
	defer release()
	publishFixture(t, e, "old", upstream.Listener.Addr().String())
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: cfg}, Timeout: 3 * time.Second}
	defer client.CloseIdleConnections()
	req, err := http.NewRequest("POST", "https://"+addr+"/upload", strings.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "example.com"
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	first := make([]byte, 1024)
	if _, err := io.ReadFull(res.Body, first); err != nil || string(first) != data[:1024] {
		t.Fatalf("first chunk: %v", err)
	}
	publishFixture(t, e, "new", upstream.Listener.Addr().String())
	if e.drained("example.com") {
		t.Fatal("upload route drained before its response")
	}
	release()
	if rest, err := io.ReadAll(res.Body); err != nil || string(rest) != data[1024:] {
		t.Fatalf("last %d bytes: %v", len(rest), err)
	}
}

// TestConnectRejected keeps the proxy from exposing a tunnel on either negotiated protocol.
func TestConnectRejected(t *testing.T) {
	e, addr, cfg, _ := testTLSEdge(t)
	publishFixture(t, e, "shop", "127.0.0.1:1")
	for _, h2 := range []bool{false, true} {
		c := &http.Client{Transport: &http.Transport{TLSClientConfig: cfg.Clone(), ForceAttemptHTTP2: h2}, Timeout: 3 * time.Second}
		defer c.CloseIdleConnections()
		req, err := http.NewRequest(http.MethodConnect, "https://"+addr, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = "example.com"
		res, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusMethodNotAllowed || (res.ProtoMajor == 2) != h2 {
			t.Fatalf("h2=%t got %s %s", h2, res.Proto, res.Status)
		}
	}
}

// TestDownloadDisconnect checks that a closed client releases a stream on a retired route.
func TestDownloadDisconnect(t *testing.T) {
	e, addr, cfg, _ := testTLSEdge(t)
	stopped := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(stopped)
		chunk := make([]byte, 32<<10)
		for {
			if _, err := w.Write(chunk); err != nil {
				return
			}
			w.(http.Flusher).Flush()
		}
	}))
	defer upstream.Close()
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
	publishFixture(t, e, "new", upstream.Listener.Addr().String())
	if e.drained("example.com") {
		t.Fatal("active stream was already drained")
	}
	res.Body.Close()
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("client disconnect left the upstream streaming")
	}
	deadline := time.Now().Add(time.Second)
	for !e.drained("example.com") {
		if time.Now().After(deadline) {
			t.Fatal("closed stream retained the old route")
		}
		time.Sleep(time.Millisecond)
	}
}
