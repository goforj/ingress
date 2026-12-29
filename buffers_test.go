//go:build !race

package main

import "testing"

// BenchmarkCopyBuffer isolates pool bookkeeping from HTTP parsing and TLS.
func BenchmarkCopyBuffer(b *testing.B) {
	var pool buffers
	b.ReportAllocs()
	for b.Loop() {
		buf := pool.Get()
		buf[0] = 1
		pool.Put(buf)
	}
}

// TestCopyBufferAllocations excludes race builds because sync.Pool drops entries there.
func TestCopyBufferAllocations(t *testing.T) {
	var pool buffers
	if n := testing.AllocsPerRun(1000, func() { pool.Put(pool.Get()) }); n != 0 {
		t.Fatalf("got %v allocations per warm buffer cycle, want zero", n)
	}
}
