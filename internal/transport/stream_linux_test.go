package transport

import (
	"bytes"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// testSockets provides real nonblocking descriptors without binding a public port.
func testSockets(t *testing.T) [2]int {
	t.Helper()
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_NONBLOCK|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { unix.Close(fds[0]); unix.Close(fds[1]) })
	return fds
}

// waitHandoff bounds failures if a worker loses a wakeup.
func waitHandoff(t *testing.T, p *streamPair) {
	t.Helper()
	select {
	case <-p.done:
	case <-time.After(2 * time.Second):
		t.Fatal("worker did not release stream")
	}
}

// TestWorkerBackpressure verifies that a saturated peer cannot park the worker
// and that its unread suffix is independent of the next stream's scratch buffer.
func TestWorkerBackpressure(t *testing.T) {
	var w streamWorker
	a, b, c, d := testSockets(t), testSockets(t), testSockets(t), testSockets(t)
	blocked := &streamPair{fd: [2]int{a[0], b[0]}, done: make(chan struct{})}
	live := &streamPair{fd: [2]int{c[0], d[0]}, done: make(chan struct{})}
	fill := make([]byte, 4096)
	for {
		_, err := unix.Write(a[0], fill)
		if err == unix.EAGAIN {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if !w.add(blocked) || !w.add(live) {
		t.Fatal("registration failed")
	}
	if _, err := unix.Write(b[1], []byte("blocked")); err != nil {
		t.Fatal(err)
	}
	waitHandoff(t, blocked)
	if _, err := unix.Write(c[1], []byte("live")); err != nil {
		t.Fatal(err)
	}
	if err := unix.Shutdown(c[1], unix.SHUT_WR); err != nil {
		t.Fatal(err)
	}
	waitHandoff(t, live)
	n, err := unix.Read(d[1], fill)
	if err != nil || n != 4 || string(fill[:n]) != "live" {
		t.Fatalf("live stream returned %d bytes, %v", n, err)
	}
	if !blocked.result.toClient || blocked.result.failed || string(blocked.result.pending) != "blocked" {
		t.Fatalf("lost pending bytes %+v", blocked.result)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.pairs != nil {
		t.Fatal("idle worker retained its connections")
	}
}

// TestWorkerRegistrationFailure checks rollback when either descriptor is invalid.
func TestWorkerRegistrationFailure(t *testing.T) {
	var w streamWorker
	fds := testSockets(t)
	for _, pair := range [][2]int{{-1, fds[1]}, {fds[0], -1}} {
		if w.add(&streamPair{fd: pair}) {
			t.Fatal("invalid descriptor registered")
		}
	}
	p := &streamPair{fd: fds, done: make(chan struct{})}
	if !w.add(p) {
		t.Fatal("rollback left registration behind")
	}
	if err := unix.Shutdown(fds[1], unix.SHUT_WR); err != nil {
		t.Fatal(err)
	}
	waitHandoff(t, p)
}

// TestForwardTransitions covers spurious readiness, bulk promotion and terminal errors.
func TestForwardTransitions(t *testing.T) {
	a, b := testSockets(t), testSockets(t)
	p := streamPair{fd: [2]int{a[0], b[0]}}
	buf := make([]byte, smallStreamSize)
	if p.forward(0, buf) {
		t.Fatal("spurious readiness evicted an idle socket")
	}
	payload := bytes.Repeat([]byte{42}, len(buf))
	if _, err := unix.Write(a[1], payload); err != nil {
		t.Fatal(err)
	}
	if !p.forward(0, buf) || p.result.failed || len(p.result.pending) != 0 {
		t.Fatal("full read did not promote cleanly")
	}
	if n, err := unix.Read(b[1], buf); err != nil || n != len(payload) || !bytes.Equal(buf, payload) {
		t.Fatalf("bulk read %d, %v", n, err)
	}
	p.fd[1] = -1
	if !p.forward(1, buf) || !p.result.failed {
		t.Fatal("read failure ignored")
	}
	p.result = handoff{}
	if _, err := unix.Write(a[1], payload[:1]); err != nil {
		t.Fatal(err)
	}
	if !p.forward(0, buf) || !p.result.failed {
		t.Fatal("write failure ignored")
	}
}

// TestPartialWrite preserves only the unsent suffix when Linux accepts part
// of a write before the nonblocking destination queue fills.
func TestPartialWrite(t *testing.T) {
	a, b := testSockets(t), testSockets(t)
	if err := unix.SetsockoptInt(b[0], unix.SOL_SOCKET, unix.SO_SNDBUF, 4096); err != nil {
		t.Fatal(err)
	}
	payload := bytes.Repeat([]byte("0123456789abcdef"), 4096)
	written, err := unix.Write(a[1], payload)
	if err != nil {
		t.Fatal(err)
	}
	p := streamPair{fd: [2]int{a[0], b[0]}}
	buf := make([]byte, len(payload))
	if !p.forward(0, buf) || p.result.failed || p.result.toClient {
		t.Fatal("expected handoff to upstream")
	}
	n, err := unix.Read(b[1], buf)
	if err != nil || n <= 0 || n >= written {
		t.Fatalf("expected partial write, got %d of %d, %v", n, written, err)
	}
	if !bytes.Equal(buf[:n], payload[:n]) || !bytes.Equal(p.result.pending, payload[n:written]) {
		t.Fatal("split write lost or duplicated bytes")
	}
}

// TestPollFailure ensures an unavailable epoll instance releases all tunnels.
func TestPollFailure(t *testing.T) {
	p := &streamPair{fd: [2]int{-1, -1}, done: make(chan struct{})}
	w := streamWorker{ep: -1, pairs: map[int32]*streamPair{0: p}}
	w.run()
	waitHandoff(t, p)
	if p.result.failed || w.pairs != nil {
		t.Fatal("poller error prevented portable fallback")
	}
}
