//go:build !linux && !darwin

package transport

import (
	"io"
	"net"
)

type replyReader struct{ conn *net.UDPConn }

// newReader retains portable UDP semantics where the file descriptor path is unavailable.
func newReader(conn *net.UDPConn) (*replyReader, error) { return &replyReader{conn}, nil }

// receive keeps full datagram capacity during a blocking read.
func (r *replyReader) receive() (*readBuffer, int, error) {
	buf := repliesPool.Get().(*readBuffer)
	n, err := r.conn.Read(buf.data)
	if err != nil {
		repliesPool.Put(buf)
		return nil, 0, err
	}
	return buf, n, nil
}

// copyStream lets the standard library select the platform copy path.
func copyStream(to, from *net.TCPConn) error {
	_, err := io.Copy(to, from)
	return err
}
