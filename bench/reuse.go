//go:build linux

package main

import (
	"context"
	"net"
	"syscall"

	"golang.org/x/sys/unix"
)

// listenShard lets Linux distribute flows consistently across two separate receive queues.
func listenShard(addr string) *net.UDPConn {
	cfg := net.ListenConfig{Control: func(_, _ string, c syscall.RawConn) error {
		var err error
		if e := c.Control(func(fd uintptr) { err = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, unix.SO_REUSEPORT, 1) }); e != nil {
			return e
		}
		return err
	}}
	pc, err := cfg.ListenPacket(context.Background(), "udp4", addr)
	if err != nil {
		panic(err)
	}
	conn := pc.(*net.UDPConn)
	if err := conn.SetReadBuffer(208 * 1024); err != nil {
		panic(err)
	}
	return conn
}
