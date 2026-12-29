package transport

import (
	"bytes"
	"io"
	"net"
	"net/netip"
	"runtime"
	"testing"
	"time"
)

// TestUDPReplacement keeps clients open while the relay changes targets.
func TestUDPReplacement(t *testing.T) {
	large := 32000
	if runtime.GOOS == "darwin" {
		large = 8192
	}
	listen := func() *net.UDPConn {
		c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		return c
	}
	r := UDP{front: listen(), clients: make(map[netip.AddrPort]*session)}
	clients := []*net.UDPConn{listen(), listen()}
	done := make(chan error, 1)
	go func() { done <- r.Serve() }()
	for _, server := range []*net.UDPConn{listen(), listen()} {
		r.Update(server.LocalAddr().(*net.UDPAddr).AddrPort())
		buf := make([]byte, 65535)
		for i := range 150 {
			client := clients[i%2]
			msg := bytes.Repeat([]byte{byte(i)}, []int{0, 64, 1500, large}[i%4])
			if _, err := client.WriteToUDP(msg, r.front.LocalAddr().(*net.UDPAddr)); err != nil {
				t.Fatal(err)
			}
			server.SetReadDeadline(time.Now().Add(time.Second))
			n, from, err := server.ReadFromUDP(buf)
			if err != nil || !bytes.Equal(buf[:n], msg) {
				t.Fatalf("forward packet=%d: %v", i, err)
			}
			if _, err := server.WriteToUDP(buf[:n], from); err != nil {
				t.Fatal(err)
			}
			client.SetReadDeadline(time.Now().Add(time.Second))
			n, _, err = client.ReadFromUDP(buf)
			if err != nil || !bytes.Equal(buf[:n], msg) {
				t.Fatalf("reply packet=%d: %v", i, err)
			}
		}
	}
	r.front.Close()
	<-done
	r.Update(r.front.LocalAddr().(*net.UDPAddr).AddrPort())
}

// TestHalfClose checks protocols where the backend replies only after request EOF.
func TestHalfClose(t *testing.T) {
	listen := func() *net.TCPListener {
		l, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { l.Close() })
		l.SetDeadline(time.Now().Add(2 * time.Second))
		return l
	}
	front, backend := listen(), listen()
	client, err := net.DialTCP("tcp4", nil, front.Addr().(*net.TCPAddr))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	client.SetDeadline(time.Now().Add(2 * time.Second))
	in, err := front.AcceptTCP()
	if err != nil {
		t.Fatal(err)
	}
	go Tunnel(in, backend.Addr().String())
	server, err := backend.AcceptTCP()
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	server.SetDeadline(time.Now().Add(2 * time.Second))
	payload := bytes.Repeat([]byte("payload"), 20000)
	for _, pair := range [][2]*net.TCPConn{{client, server}, {server, client}} {
		if _, err := pair[0].Write(payload); err != nil {
			t.Fatal(err)
		}
		if err := pair[0].CloseWrite(); err != nil {
			t.Fatal(err)
		}
		if got, err := io.ReadAll(pair[1]); err != nil || !bytes.Equal(got, payload) {
			t.Fatalf("got %d bytes, err %v", len(got), err)
		}
	}
}

// TestIdleSessionRecovery checks that quiet clients release resources and can return from the same address.
func TestIdleSessionRecovery(t *testing.T) {
	listen := func() *net.UDPConn {
		c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		return c
	}
	server, client := listen(), listen()
	r := UDP{front: listen(), clients: make(map[netip.AddrPort]*session)}
	r.Update(server.LocalAddr().(*net.UDPAddr).AddrPort())
	src := client.LocalAddr().(*net.UDPAddr).AddrPort()
	defer r.Update(src)
	for i := 0; i < 2; i++ {
		r.send(src, []byte{byte(i)})
		var data [1]byte
		server.SetReadDeadline(time.Now().Add(time.Second))
		n, peer, err := server.ReadFromUDP(data[:])
		if err != nil || n != 1 || data[0] != byte(i) {
			t.Fatalf("upstream %d: %v", i, err)
		}
		if _, err := server.WriteToUDP(data[:], peer); err != nil {
			t.Fatal(err)
		}
		client.SetReadDeadline(time.Now().Add(time.Second))
		if n, err = client.Read(data[:]); err != nil || n != 1 || data[0] != byte(i) {
			t.Fatalf("client %d: %v", i, err)
		}
		if i == 0 {
			until := time.Now().Add(idle + time.Second)
			for {
				r.mu.Lock()
				count := len(r.clients)
				r.mu.Unlock()
				if count == 0 {
					break
				}
				if time.Now().After(until) {
					t.Fatal("session retained after idle timeout")
				}
				time.Sleep(10 * time.Millisecond)
			}
		}
	}
}

// TestSessionLimit prevents unbounded upstream sockets when the client table is full.
func TestSessionLimit(t *testing.T) {
	r := NewUDP(nil)
	src := netip.MustParseAddrPort("127.0.0.1:15000")
	r.send(src, []byte("unresolved"))
	if len(r.clients) != 0 {
		t.Fatal("allocated a session without a target")
	}
	r.Update(netip.MustParseAddrPort("127.0.0.1:7000"))
	for i := 1; i <= maxSessions; i++ {
		r.clients[netip.AddrPortFrom(src.Addr(), uint16(i))] = &session{}
	}
	r.send(src, []byte("full"))
	if len(r.clients) != maxSessions || r.clients[src] != nil {
		t.Fatal("exceeded the session limit")
	}
}

// loopbackPair gives both ends a deadline so a broken half-close fails promptly.
func loopbackPair(t *testing.T) (*net.TCPConn, *net.TCPConn) {
	t.Helper()
	l, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	deadline := time.Now().Add(3 * time.Second)
	l.SetDeadline(deadline)
	a, err := net.DialTCP("tcp4", nil, l.Addr().(*net.TCPAddr))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	b, err := l.AcceptTCP()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.Close() })
	a.SetDeadline(deadline)
	b.SetDeadline(deadline)
	return a, b
}

// TestResumeStream verifies that the unsent suffix arrives before newer bytes,
// even when both sides send and half-close at the same time.
func TestResumeStream(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		left, client := loopbackPair(t)
		right, server := loopbackPair(t)
		done := make(chan struct{})
		go func() {
			relayStream(client, server, handoff{pending: []byte("prefix-"), toClient: reverse})
			close(done)
		}()
		for _, peer := range []*net.TCPConn{left, right} {
			if _, err := peer.Write([]byte("tail")); err != nil {
				t.Fatal(err)
			}
			if err := peer.CloseWrite(); err != nil {
				t.Fatal(err)
			}
		}
		for _, peer := range []*net.TCPConn{left, right} {
			want := "tail"
			if (peer == left) == reverse {
				want = "prefix-tail"
			}
			data, err := io.ReadAll(peer)
			if err != nil || string(data) != want {
				t.Fatalf("got %q, %v, want %q", data, err, want)
			}
		}
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Fatal("stream did not finish")
		}
	}
}
