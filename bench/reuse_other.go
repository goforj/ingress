//go:build !linux

package main

import "net"

// listenShard keeps unit tests portable while the benchmark runs in Linux containers.
func listenShard(addr string) *net.UDPConn { panic("run the benchmark with ./bench/run") }
