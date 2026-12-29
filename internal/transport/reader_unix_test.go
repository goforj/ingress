//go:build (linux || darwin) && !race

package transport

import (
	"os"
	"testing"
)

// receiveOperation isolates the poller callback and buffer reuse from connection setup.
func receiveOperation(t testing.TB) func() {
	from, to, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { from.Close(); to.Close() })
	r, err := newReader(from)
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte{42}
	return func() {
		if _, err := to.Write(payload); err != nil {
			t.Fatal(err)
		}
		buf, n, err := r.receive()
		if err != nil || n != 1 || buf.data[0] != 42 {
			t.Fatalf("read %d bytes, error %v", n, err)
		}
		repliesPool.Put(buf)
	}
}

// TestReceiveAllocations excludes race builds because sync.Pool drops entries there.
func TestReceiveAllocations(t *testing.T) {
	if n := testing.AllocsPerRun(1000, receiveOperation(t)); n != 0 {
		t.Fatalf("got %v allocations per warm read, want zero", n)
	}
}

// BenchmarkReceive measures one write and a pooled read on an established pipe.
func BenchmarkReceive(b *testing.B) {
	read := receiveOperation(b)
	b.ReportAllocs()
	for b.Loop() {
		read()
	}
}
