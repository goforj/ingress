package transport

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net"
	"testing"
	"time"
)

// BenchmarkUDP measures verified 64-byte exchanges without Docker or public listeners.
// Direct exchanges expose the loopback and driver cost shared by the relay cases.
func BenchmarkUDP(b *testing.B) {
	for _, relay := range []bool{false, true} {
		for _, clients := range []int{1, 4, 64, 256} {
			b.Run(fmt.Sprintf("relay=%t/clients=%d", relay, clients), func(b *testing.B) {
				benchmarkUDP(b, relay, clients)
			})
		}
	}
}

// benchmarkUDP gives every client its own sequence so socket reuse cannot hide misrouting.
func benchmarkUDP(b *testing.B, relay bool, clients int) {
	listen := func() *net.UDPConn {
		conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if err != nil {
			b.Fatal(err)
		}
		// Match the Linux listeners so a simultaneous 256-client burst fits in the queue.
		if err := conn.SetReadBuffer(208 * 1024); err != nil {
			conn.Close()
			b.Fatal(err)
		}
		return conn
	}
	origin := listen()
	originDone := make(chan struct{})
	go func() {
		defer close(originDone)
		buf := make([]byte, datagramSize)
		for {
			n, src, err := origin.ReadFromUDPAddrPort(buf)
			if err != nil {
				return
			}
			if _, err := origin.WriteToUDPAddrPort(buf[:n], src); err != nil {
				return
			}
		}
	}()
	b.Cleanup(func() {
		origin.Close()
		<-originDone
	})
	target := origin.LocalAddr().(*net.UDPAddr)
	if relay {
		front := listen()
		r := NewUDP(front)
		r.Update(target.AddrPort())
		done := make(chan error, 1)
		go func() { done <- r.Serve() }()
		b.Cleanup(func() {
			front.Close()
			<-done
		})
		target = front.LocalAddr().(*net.UDPAddr)
	}
	start := make(chan struct{})
	results := make(chan error, clients)
	connections := make([]*net.UDPConn, clients)
	for id := range connections {
		conn, err := net.DialUDP("udp4", nil, target)
		if err != nil {
			b.Fatal(err)
		}
		b.Cleanup(func() { conn.Close() })
		connections[id] = conn
	}
	for id, conn := range connections {
		go func() {
			<-start
			var sent [64]byte
			var received [65]byte
			binary.BigEndian.PutUint64(sent[:], uint64(id))
			for seq := id; seq < b.N; seq += clients {
				binary.BigEndian.PutUint64(sent[8:], uint64(seq))
				if err := conn.SetDeadline(time.Now().Add(time.Second)); err != nil {
					results <- err
					return
				}
				if _, err := conn.Write(sent[:]); err != nil {
					results <- err
					return
				}
				n, err := conn.Read(received[:])
				if err == nil && !bytes.Equal(sent[:], received[:n]) {
					err = fmt.Errorf("client %d sequence %d: unexpected reply", id, seq)
				}
				if err != nil {
					results <- err
					return
				}
			}
			results <- nil
		}()
	}
	b.ReportAllocs()
	b.ResetTimer()
	close(start)
	for range clients {
		if err := <-results; err != nil {
			b.Error(err)
		}
	}
	b.StopTimer()
}
