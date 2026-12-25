package main

import (
	"log"
	"net"

	"github.com/goforj/ingress/internal/transport"
)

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
		r := transport.NewUDP(listenShard(":9000"))
		r.Update(endpoint.AddrPort())
		go func() { log.Fatal(r.Serve()) }()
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
		go transport.Tunnel(c, endpoint.String())
	}
}
