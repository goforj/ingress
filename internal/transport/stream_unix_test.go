//go:build linux || darwin

package transport

import "testing"

// TestStreamSizing protects the thresholds against oscillation on mixed workloads.
func TestStreamSizing(t *testing.T) {
	r := replyReader{pool: smallStreamPool}
	r.adaptStream(smallStreamSize - 1)
	if r.pool != smallStreamPool {
		t.Fatal("short read promoted the stream")
	}
	r.adaptStream(smallStreamSize)
	if r.pool != repliesPool {
		t.Fatal("full read did not promote the stream")
	}
	for range shrinkAfter - 1 {
		r.adaptStream(1)
	}
	r.adaptStream(smallStreamSize/2 + 1)
	for range shrinkAfter - 1 {
		r.adaptStream(smallStreamSize / 2)
	}
	if r.pool != repliesPool {
		t.Fatal("nonconsecutive short reads shrank the stream")
	}
	r.adaptStream(smallStreamSize / 2)
	if r.pool != smallStreamPool || r.smallReads != 0 {
		t.Fatal("stream did not shrink after sustained small reads")
	}
}

// TestBurstBuffers keeps every loan live so the pools must grow without aliasing.
func TestBurstBuffers(t *testing.T) {
	for _, size := range []int{smallStreamSize, datagramSize} {
		pool := newReadPool(size)
		var loans [256]*readBuffer
		for i := range loans {
			buf := pool.Get().(*readBuffer)
			if len(buf.data) != size {
				t.Fatalf("got %d bytes, want %d", len(buf.data), size)
			}
			buf.data[size-1] = byte(i)
			loans[i] = buf
		}
		for i, buf := range loans {
			if buf.data[size-1] != byte(i) {
				t.Fatal("concurrent loans share storage")
			}
			pool.Put(buf)
		}
	}
}
