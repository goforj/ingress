//go:build !linux

package main

import "net"

const udpShards = 1

// listenUDP uses one portable socket outside Linux.
func listenUDP(addr string) (*net.UDPConn, error) {
	a, err := net.ResolveUDPAddr("udp4", addr)
	if err != nil {
		return nil, err
	}
	return net.ListenUDP("udp4", a)
}
