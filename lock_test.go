package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestLockFile verifies that separate management commands cannot publish concurrently.
func TestLockFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ingress.lock")
	open := func() *os.File {
		t.Helper()
		f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { f.Close() })
		return f
	}
	first, second := open(), open()
	if err := lockFile(first); err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() { result <- lockFile(second) }()
	select {
	case err := <-result:
		t.Fatalf("second lock returned before release: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("second lock still blocked after release")
	}
}
