package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/crypto/acme"
	"golang.org/x/crypto/acme/autocert"
)

// native selects the Go image without changing the management command protocol.
func native() bool { return os.Getenv("INGRESS_ENGINE") == "go" }

type snapshot struct {
	version string
	hosts   map[string]*httputil.ReverseProxy
}

type edge struct {
	ports   ports
	current atomic.Pointer[snapshot]
	reload  sync.Mutex
}

type buffers struct{ pool sync.Pool }

// Get borrows memory only while a response is being copied.
func (b *buffers) Get() []byte {
	if v := b.pool.Get(); v != nil {
		return *v.(*[]byte)
	}
	return make([]byte, 32<<10)
}

// Put lets short requests share the same copy buffers as large transfers.
func (b *buffers) Put(p []byte) { b.pool.Put(&p) }

// publish swaps a validated route set without interrupting in-flight responses.
func (e *edge) publish(routes []route) error {
	_, version, err := render(routes)
	if err != nil {
		return err
	}
	next := &snapshot{version: version, hosts: make(map[string]*httputil.ReverseProxy, len(routes))}
	pool := new(buffers)
	listeners := make(map[string]string)
	for _, r := range routes {
		if r.Listen != "" {
			listeners[r.Listen] = r.Upstream
			continue
		}
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.Proxy = nil
		transport.MaxIdleConnsPerHost = 128
		transport.MaxIdleConns = 128
		transport.IdleConnTimeout = 30 * time.Second
		transport.ResponseHeaderTimeout = 5 * time.Minute
		target := &url.URL{Scheme: "http", Host: r.Upstream}
		next.hosts[r.Domain] = &httputil.ReverseProxy{Transport: transport, BufferPool: pool, Rewrite: func(p *httputil.ProxyRequest) {
			p.SetURL(target)
			p.Out.Host = r.Domain
			ip, _, _ := net.SplitHostPort(p.In.RemoteAddr)
			h := p.Out.Header
			h.Set("X-Real-IP", ip)
			h.Set("X-Forwarded-For", ip)
			h.Set("X-Forwarded-Host", r.Domain)
			h.Set("X-Forwarded-Port", "443")
			h.Set("X-Forwarded-Proto", "https")
		}}
	}
	if err := e.ports.apply(listeners); err != nil {
		return err
	}
	if old := e.current.Swap(next); old != nil {
		for _, proxy := range old.hosts {
			proxy.Transport.(*http.Transport).CloseIdleConnections()
		}
	}
	return nil
}

// hostName normalizes an optional port before comparing Host with the TLS name.
func hostName(name string) string {
	if host, _, err := net.SplitHostPort(name); err == nil {
		name = host
	}
	return strings.ToLower(strings.TrimSuffix(name, "."))
}

// allow limits certificate issuance and cached certificate use to current routes.
func (e *edge) allow(_ context.Context, host string) error {
	if e.current.Load().hosts[hostName(host)] == nil {
		return errors.New("unregistered domain")
	}
	return nil
}

// ServeHTTP checks every request, including requests on connections opened before a reload.
func (e *edge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host := hostName(r.Host)
	if r.TLS != nil && hostName(r.TLS.ServerName) != host {
		w.WriteHeader(http.StatusMisdirectedRequest)
		return
	}
	proxy := e.current.Load().hosts[host]
	if proxy == nil {
		http.NotFound(w, r)
		return
	}
	if r.TLS == nil {
		http.Redirect(w, r, "https://"+host+r.URL.RequestURI(), http.StatusPermanentRedirect)
		return
	}
	proxy.ServeHTTP(w, r)
}

// control acknowledges a snapshot only after the new routing table is visible.
func (e *edge) control(w http.ResponseWriter, r *http.Request) {
	if r.Method == "POST" && r.URL.Path == "/reload" {
		e.reload.Lock()
		defer e.reload.Unlock()
		routes, err := readRoutes(false)
		if err == nil {
			err = e.publish(routes)
		}
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
	} else if r.Method != "GET" || r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	io.WriteString(w, e.current.Load().version)
}

// certificates uses a separate cache for each issuer and checks ownership before every handshake.
func (e *edge) certificates() (*tls.Config, http.Handler, error) {
	directory, err := issuer()
	if err != nil {
		return nil, nil, err
	}
	client := &acme.Client{DirectoryURL: directory}
	if pem, err := os.ReadFile("/etc/ingress/ca.pem"); err == nil {
		roots := x509.NewCertPool()
		if !roots.AppendCertsFromPEM(pem) {
			return nil, nil, errors.New("invalid private CA")
		}
		client.HTTPClient = &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}}, Timeout: 30 * time.Second}
	} else if !os.IsNotExist(err) {
		return nil, nil, err
	}
	manager := &autocert.Manager{Client: client, Prompt: autocert.AcceptTOS, Cache: autocert.DirCache("/data/go-acme/" + url.PathEscape(directory)), HostPolicy: e.allow}
	cfg := manager.TLSConfig()
	cfg.GetCertificate = func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
		if err := e.allow(hello.Context(), hello.ServerName); err != nil {
			return nil, err
		}
		return manager.GetCertificate(hello)
	}
	return cfg, manager.HTTPHandler(e), nil
}

// serveNative keeps certificate renewal independent of route changes.
func serveNative(routes []route) error {
	e := new(edge)
	if err := e.publish(routes); err != nil {
		return err
	}
	cfg, plain, err := e.certificates()
	if err != nil {
		return err
	}
	servers := []*http.Server{
		{Addr: ":80", Handler: plain},
		{Addr: ":443", Handler: e, TLSConfig: cfg},
		{Addr: "127.0.0.1:18081", Handler: http.HandlerFunc(e.control)},
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT, syscall.SIGQUIT)
	defer stop()
	return e.runServers(ctx, servers)
}

// runServers stops accepting traffic on every listener before waiting for active requests.
func (e *edge) runServers(ctx context.Context, servers []*http.Server) error {
	failures := make(chan error, len(servers))
	for _, s := range servers {
		s.ReadHeaderTimeout = 10 * time.Second
		s.IdleTimeout = time.Minute
		go func() {
			if s.TLSConfig != nil {
				failures <- s.ListenAndServeTLS("", "")
			} else {
				failures <- s.ListenAndServe()
			}
		}()
	}
	var failure error
	select {
	case failure = <-failures:
	case <-ctx.Done():
	}
	drain, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	done := make(chan error, len(servers))
	for _, s := range servers {
		go func() { done <- s.Shutdown(drain) }()
	}
	e.drain(drain)
	for range servers {
		failure = errors.Join(failure, <-done)
	}
	return failure
}

// reloadNative uses only the loopback management listener and verifies the applied version.
func reloadNative(version string) error {
	client := http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	resp, err := client.Post("http://127.0.0.1:18081/reload", "", nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 512))
	if err != nil {
		return err
	}
	if resp.StatusCode != 200 || len(body) != 64 || (version != "" && string(body) != version) {
		return fmt.Errorf("reload ingress: %s", body)
	}
	return nil
}
