//go:build !linux

package transport

import "net"

// pollStream leaves forwarding to the portable relay outside Linux.
func pollStream(_, _ *net.TCPConn) handoff { return handoff{} }
