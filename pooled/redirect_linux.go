package pooled

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"net"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/valyala/fasthttp"
)

// ServeRedirects shares a parser and buffers per worker for simple persistent GETs.
// The callback must not block or retain the headers or response. Returning false
// hands the entire connection to s. Server connection hooks and counters describe
// delegated sockets. Use a dedicated server. Policies that require the complete
// server disable sharing.
func ServeRedirects(s *fasthttp.Server, l net.Listener, redirect func(*fasthttp.RequestHeader, *fasthttp.Response) bool) error {
	return serveRedirects(s, l, redirect, int32(2*runtime.GOMAXPROCS(0)))
}

// serveRedirects retains the normal listener path before sharing buffers pays for its scheduling cost.
func serveRedirects(s *fasthttp.Server, l net.Listener, redirect func(*fasthttp.RequestHeader, *fasthttp.Response) bool, shareAbove int32) error {
	if s.Concurrency <= 0 || s.ReadTimeout <= 0 || s.IdleTimeout <= 0 ||
		s.HeaderReceived != nil || s.MaxConnsPerIP > 0 || s.MaxRequestsPerConn > 0 ||
		s.DisableKeepalive || s.TCPKeepalive || s.CloseOnShutdown ||
		!s.NoDefaultServerHeader || s.Name != "" || s.NoDefaultDate ||
		s.NoDefaultContentType || s.DisableHeaderNamesNormalizing {
		return s.Serve(l)
	}
	front := &redirectListener{
		Listener:   l,
		ready:      make(chan net.Conn, s.Concurrency),
		timeout:    s.ReadTimeout,
		idle:       s.IdleTimeout,
		write:      s.WriteTimeout,
		readSize:   s.ReadBufferSize,
		redirect:   redirect,
		shareAbove: shareAbove,
		state:      s.ConnState,
	}
	var workers []*redirectWorker
	for range min(runtime.GOMAXPROCS(0), 8) {
		w, err := newRedirectWorker(front)
		if err != nil {
			break
		}
		workers = append(workers, w)
	}
	if len(workers) == 0 {
		return s.Serve(l)
	}
	s.ConnState = front.connState
	go front.dispatch(workers)
	return s.Serve(front)
}

// redirectListener counts both paths against the same connection limit.
type redirectListener struct {
	net.Listener
	ready         chan net.Conn
	timeout, idle time.Duration
	write         time.Duration
	readSize      int
	redirect      func(*fasthttp.RequestHeader, *fasthttp.Response) bool
	active        atomic.Int32
	closing       atomic.Bool
	wg            sync.WaitGroup
	err           error
	shareAbove    int32
	plain         sync.Map
	state         func(net.Conn, fasthttp.ConnState)
}

// connState releases raw fallback sockets while preserving the server's existing hook.
func (l *redirectListener) connState(c net.Conn, state fasthttp.ConnState) {
	if state == fasthttp.StateClosed || state == fasthttp.StateHijacked {
		if _, ok := l.plain.LoadAndDelete(c); ok {
			l.active.Add(-1)
		}
	}
	if l.state != nil {
		l.state(c, state)
	}
}

// Accept delivers each connection at most once, including any already-read prefix.
func (l *redirectListener) Accept() (net.Conn, error) {
	c, ok := <-l.ready
	if !ok {
		return nil, l.err
	}
	return c, nil
}

// dispatch stops accepting before retiring the workers and closing the fallback queue.
func (l *redirectListener) dispatch(workers []*redirectWorker) {
	next := 0
	var rejected fasthttp.Response
	rejected.SetStatusCode(fasthttp.StatusServiceUnavailable)
	rejected.Header.SetConnectionClose()
	rejected.Header.SetContentType("text/plain")
	rejected.SetBodyString("The connection cannot be served because Server.Concurrency limit exceeded")
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			if e, ok := err.(net.Error); ok && e.Temporary() {
				time.Sleep(50 * time.Millisecond)
				continue
			}
			l.err = err
			if errors.Is(err, net.ErrClosed) {
				l.err = io.EOF
			}
			break
		}
		if int(l.active.Load()) >= cap(l.ready) {
			c.SetWriteDeadline(time.Now().Add(time.Second))
			rejected.WriteTo(c)
			c.Close()
			continue
		}
		l.active.Add(1)
		if l.active.Load() <= l.shareAbove {
			l.plain.Store(c, struct{}{})
			l.ready <- c
			continue
		}
		client := &redirectClient{Conn: c, active: &l.active, expires: time.Now().Add(l.timeout)}
		if !workers[next].add(client) {
			l.ready <- client
		}
		next = (next + 1) % len(workers)
	}
	l.closing.Store(true)
	for _, w := range workers {
		w.mu.Lock()
		if !w.started {
			w.file.Close()
			w.ep = -1
		}
		w.mu.Unlock()
	}
	l.wg.Wait()
	close(l.ready)
}

type redirectClient struct {
	net.Conn
	active  *atomic.Int32
	closed  atomic.Bool
	expires time.Time
	raw     syscall.RawConn
	prefix  []byte
}

// Close releases admission once even when shutdown races with a client disconnect.
func (c *redirectClient) Close() error {
	if c.closed.Swap(true) {
		return net.ErrClosed
	}
	err := c.Conn.Close()
	c.active.Add(-1)
	return err
}

// Read replays a split, pipelined or otherwise unhandled request without modification.
func (c *redirectClient) Read(p []byte) (int, error) {
	if len(c.prefix) > 0 {
		n := copy(p, c.prefix)
		c.prefix = c.prefix[n:]
		if len(c.prefix) == 0 {
			c.prefix = nil
		}
		return n, nil
	}
	return c.Conn.Read(p)
}

type redirectWorker struct {
	front    *redirectListener
	ep       int
	started  bool
	file     *os.File
	poller   syscall.RawConn
	mu       sync.Mutex
	next     int32
	clients  map[int32]*redirectClient
	packet   [4096]byte
	input    bytes.Reader
	reader   *bufio.Reader
	header   fasthttp.RequestHeader
	response fasthttp.Response
	uri      fasthttp.URI
	output   bytes.Buffer
	writer   *bufio.Writer
	current  *redirectClient
	action   redirectAction
	pending  []byte
}

// newRedirectWorker lets Go park readiness waits without retaining a processor in a blocking syscall.
func newRedirectWorker(front *redirectListener) (*redirectWorker, error) {
	ep, err := syscall.EpollCreate1(syscall.EPOLL_CLOEXEC)
	if err != nil {
		return nil, err
	}
	if err = syscall.SetNonblock(ep, true); err != nil {
		syscall.Close(ep)
		return nil, err
	}
	file := os.NewFile(uintptr(ep), "ingress-redirect-poller")
	if err = file.SetReadDeadline(time.Now().Add(100 * time.Millisecond)); err != nil {
		file.Close()
		return nil, err
	}
	poller, err := file.SyscallConn()
	if err != nil {
		file.Close()
		return nil, err
	}
	return &redirectWorker{front: front, ep: ep, file: file, poller: poller, clients: make(map[int32]*redirectClient)}, nil
}

type redirectAction uint8

const (
	drop redirectAction = iota
	retry
	served
	delegate
)

// add assigns a fresh token so a delayed readiness event cannot target a reused descriptor.
func (w *redirectWorker) add(c *redirectClient) bool {
	tcp, ok := c.Conn.(*net.TCPConn)
	if !ok {
		return false
	}
	raw, err := tcp.SyscallConn()
	if err != nil {
		return false
	}
	c.raw = raw
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.ep < 0 {
		return false
	}
	for w.clients[w.next] != nil {
		w.next++
	}
	event := syscall.EpollEvent{Events: syscall.EPOLLIN, Fd: w.next}
	controlErr := raw.Control(func(fd uintptr) {
		err = syscall.EpollCtl(w.ep, syscall.EPOLL_CTL_ADD, int(fd), &event)
	})
	if controlErr != nil || err != nil {
		return false
	}
	w.clients[w.next] = c
	w.next++
	if !w.started {
		w.started = true
		w.front.wg.Go(w.run)
	}
	return true
}

// run processes one read per ready socket so a busy client cannot starve other connections.
func (w *redirectWorker) run() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	onReady := w.onReady
	readSize := w.front.readSize
	if readSize <= 0 {
		readSize = len(w.packet)
	}
	w.reader = bufio.NewReaderSize(&w.input, readSize)
	w.writer = bufio.NewWriter(&w.output)
	w.response.KeepBodyBuffer = true
	var events [128]syscall.EpollEvent
	var n int
	var waitErr error
	collect := func(fd uintptr) bool {
		for {
			n, waitErr = syscall.EpollWait(int(fd), events[:], 0)
			if waitErr != syscall.EINTR {
				return n > 0 || waitErr != nil
			}
		}
	}
	sweep := time.Now().Add(100 * time.Millisecond)
	w.file.SetReadDeadline(sweep)
	for !w.front.closing.Load() {
		n, waitErr = 0, nil
		var err error
		if !collect(uintptr(w.ep)) {
			err = w.poller.Read(collect)
		}
		w.mu.Lock()
		if waitErr != nil || (err != nil && !errors.Is(err, os.ErrDeadlineExceeded)) {
			w.mu.Unlock()
			break
		}
		now := time.Now()
		for _, ev := range events[:n] {
			c := w.clients[ev.Fd]
			if c == nil {
				continue
			}
			w.current = c
			if !now.Before(c.expires) || c.raw.Control(onReady) != nil {
				w.action = drop
			}
			w.current = nil
			switch w.action {
			case retry:
				continue
			case served:
				c.expires = now.Add(w.front.idle)
				continue
			case delegate:
				if w.pending == nil {
					w.front.ready <- c
				} else {
					pending := w.pending
					w.pending = nil
					w.front.wg.Go(func() { w.flush(c, pending) })
				}
			default:
				c.Close()
			}
			delete(w.clients, ev.Fd)
		}
		if !now.Before(sweep) {
			for key, c := range w.clients {
				if !now.Before(c.expires) {
					delete(w.clients, key)
					c.Close()
				}
			}
			sweep = now.Add(100 * time.Millisecond)
			w.file.SetReadDeadline(sweep)
		}
		w.mu.Unlock()
		runtime.Gosched()
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.file.Close()
	w.ep = -1
	for key, c := range w.clients {
		delete(w.clients, key)
		if w.front.closing.Load() {
			c.Close()
		} else {
			w.front.ready <- c
		}
	}
}

// onReady deregisters sockets before the full server can start reading them.
func (w *redirectWorker) onReady(fd uintptr) {
	w.action = w.exchange(int(fd), w.current)
	if w.action == delegate {
		if err := syscall.EpollCtl(w.ep, syscall.EPOLL_CTL_DEL, int(fd), nil); err != nil {
			w.pending = nil
			w.action = drop
		}
	}
}

// exchange confines socket I/O to the descriptor's Control callback.
func (w *redirectWorker) exchange(fd int, c *redirectClient) redirectAction {
	n, err := syscall.Read(fd, w.packet[:])
	if err == syscall.EINTR || err == syscall.EAGAIN {
		return retry
	}
	if err != nil || n == 0 {
		return drop
	}
	in := w.packet[:n]
	if !w.prepare(in) {
		c.prefix = bytes.Clone(in)
		return delegate
	}
	out := w.output.Bytes()
	n, err = syscall.Write(fd, out)
	if err != nil && err != syscall.EINTR && err != syscall.EAGAIN {
		return drop
	}
	if n < len(out) {
		w.pending = bytes.Clone(out[max(0, n):])
		return delegate
	}
	return served
}

// flush lets a slow reader finish without delaying unrelated connections.
// Returning to the worker preserves the idle timeout after the response.
func (w *redirectWorker) flush(c *redirectClient, pending []byte) {
	if w.front.write > 0 {
		c.SetWriteDeadline(time.Now().Add(w.front.write))
	}
	if _, err := c.Write(pending); err != nil {
		c.Close()
		return
	}
	c.SetWriteDeadline(time.Time{})
	c.expires = time.Now().Add(w.front.idle)
	if w.front.closing.Load() || !w.add(c) {
		c.Close()
	}
}

// prepare uses the same parser and serializer as the full listener. Only a single
// complete, bodyless request for a registered origin can stay with the worker.
func (w *redirectWorker) prepare(in []byte) bool {
	if !bytes.HasPrefix(in, []byte("GET /")) || !bytes.HasSuffix(in, []byte("\r\n\r\n")) {
		return false
	}
	w.input.Reset(in)
	w.reader.Reset(&w.input)
	h := &w.header
	if h.Read(w.reader) != nil || w.reader.Buffered() != 0 || w.input.Len() != 0 ||
		!h.IsGet() || !h.IsHTTP11() || h.ConnectionClose() || h.ContentLength() != -2 ||
		len(h.Peek("Expect")) != 0 || len(h.Peek("Upgrade")) != 0 ||
		bytes.IndexByte(h.Host(), '@') >= 0 || w.uri.Parse(h.Host(), h.RequestURI()) != nil {
		return false
	}
	w.response.Reset()
	if !w.front.redirect(h, &w.response) {
		return false
	}
	w.output.Reset()
	w.writer.Reset(&w.output)
	return w.response.Write(w.writer) == nil && w.writer.Flush() == nil
}
