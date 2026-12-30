package main

import (
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

// waitingUpload signals exactly when an origin writer is blocked on the client.
type waitingUpload struct {
	io.Reader
	started chan struct{}
}

// Read lets the test interrupt an unfinished body without depending on a timer.
func (r waitingUpload) Read(p []byte) (int, error) {
	close(r.started)
	return r.Reader.Read(p)
}

// TestUploadClose ensures an early reply cannot leave a reader attached to the next request.
func TestUploadClose(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	reading := make(chan struct{})
	b := &uploadBody{reader: waitingUpload{server, reading}, conn: server}
	done := make(chan error, 1)
	go func() {
		_, err := b.Read(make([]byte, 1))
		done <- err
	}()
	<-reading
	closed := make(chan struct{})
	go func() {
		b.Close()
		close(closed)
	}()
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("close did not interrupt the outstanding read")
	}
	var timeout net.Error
	if err := <-done; !errors.As(err, &timeout) || !timeout.Timeout() {
		t.Fatalf("interrupted read: %v", err)
	}
	b.Close()
	if _, err := b.Read(nil); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("reused body: %v", err)
	}
}

// TestUploadDeadline checks that only progressing uploads renew their read budget.
func TestUploadDeadline(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	b := &uploadBody{reader: strings.NewReader("xy"), conn: server}
	var buf [1]byte
	if _, err := b.Read(buf[:]); err != nil || buf[0] != 'x' || !b.nextRefresh.After(time.Now()) {
		t.Fatalf("active upload: %v, next refresh %v", err, b.nextRefresh)
	}
	server.Close()
	b.nextRefresh = time.Time{}
	if _, err := b.Read(buf[:]); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("closed upload: %v", err)
	}
}
