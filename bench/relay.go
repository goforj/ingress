package main

import (
	"context"
	"io"
	"log"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"
)

const maxSessions = 1024
const idle = 5 * time.Second

type session struct {
	conn *net.UDPConn
	last time.Time
}

type relay struct {
	target  atomic.Pointer[netip.AddrPort]
	front   *net.UDPConn
	mu      sync.Mutex
	clients map[netip.AddrPort]*session
}

// update invalidates old UDP associations when Docker DNS publishes a replacement.
func (r *relay) update(dst netip.AddrPort) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if old := r.target.Load(); old != nil && *old == dst {
		return
	}
	r.target.Store(&dst)
	for src, s := range r.clients {
		delete(r.clients, src)
		s.conn.Close()
	}
}

// tunnel preserves TCP half-closes so a final response can outlive the request.
func tunnel(client *net.TCPConn, dst netip.AddrPort) {
	defer client.Close()
	d := net.Dialer{Timeout: 2 * time.Second}
	server, err := d.DialTCP(context.Background(), "tcp4", netip.AddrPort{}, dst)
	if err != nil {
		return
	}

	defer server.Close()
	done := make(chan struct{})
	copyHalf := func(to, from *net.TCPConn) {
		if _, err := io.Copy(to, from); err != nil {
			to.Close()
			from.Close()
			return
		}
		to.CloseWrite()
	}
	go func() { copyHalf(server, client); close(done) }()
	copyHalf(client, server)
	<-done
}

// replies dedicates one connected socket to each client to preserve response ownership.
func (r *relay) replies(src netip.AddrPort, s *session) {
	defer func() {
		r.mu.Lock()
		if r.clients[src] == s {
			delete(r.clients, src)
		}
		r.mu.Unlock()
		s.conn.Close()
	}()
	reader, err := newReader(s.conn)
	if err != nil {
		return
	}
	deadline := time.Now().Add(idle)
	for {
		if err := s.conn.SetReadDeadline(deadline); err != nil {
			return
		}
		for {
			buf, n, err := reader.receive()
			if err != nil {
				if e, ok := err.(net.Error); !ok || !e.Timeout() {
					return
				}
				r.mu.Lock()
				deadline = s.last.Add(idle)
				expired := !deadline.After(time.Now())
				if expired && r.clients[src] == s {
					delete(r.clients, src)
				}
				r.mu.Unlock()
				if expired {
					return
				}
				break
			}
			r.mu.Lock()
			valid := r.clients[src] == s
			if valid {
				s.last = time.Now()
			}
			r.mu.Unlock()
			if valid {
				_, err = r.front.WriteToUDPAddrPort(buf[:n], src)
			}
			repliesPool.Put(buf)
			if !valid || err != nil {
				return
			}
		}
	}
}

type datagram [65535]byte

var repliesPool = sync.Pool{New: func() any { return new(datagram) }}

// send bounds per-client sockets and never queues a packet for a previous backend.
func (r *relay) send(src netip.AddrPort, b []byte) {
	r.mu.Lock()
	s := r.clients[src]
	if s == nil {
		if len(r.clients) >= maxSessions {
			r.mu.Unlock()
			return
		}
		c, err := net.DialUDP("udp4", nil, net.UDPAddrFromAddrPort(*r.target.Load()))
		if err != nil {
			r.mu.Unlock()
			return
		}
		s = &session{conn: c}
		r.clients[src] = s
		go r.replies(src, s)
	}
	s.last = time.Now()
	r.mu.Unlock()
	s.conn.Write(b)
}

// serveUDP forwards complete datagrams with no user-space queue.
func (r *relay) serveUDP() error {
	buf := make([]byte, 65535)
	for {
		n, src, err := r.front.ReadFromUDPAddrPort(buf)
		if err != nil {
			return err
		}
		r.send(src, buf[:n])
	}
}

// echoUDP keeps the backend receive capacity equal for both proxies.
func echoUDP() {
	for range 2 {
		conn := listenShard(":7000")
		go func() {
			buf := make([]byte, 65535)
			for {
				n, src, err := conn.ReadFromUDPAddrPort(buf)
				if err != nil {
					log.Fatal(err)
				}
				if _, err := conn.WriteToUDPAddrPort(buf[:n], src); err != nil {
					log.Fatal(err)
				}
			}
		}()
	}
}

// serveTransport uses two receive queues to match the NGINX worker count.
func serveTransport() {
	endpoint, err := net.ResolveUDPAddr("udp4", "backend:7000")
	if err != nil {
		log.Fatal(err)
	}
	for range 2 {
		r := &relay{front: listenShard(":9000"), clients: make(map[netip.AddrPort]*session)}
		r.update(endpoint.AddrPort())
		go func() { log.Fatal(r.serveUDP()) }()
	}
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{Port: 9000})
	if err != nil {
		log.Fatal(err)
	}
	for {
		c, err := listener.AcceptTCP()
		if err != nil {
			log.Fatal(err)
		}
		go tunnel(c, endpoint.AddrPort())
	}
}
