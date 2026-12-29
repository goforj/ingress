package main

import (
	"context"
	"io"
	"net"
	"slices"
	"strconv"
	"testing"
	"time"
)

// TestPortOwnership keeps HTTPS and transport reservations independent across deployments.
func TestPortOwnership(t *testing.T) {
	tcp := route{Project: "shop", Listen: "tcp:9000", Upstream: "shop-web:7000"}
	t.Setenv("INGRESS_ENGINE", "nginx")
	if err := tcp.validate(); err == nil {
		t.Fatal("legacy server accepted a transport route")
	}
	t.Setenv("INGRESS_ENGINE", "go")
	for _, key := range []string{"other:42", "udp", "udp:01", "udp:0", "udp:65536", "tcp:80", "tcp:443", "tcp:18081", "tcp:1:2"} {
		bad := tcp
		bad.Listen = key
		if _, err := change(nil, bad, true); err == nil {
			t.Fatal(key)
		}
	}
	both := tcp
	both.Domain = "shop.test"
	if _, err := change(nil, both, false); err == nil {
		t.Fatal("ambiguous endpoint")
	}
	web := route{Project: "shop", Domain: "shop.test", Upstream: "shop-web:80"}
	udp := tcp
	udp.Listen = "udp:9000"
	var routes []route
	for _, r := range []route{udp, web, tcp, tcp, web} {
		var err error
		routes, err = change(routes, r, false)
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(routes) != 3 {
		t.Fatal(routes)
	}
	data, _, err := render(routes)
	if err != nil {
		t.Fatal(err)
	}
	got, err := decodeRoutes(data)
	if err != nil || !slices.Equal(got, []route{web, tcp, udp}) {
		t.Fatal(got, err)
	}
	if _, _, err := render([]route{tcp, tcp}); err == nil {
		t.Fatal("duplicate listener")
	}
	other := tcp
	other.Project = "other"
	for _, remove := range []bool{true, false} {
		if _, err := change(routes, other, remove); err == nil {
			t.Fatal("conflicting owner")
		}
	}
	if next, err := change(routes, tcp, true); err != nil || !slices.Equal(next, []route{web, udp}) {
		t.Fatal(next, err)
	}
	if next, err := change(routes, web, true); err != nil || !slices.Equal(next, []route{tcp, udp}) {
		t.Fatal(next, err)
	}
}

// TestTCPPortSwap verifies that failed updates preserve the old listener and accepted streams drain.
func TestTCPPortSwap(t *testing.T) {
	var e edge
	defer e.drain(t.Context())
	listen := func() *net.TCPListener {
		l, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { l.Close() })
		l.SetDeadline(time.Now().Add(5 * time.Second))
		return l
	}
	first, second := listen(), listen()
	const key = "tcp:0"
	if err := e.ports.apply(map[string]string{key: first.Addr().String()}); err != nil {
		t.Fatal(err)
	}
	address := e.ports.active[key].socket.(*net.TCPListener).Addr().(*net.TCPAddr)
	open := func(l *net.TCPListener) (net.Conn, net.Conn) {
		c, err := net.DialTCP("tcp4", nil, &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: address.Port})
		if err != nil {
			t.Fatal(err)
		}
		peer, err := l.Accept()
		if err != nil {
			c.Close()
			t.Fatal(err)
		}
		for _, x := range []net.Conn{c, peer} {
			x.SetDeadline(time.Now().Add(3 * time.Second))
		}
		return c, peer
	}
	occupied, err := net.Listen("tcp4", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()
	busy := "tcp:" + strconv.Itoa(occupied.Addr().(*net.TCPAddr).Port)
	if err := e.ports.apply(map[string]string{key: second.Addr().String(), busy: first.Addr().String(), "udp:0": first.Addr().String()}); err == nil {
		t.Fatal("bound an occupied port")
	}
	c, peer := open(first)
	defer c.Close()
	defer peer.Close()
	if err := e.ports.apply(map[string]string{key: second.Addr().String()}); err != nil {
		t.Fatal(err)
	}
	next, backend := open(second)
	defer next.Close()
	defer backend.Close()
	drained := make(chan struct{})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	go func() { e.drain(ctx); close(drained) }()
	for {
		e.reload.Lock()
		stopped := e.ports.stopped
		e.reload.Unlock()
		if stopped {
			break
		}
		if ctx.Err() != nil {
			t.Fatal("listener did not stop")
		}
		time.Sleep(time.Millisecond)
	}
	select {
	case <-drained:
		t.Fatal("drain returned with live TCP streams")
	default:
	}
	for _, pair := range [][2]net.Conn{{c, peer}, {next, backend}} {
		if _, err := pair[0].Write([]byte("ok")); err != nil {
			t.Fatal(err)
		}
		var buf [2]byte
		if _, err := io.ReadFull(pair[1], buf[:]); err != nil || string(buf[:]) != "ok" {
			t.Fatal(err)
		}
		pair[0].Close()
		pair[1].Close()
	}
	select {
	case <-drained:
		if ctx.Err() != nil {
			t.Fatal("drain exceeded deadline")
		}
	case <-ctx.Done():
		t.Fatal("drain did not release closed streams")
	}
}

// TestUDPPortSwap prevents an old upstream from responding after a reassignment.
func TestUDPPortSwap(t *testing.T) {
	var e edge
	defer e.drain(t.Context())
	listen := func() *net.UDPConn {
		c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if err != nil {
			t.Fatal(err)
		}
		c.SetDeadline(time.Now().Add(3 * time.Second))
		t.Cleanup(func() { c.Close() })
		return c
	}
	a, b, c := listen(), listen(), listen()
	var old *net.UDPAddr
	for _, backend := range []*net.UDPConn{a, b} {
		if err := e.ports.apply(map[string]string{"udp:0": backend.LocalAddr().String()}); err != nil {
			t.Fatal(err)
		}
		port := e.ports.active["udp:0"].socket.(*net.UDPConn).LocalAddr().(*net.UDPAddr).Port
		if old != nil {
			a.WriteToUDP([]byte("late"), old)
		}
		if _, err := c.WriteToUDP([]byte("ping"), &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port}); err != nil {
			t.Fatal(err)
		}
		var buf [16]byte
		n, from, err := backend.ReadFromUDP(buf[:])
		if err != nil || string(buf[:n]) != "ping" {
			t.Fatal(err)
		}
		old = from
		if _, err := backend.WriteToUDP([]byte("pong"), from); err != nil {
			t.Fatal(err)
		}
		if n, _, err := c.ReadFromUDP(buf[:]); err != nil || string(buf[:n]) != "pong" {
			t.Fatal(err)
		}
	}
	busy := "udp:" + strconv.Itoa(a.LocalAddr().(*net.UDPAddr).Port)
	if err := e.ports.apply(map[string]string{busy: b.LocalAddr().String()}); err == nil {
		t.Fatal("bound an occupied UDP port")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if resolve(ctx, "bad.invalid:42").IsValid() {
		t.Fatal("invalid DNS target")
	}
	e.drain(t.Context())
	if err := e.ports.apply(nil); err == nil {
		t.Fatal("listener created during shutdown")
	}
}
