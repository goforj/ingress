package main

import (
	"context"
	"io"
	"testing"
	"time"
)

// TestWatchLauncher checks both a normal shutdown and a broken SSH channel.
func TestWatchLauncher(t *testing.T) {
	for _, err := range []error{nil, io.ErrUnexpectedEOF} {
		ctx, cancel := context.WithCancel(t.Context())
		input, output := io.Pipe()
		go watchLauncher(input, cancel)
		if _, e := output.Write([]byte("connected")); e != nil {
			t.Fatal(e)
		}
		if ctx.Err() != nil {
			t.Fatal("worker stopped while launcher was connected")
		}
		if e := output.CloseWithError(err); e != nil {
			t.Fatal(e)
		}
		select {
		case <-ctx.Done():
		case <-time.After(2 * time.Second):
			t.Fatal("worker remained active after disconnect")
		}
		cancel()
	}
}
