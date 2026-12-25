// Package transport relays TCP streams and UDP datagrams for native ingress and the lab.
package transport

import (
	"errors"
	"net"
	"net/netip"
	"sync"
	"time"
)

const maxSessions = 1024
const idle = 5 * time.Second

type session struct {
	conn *net.UDPConn
	last time.Time
}

// NewUDP keeps each listener's clients isolated even when two ports share a backend.
func NewUDP(front *net.UDPConn) *UDP {
	return &UDP{front: front, clients: make(map[netip.AddrPort]*session)}
}

// UDP owns one bounded set of client associations.
type UDP struct {
	target  netip.AddrPort
	front   *net.UDPConn
	mu      sync.Mutex
	clients map[netip.AddrPort]*session
}

// Update invalidates old UDP associations when Docker DNS publishes a replacement.
func (r *UDP) Update(dst netip.AddrPort) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.target == dst {
		return
	}
	r.target = dst
	for src, s := range r.clients {
		delete(r.clients, src)
		s.conn.Close()
	}
}

// Tunnel preserves TCP half-closes so a final response can outlive the request.
func Tunnel(client *net.TCPConn, dst string) {
	defer client.Close()
	conn, err := net.DialTimeout("tcp4", dst, 3*time.Second)
	if err != nil {
		return
	}

	server := conn.(*net.TCPConn)
	defer server.Close()
	done := make(chan struct{})
	copyHalf := func(to, from *net.TCPConn) {
		if err := copyStream(to, from); err != nil {
			to.Close()
			from.Close()
			return
		}
		to.CloseWrite()
		// Bound the wait for a peer that never finishes its half of the stream.
		to.SetReadDeadline(time.Now().Add(5 * time.Minute))
	}
	go func() { copyHalf(server, client); close(done) }()
	copyHalf(client, server)
	<-done
}

// replies dedicates one connected socket to each client to preserve response ownership.
func (r *UDP) replies(src netip.AddrPort, s *session) {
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
				_, err = r.front.WriteToUDPAddrPort(buf[:n], src)
			}
			r.mu.Unlock()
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
func (r *UDP) send(src netip.AddrPort, b []byte) {
	r.mu.Lock()
	s := r.clients[src]
	if s == nil {
		if !r.target.IsValid() || len(r.clients) >= maxSessions {
			r.mu.Unlock()
			return
		}
		c, err := net.DialUDP("udp4", nil, net.UDPAddrFromAddrPort(r.target))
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

// Serve forwards complete datagrams with no user-space queue.
func (r *UDP) Serve() error {
	buf := make([]byte, 65535)
	for {
		n, src, err := r.front.ReadFromUDPAddrPort(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				r.Update(netip.AddrPort{})
			}
			return err
		}
		r.send(src, buf[:n])
	}
}
