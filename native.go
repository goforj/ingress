package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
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
)

type backend struct {
	*httputil.ReverseProxy
	pool     routePool
	upstream string
	active   atomic.Int64
}

type snapshot struct {
	version string
	hosts   map[string]*backend
	sites   map[string]*siteTLS
}

type edge struct {
	certs    *certificates
	retiring map[string][]*backend
	ports    ports
	current  atomic.Pointer[snapshot]
	reload   sync.Mutex
}

type copyBlock [32 << 10]byte

type buffers struct{ pool sync.Pool }

// Get borrows memory only while a response is being copied.
func (b *buffers) Get() []byte {
	if v := b.pool.Get(); v != nil {
		return v.(*copyBlock)[:]
	}
	return new(copyBlock)[:]
}

// Put stores the backing array pointer so the slice header stays on the stack.
func (b *buffers) Put(p []byte) { b.pool.Put((*copyBlock)(p)) }

// publish swaps a validated route set without interrupting in-flight responses.
func (e *edge) publish(routes []route) error {
	_, version, err := render(routes)
	if err != nil {
		return err
	}
	next := &snapshot{version: version, hosts: make(map[string]*backend, len(routes))}
	prev := e.current.Load()
	pool := new(buffers)
	listeners := make(map[string]string)
	for _, r := range routes {
		if r.Listen != "" {
			listeners[r.Listen] = r.Upstream
			continue
		}
		if prev != nil {
			if old := prev.hosts[r.Domain]; old != nil && old.upstream == r.Upstream {
				next.hosts[r.Domain] = old
				continue
			}
		}
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.Proxy = nil
		transport.DisableCompression = true
		transport.MaxIdleConnsPerHost = 128
		transport.MaxIdleConns = 128
		transport.IdleConnTimeout = 30 * time.Second
		transport.ResponseHeaderTimeout = 5 * time.Minute
		target := &url.URL{Scheme: "http", Host: r.Upstream}
		proxy := &backend{upstream: r.Upstream}
		proxy.pool = newRoutePool(r.Upstream, func() { e.release(r.Domain, proxy) })
		proxy.ReverseProxy = &httputil.ReverseProxy{Transport: transport, BufferPool: pool, Rewrite: func(p *httputil.ProxyRequest) {
			p.SetURL(target)
			p.Out.Host = r.Domain
			// ReverseProxy clones the request before the server fills trailer values at EOF.
			p.Out.Trailer = p.In.Trailer
			ip, _, _ := net.SplitHostPort(p.In.RemoteAddr)
			h := p.Out.Header
			// Keep each header independently appendable with one allocation per request.
			values := [5]string{ip, ip, r.Domain, "443", "https"}
			h["X-Real-Ip"] = values[0:1:1]
			h["X-Forwarded-For"] = values[1:2:2]
			h["X-Forwarded-Host"] = values[2:3:3]
			h["X-Forwarded-Port"] = values[3:4:4]
			h["X-Forwarded-Proto"] = values[4:5:5]
		}}
		next.hosts[r.Domain] = proxy
	}
	var previous map[string]*siteTLS
	if prev != nil {
		previous = prev.sites
	}
	if e.certs != nil {
		next.sites, err = e.certs.prepare(e.certs.policy, next.hosts, previous)
		if err != nil {
			return err
		}
	}
	if err := e.ports.apply(listeners); err != nil {
		return err
	}
	e.current.Store(next)
	if e.certs != nil {
		e.certs.activate(previous, next.sites)
	}
	if prev != nil {
		for host, proxy := range prev.hosts {
			if proxy == next.hosts[host] {
				continue
			}
			if proxy.active.Load() > 0 {
				if e.retiring == nil {
					e.retiring = make(map[string][]*backend)
				}
				e.retiring[host] = append(e.retiring[host], proxy)
			}
			proxy.closeIdle()
		}
	}
	return nil
}

// hostName normalizes an optional port before comparing Host with the TLS name.
func hostName(name string) string {
	if strings.Contains(name, ":") {
		if host, _, err := net.SplitHostPort(name); err == nil {
			name = host
		}
	}
	return strings.ToLower(strings.TrimSuffix(name, "."))
}

// ServeHTTP checks every request, including requests on connections opened before a reload.
func (e *edge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host := hostName(r.Host)
	if r.TLS != nil && hostName(r.TLS.ServerName) != host {
		w.WriteHeader(http.StatusMisdirectedRequest)
		return
	}
	if r.Method == http.MethodConnect {
		http.Error(w, "unsupported method", http.StatusMethodNotAllowed)
		return
	}
	proxy := e.acquire(host)
	if proxy == nil {
		http.NotFound(w, r)
		return
	}
	defer e.release(host, proxy)
	if r.TLS == nil {
		http.Redirect(w, r, "https://"+host+r.URL.RequestURI(), http.StatusPermanentRedirect)
		return
	}
	proxy.ServeHTTP(w, r)
}

// closeIdle retires outbound pools after reload and after the final in-flight response.
func (p *backend) closeIdle() {
	p.Transport.(*http.Transport).CloseIdleConnections()
	p.pool.closeIdle()
}

// acquire rechecks ownership after taking the reference so a reload cannot miss an active request.
func (e *edge) acquire(host string) *backend {
	for {
		p := e.current.Load().hosts[host]
		if p == nil {
			return nil
		}
		p.active.Add(1)
		if e.current.Load().hosts[host] == p {
			return p
		}
		e.release(host, p)
	}
}

// release prunes a retired route even if its deploy client exited before requesting a drain.
func (e *edge) release(host string, p *backend) {
	if p.active.Add(-1) == 0 && e.current.Load().hosts[host] != p {
		p.closeIdle()
		e.drained(host)
	}
}

// drained forgets retired upstreams once the last response has been forwarded.
func (e *edge) drained(host string) bool {
	e.reload.Lock()
	defer e.reload.Unlock()
	list := e.retiring[host]
	kept := list[:0]
	for _, p := range list {
		if p.active.Load() != 0 {
			kept = append(kept, p)
		}
	}
	if len(kept) == 0 {
		delete(e.retiring, host)
		return true
	}
	clear(list[len(kept):])
	e.retiring[host] = kept
	return false
}

// control acknowledges a snapshot only after the new routing table is visible.
func (e *edge) control(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" && r.URL.Path == "/drain" {
		host := r.URL.Query().Get("domain")
		if !domain(host) {
			http.Error(w, "invalid domain", 400)
			return
		}
		if !e.drained(host) {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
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

// serveNative keeps certificate renewal independent of route changes.
func serveNative(routes []route) error {
	e := new(edge)
	certs, err := e.newCertificates(policyPath, "/data", "/etc/ingress/ca.pem")
	if err != nil {
		return err
	}
	e.certs = certs
	defer certs.cache.Stop()
	if err := e.publish(routes); err != nil {
		return err
	}
	servers := []*http.Server{
		{Addr: ":80", Handler: http.HandlerFunc(e.servePlain)},
		{Addr: ":443", Handler: e, TLSConfig: e.tlsConfig()},
		{Addr: "127.0.0.1:18081", Handler: http.HandlerFunc(e.control)},
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT, syscall.SIGQUIT)
	defer stop()
	return e.runServers(ctx, servers)
}

// runServers stops accepting traffic on every listener before waiting for active requests.
func (e *edge) runServers(ctx context.Context, servers []*http.Server) error {
	type service struct {
		listener net.Listener
		start    func(net.Listener) error
		stop     func(context.Context) error
	}
	services := make([]service, 0, len(servers))
	for _, s := range servers {
		s.ReadHeaderTimeout = 10 * time.Second
		s.IdleTimeout = time.Minute
		svc := service{start: s.Serve, stop: s.Shutdown}
		var err error
		if s.Addr == ":80" {
			svc.start, svc.stop = e.redirectService(s)
		} else if s.TLSConfig != nil {
			svc.start, svc.stop, err = e.tlsService(s)
			if err != nil {
				e.drain(ctx)
				return err
			}
		}
		svc.listener, err = net.Listen("tcp", s.Addr)
		if err != nil {
			e.drain(ctx)
			return err
		}
		defer svc.listener.Close()
		services = append(services, svc)
	}
	var reload chan os.Signal
	if e.certs != nil {
		// Reserve both public ports before CertMagic tries to start its own challenge listeners.
		reload = make(chan os.Signal, 1)
		signal.Notify(reload, syscall.SIGHUP)
		defer signal.Stop(reload)
		e.certs.jobs = make(map[string]context.CancelFunc)
		e.certs.activate(nil, e.current.Load().sites)
		defer func() { e.certs.activate(e.current.Load().sites, nil) }()
	}
	failures := make(chan error, len(services))
	for _, svc := range services {
		go func() { failures <- svc.start(svc.listener) }()
	}
	var failure error
running:
	for {
		select {
		case failure = <-failures:
			break running
		case <-ctx.Done():
			break running
		case <-reload:
			if err := e.reloadTLS(policyPath); err != nil {
				log.Printf("TLS configuration rejected: %v", err)
			} else {
				log.Print("TLS configuration reloaded")
			}
		}
	}
	drain, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	done := make(chan error, len(servers))
	for _, svc := range services {
		go func() { done <- svc.stop(drain) }()
	}
	e.drain(drain)
	for range servers {
		failure = errors.Join(failure, <-done)
	}
	return failure
}

// reload uses only the loopback management listener and verifies the applied version.
func reload(version string) error {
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

// waitNative leaves the old upstream running if requests outlive the handoff budget.
func waitNative(host string) error {
	if !domain(host) {
		return errors.New("drain requires a valid --domain, for example --domain shop.example.com")
	}
	c := http.Client{Timeout: time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := c.Get("http://127.0.0.1:18081/drain?domain=" + host)
		if err != nil {
			return err
		}
		resp.Body.Close()
		if resp.StatusCode == 204 {
			return nil
		}
		if resp.StatusCode != 202 {
			return fmt.Errorf("drain: %s", resp.Status)
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("requests still active on %s", host)
}
