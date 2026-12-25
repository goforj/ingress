//go:build linux || darwin

package transport

import (
	"net"
	"syscall"
)

// replyReader keeps buffer ownership separate from the time a socket spends parked.
type replyReader struct {
	raw syscall.RawConn
	buf *datagram
	n   int
	err error
}

// newReader reuses Go's network poller while preserving socket deadlines.
func newReader(conn syscall.Conn) (*replyReader, error) {
	raw, err := conn.SyscallConn()
	return &replyReader{raw: raw}, err
}

// ready returns the packet buffer before the poller parks an idle session.
func (r *replyReader) ready(fd uintptr) bool {
	buf := repliesPool.Get().(*datagram)
	for {
		n, err := syscall.Read(int(fd), buf[:])
		if err == syscall.EINTR {
			continue
		}
		if err == nil {
			r.buf, r.n = buf, n
			return true
		}
		repliesPool.Put(buf)
		if err == syscall.EAGAIN {
			return false
		}
		r.err = err
		return true
	}
}

// receive transfers a single read, preserving empty UDP datagrams and TCP EOF.
func (r *replyReader) receive() (*datagram, int, error) {
	r.err = nil
	if err := r.raw.Read(r.ready); err != nil {
		return nil, 0, err
	}
	buf := r.buf
	r.buf = nil
	return buf, r.n, r.err
}

// copyStream avoids keeping a splice pipe or a large buffer for every idle connection.
func copyStream(to, from *net.TCPConn) error {
	r, err := newReader(from)
	if err != nil {
		return err
	}
	for {
		buf, n, err := r.receive()
		if err != nil {
			return err
		}
		if n > 0 {
			_, err = to.Write(buf[:n])
		}
		repliesPool.Put(buf)
		if n == 0 || err != nil {
			return err
		}
	}
}
