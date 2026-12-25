package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/goforj/ingress/internal/transport"
)

type binding struct {
	socket   io.Closer
	upstream atomic.Pointer[string]
	udp      *transport.UDP
	shard    *binding
	cancel   context.CancelFunc
}

type ports struct {
	active  map[string]*binding
	workers sync.WaitGroup
	stopped bool
}

// bind reserves a socket without serving requests until the entire update succeeds.
func bind(key string) (*binding, error) {
	proto, port, _ := strings.Cut(key, ":")
	if proto == "tcp" {
		l, err := net.Listen("tcp4", ":"+port)
		if err != nil {
			return nil, err
		}
		return &binding{socket: l}, nil
	}
	c, err := listenUDP(":" + port)
	if err != nil {
		return nil, err
	}
	b := &binding{socket: c, udp: transport.NewUDP(c)}
	if udpShards > 1 {
		extra, err := listenUDP(c.LocalAddr().String())
		if err != nil {
			c.Close()
			return nil, err
		}
		b.shard = &binding{socket: extra, udp: transport.NewUDP(extra)}
	}
	return b, nil
}

// apply binds new listeners first so a busy port cannot take down existing routes.
func (p *ports) apply(want map[string]string) error {
	if p.stopped {
		return errors.New("ingress is draining")
	}
	next := make(map[string]*binding, len(want))
	for key := range want {
		if b := p.active[key]; b != nil {
			next[key] = b
			continue
		}
		b, err := bind(key)
		if err != nil {
			for k, v := range next {
				if p.active[k] == nil {
					v.close()
				}
			}
			return fmt.Errorf("listen %s: %w", key, err)
		}
		next[key] = b
	}
	for key, b := range next {
		b.set(want[key])
		if p.active[key] == nil {
			p.workers.Go(func() { b.serve(&p.workers) })
		}
	}
	for key, b := range p.active {
		if next[key] == nil {
			b.close()
		}
	}
	p.active = next
	return nil
}

// set leaves established TCP streams intact and invalidates UDP associations on upstream changes.
func (b *binding) set(target string) {
	if old := b.upstream.Load(); old != nil && *old == target {
		return
	}
	b.upstream.Store(&target)
	if b.udp == nil {
		return
	}
	if b.cancel != nil {
		b.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	b.cancel = func() { cancel(); <-done }
	b.refresh(ctx, target)
	go func() {
		defer close(done)
		tick := time.NewTicker(2 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				b.refresh(ctx, target)
			}
		}
	}()
}

// refresh uses the same address for both receive queues even with round-robin DNS.
func (b *binding) refresh(ctx context.Context, target string) {
	dst := resolve(ctx, target)
	b.udp.Update(dst)
	if b.shard != nil {
		b.shard.udp.Update(dst)
	}
}

// resolve refreshes Docker aliases even when a container changes IP without a route update.
func resolve(ctx context.Context, target string) netip.AddrPort {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	host, port, _ := net.SplitHostPort(target)
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", host)
	if err != nil || len(ips) == 0 {
		return netip.AddrPort{}
	}
	n, _ := strconv.Atoi(port)
	return netip.AddrPortFrom(ips[0].Unmap(), uint16(n))
}

// serve counts accepted connections separately so removing a listener never aborts a stream.
func (b *binding) serve(workers *sync.WaitGroup) {
	if b.shard != nil {
		workers.Go(func() { b.shard.serve(workers) })
	}
	if b.udp != nil {
		for {
			err := b.udp.Serve()
			if errors.Is(err, net.ErrClosed) {
				return
			}
			log.Printf("receive on %s: %v", b.socket.(*net.UDPConn).LocalAddr(), err)
			time.Sleep(100 * time.Millisecond)
		}
	}
	l := b.socket.(*net.TCPListener)
	for {
		c, err := l.AcceptTCP()
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			log.Printf("accept on %s: %v", l.Addr(), err)
			time.Sleep(100 * time.Millisecond)
			continue
		}
		target := *b.upstream.Load()
		workers.Go(func() { transport.Tunnel(c, target) })
	}
}

// close releases only the public socket and its UDP associations.
func (b *binding) close() {
	if b.cancel != nil {
		b.cancel()
	}
	if b.shard != nil {
		b.shard.close()
	}
	b.socket.Close()
}

// drain closes listeners before waiting within the HTTP server's shutdown budget.
func (e *edge) drain(ctx context.Context) {
	e.reload.Lock()
	e.ports.apply(nil)
	e.ports.stopped = true
	e.reload.Unlock()
	done := make(chan struct{})
	go func() { e.ports.workers.Wait(); close(done) }()
	select {
	case <-done:
	case <-ctx.Done():
	}
}
