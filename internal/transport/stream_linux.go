package transport

import (
	"net"
	"runtime"
	"sync"
	"sync/atomic"

	"golang.org/x/sys/unix"
)

// A worker owns each socket pair until it needs independent reads and writes.
// Keep the number of blocking epoll waiters bounded across all listeners.
var streamWorkers = make([]streamWorker, min(runtime.GOMAXPROCS(0), 8))
var nextWorker atomic.Uint64

type streamWorker struct {
	mu    sync.Mutex
	ep    int
	next  int32
	pairs map[int32]*streamPair
}

type streamPair struct {
	fd     [2]int
	done   chan struct{}
	result handoff
}

// pollStream keeps both descriptors valid until the worker unregisters them.
// Control holds a reference to each socket without taking its read or write lock.
func pollStream(client, server *net.TCPConn) (result handoff) {
	a, err := client.SyscallConn()
	if err != nil {
		return
	}
	b, err := server.SyscallConn()
	if err != nil {
		return
	}
	w := &streamWorkers[nextWorker.Add(1)%uint64(len(streamWorkers))]
	_ = a.Control(func(left uintptr) {
		_ = b.Control(func(right uintptr) {
			pair := &streamPair{fd: [2]int{int(left), int(right)}, done: make(chan struct{})}
			if w.add(pair) {
				<-pair.done
				result = pair.result
			}
		})
	})
	return
}

// add commits both registrations together. An unavailable poller leaves the
// original sockets untouched for the portable relay.
func (w *streamWorker) add(p *streamPair) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	first := len(w.pairs) == 0
	if first {
		ep, err := unix.EpollCreate1(unix.EPOLL_CLOEXEC)
		if err != nil {
			return false
		}
		w.ep = ep
		w.pairs = make(map[int32]*streamPair)
	}
	// A delayed readiness event must never address a reused file descriptor.
	for w.pairs[w.next] != nil {
		w.next += 2
	}
	key := w.next
	w.next += 2
	for i, fd := range p.fd {
		ev := unix.EpollEvent{Events: unix.EPOLLIN, Fd: key + int32(i)}
		if unix.EpollCtl(w.ep, unix.EPOLL_CTL_ADD, fd, &ev) != nil {
			if i == 1 {
				unix.EpollCtl(w.ep, unix.EPOLL_CTL_DEL, p.fd[0], nil)
			}
			if first {
				unix.Close(w.ep)
			}
			return false
		}
	}
	w.pairs[key] = p
	if first {
		go w.run()
	}
	return true
}

// release removes both directions before the tunnel can resume or close.
func (w *streamWorker) release(key int32, p *streamPair) {
	for _, fd := range p.fd {
		unix.EpollCtl(w.ep, unix.EPOLL_CTL_DEL, fd, nil)
	}
	delete(w.pairs, key)
	close(p.done)
}

// run uses level triggering so a busy sender gets one read per batch.
// The last departing tunnel releases the epoll descriptor and worker.
func (w *streamWorker) run() {
	// Keep a busy worker on the same thread across frequent socket syscalls.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var events [128]unix.EpollEvent
	var buf [smallStreamSize]byte
	for {
		n, err := unix.EpollWait(w.ep, events[:], -1)
		if err == unix.EINTR {
			continue
		}
		w.mu.Lock()
		if err != nil {
			for key, p := range w.pairs {
				w.release(key, p)
			}
		} else {
			for _, ev := range events[:n] {
				key := ev.Fd &^ 1
				if p := w.pairs[key]; p != nil && p.forward(int(ev.Fd&1), buf[:]) {
					w.release(key, p)
				}
			}
		}
		if len(w.pairs) == 0 {
			unix.Close(w.ep)
			w.pairs = nil
			w.mu.Unlock()
			return
		}
		w.mu.Unlock()
	}
}

// forward yields to the portable relay on EOF, bulk reads or backpressure.
// Only the unwritten suffix needs to survive reuse of the worker's scratch space.
func (p *streamPair) forward(side int, buf []byte) bool {
	n, err := unix.Read(p.fd[side], buf)
	if err == unix.EAGAIN || err == unix.EINTR {
		return false
	}
	if err != nil {
		p.result.failed = true
		return true
	}
	if n == 0 {
		return true
	}
	m, err := unix.Write(p.fd[1-side], buf[:n])
	if err != nil && err != unix.EAGAIN && err != unix.EINTR {
		p.result.failed = true
		return true
	}
	if m < n {
		p.result.toClient = side == 1
		p.result.pending = append([]byte(nil), buf[max(m, 0):n]...)
		return true
	}
	return n == len(buf)
}
