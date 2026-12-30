//go:build integration

package main

import (
	"bufio"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

// TestSharedKeepAlive reuses more client sockets than one origin pool holds.
// A route swap must take effect on every connection without reconnecting.
func TestSharedKeepAlive(t *testing.T) {
	e, addr, cfg, _ := testTLSEdge(t)
	const clients = 3072
	conns := make([]*tls.Conn, clients)
	defer func() {
		for _, c := range conns {
			if c != nil {
				c.Close()
			}
		}
	}()
	for _, version := range []string{"old", "new"} {
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, version)
		}))
		defer upstream.Close()
		publishFixture(t, e, version, upstream.Listener.Addr().String())
		var wg sync.WaitGroup
		const workers = 24
		for worker := range workers {
			wg.Go(func() {
				for i := worker; i < clients; i += workers {
					if version == "old" {
						c, err := tls.Dial("tcp", addr, cfg)
						if err != nil {
							t.Errorf("connect %d: %v", i, err)
							return
						}
						conns[i] = c
					}
					if err := checkKeepAlive(conns[i], version); err != nil {
						t.Errorf("connection %d to %s: %v", i, version, err)
						return
					}
				}
			})
		}
		wg.Wait()
		if t.Failed() {
			return
		}
	}
}

// checkKeepAlive sends a single request on a specific socket so retries cannot hide reconnects.
func checkKeepAlive(c *tls.Conn, want string) error {
	if err := c.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		return err
	}
	if _, err := io.WriteString(c, "GET / HTTP/1.1\r\nHost: example.com\r\n\r\n"); err != nil {
		return err
	}
	res, err := http.ReadResponse(bufio.NewReader(c), nil)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err == nil && (res.StatusCode != http.StatusOK || string(data) != want) {
		return fmt.Errorf("received %s with body %q", res.Status, data)
	}
	return err
}
