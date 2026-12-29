package main

import (
	"bytes"
	"io"
	"log"
	"net/http"
	"time"
)

var payload = bytes.Repeat([]byte("0123456789abcdef"), 65536)
var first = []byte("data: first\n\n")
var last = []byte("data: last\n\n")

// serveBackend supplies deterministic data for every implementation.
func serveBackend() {
	go echoUDP()
	log.Fatal(http.ListenAndServe(":7000", http.HandlerFunc(fixture)))
}

// fixture checks uploaded bytes before acknowledging the request.
func fixture(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/octet-stream")
	switch r.URL.Path {
	case "/events":
		w.Header().Set("Content-Type", "text/event-stream")
		w.Write(first)
		w.(http.Flusher).Flush()
		time.Sleep(100 * time.Millisecond)
		w.Write(last)
	case "/download":
		w.Write(payload)
	case "/upload", "/submit":
		size := len(payload)
		if r.URL.Path == "/submit" {
			size = 4096
		}
		var buf [16384]byte
		for pos := 0; pos < size; {
			part := buf[:min(size-pos, len(buf))]
			if _, err := io.ReadFull(r.Body, part); err != nil || !bytes.Equal(part, payload[pos:pos+len(part)]) {
				http.Error(w, "payload mismatch", 400)
				return
			}
			pos += len(part)
		}
		if n, err := r.Body.Read(buf[:1]); n != 0 || err != io.EOF {
			http.Error(w, "unexpected data", 400)
			return
		}
		w.WriteHeader(http.StatusCreated)
		w.Write(payload[:64])
	case "/missing":
		w.WriteHeader(http.StatusNotFound)
		w.Write(payload[:128])
	default:
		w.Write(payload[:1024])
	}
}
