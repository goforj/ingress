//go:build linux || darwin

package transport

import (
	"net"
	"sync"
	"syscall"
)

// replyReader keeps buffer ownership separate from the time a socket spends parked.
type replyReader struct {
	raw        syscall.RawConn
	pool       *sync.Pool
	smallReads int
	read       func(uintptr) bool
	buf        *readBuffer
	n          int
	err        error
}

// newReader reuses Go's network poller while preserving socket deadlines.
func newReader(conn syscall.Conn) (*replyReader, error) {
	raw, err := conn.SyscallConn()
	r := &replyReader{raw: raw, pool: repliesPool}
	// RawConn.Read retains the method value on the heap if bound on each read.
	r.read = r.ready
	return r, err
}

// ready returns the packet buffer before the poller parks an idle session.
func (r *replyReader) ready(fd uintptr) bool {
	buf := r.pool.Get().(*readBuffer)
	for {
		n, err := syscall.Read(int(fd), buf.data)
		if err == syscall.EINTR {
			continue
		}
		if err == nil {
			r.buf, r.n = buf, n
			return true
		}
		r.pool.Put(buf)
		if err == syscall.EAGAIN {
			return false
		}
		r.err = err
		return true
	}
}

// receive transfers a single read, preserving empty UDP datagrams and TCP EOF.
func (r *replyReader) receive() (*readBuffer, int, error) {
	r.err = nil
	if err := r.raw.Read(r.read); err != nil {
		return nil, 0, err
	}
	buf := r.buf
	r.buf = nil
	return buf, r.n, r.err
}

const smallStreamSize = 4 << 10
const shrinkAfter = 8

var smallStreamPool = newReadPool(smallStreamSize)

// adaptStream promotes a full read immediately and ignores isolated short reads
// during a bulk transfer. Only the next borrow changes size.
func (r *replyReader) adaptStream(n int) {
	if r.pool == smallStreamPool {
		if n == smallStreamSize {
			r.pool = repliesPool
		}
		return
	}
	if n > smallStreamSize/2 {
		r.smallReads = 0
		return
	}
	r.smallReads++
	if r.smallReads == shrinkAfter {
		r.pool = smallStreamPool
		r.smallReads = 0
	}
}

// copyStream avoids keeping a splice pipe or a large buffer for every idle connection.
func copyStream(to, from *net.TCPConn) error {
	r, err := newReader(from)
	if err != nil {
		return err
	}
	r.pool = smallStreamPool
	for {
		buf, n, err := r.receive()
		if err != nil {
			return err
		}
		if n > 0 {
			_, err = to.Write(buf.data[:n])
		}
		r.pool.Put(buf)
		if n == 0 || err != nil {
			return err
		}
		r.adaptStream(n)
	}
}
