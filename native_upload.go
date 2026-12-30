package main

import (
	"io"
	"net"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/goforj/ingress/internal/http1"
	"github.com/valyala/fasthttp"
	"github.com/valyala/fasthttp/fasthttpadaptor"
)

// bufferedUpload matches the maximum body prefix the HTTP/1.1 reader can prefetch.
const bufferedUpload = 8 << 10

// uploadIdleTimeout bounds a stalled upload without cutting off a progressing transfer.
const uploadIdleTimeout = 5 * time.Minute

// proxyUpload uses the full-duplex Go transport when the body may still be arriving.
// The app can reject a large upload before the client finishes sending it.
func (e *edge) proxyUpload(ctx *fasthttp.RequestCtx) {
	req := &ctx.Request
	length := req.Header.ContentLength()
	body := &uploadBody{
		reader:      req.BodyStream(),
		conn:        ctx.Conn(),
		header:      &req.Header,
		nextRefresh: time.Now().Add(uploadIdleTimeout / 2),
	}
	// The adaptor buffers bodies. Let it convert only the headers, then attach the
	// original stream. The server retains ownership of unread bytes until return.
	req.ResetBody()
	// An early Flush can return control to the HTTP server before the adapted
	// handler exits. Join the upload reader before the server can recycle it.
	defer body.Close()
	fasthttpadaptor.NewFastHTTPHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = body
		r.ContentLength = int64(length)
		body.trailers = r.Trailer
		e.ServeHTTP(uploadResponse{w, w.(http.Flusher)}, r)
	}))(ctx)
}

// uploadResponse gives fixed-length downloads the same buffering limit as ordinary requests.
type uploadResponse struct {
	http.ResponseWriter
	http.Flusher
}

// WriteHeader starts a stream before the adaptor can accumulate a large response.
// The reverse proxy already flushes event streams and replies with no declared length.
func (w uploadResponse) WriteHeader(code int) {
	w.ResponseWriter.WriteHeader(code)
	if code >= 200 {
		if n, err := strconv.ParseInt(w.Header().Get("Content-Length"), 10, 64); err == nil && n > http1.BufferedResponseLimit {
			w.Flush()
		}
	}
}

// uploadBody keeps the transport's writer from using a recycled request after an early reply.
type uploadBody struct {
	reader      io.Reader
	conn        net.Conn
	header      *fasthttp.RequestHeader
	trailers    http.Header
	nextRefresh time.Time
	mu          sync.Mutex
	closed      atomic.Bool
	stop        sync.Once
}

// Read extends the deadline only for an active upload and publishes trailers at EOF.
func (b *uploadBody) Read(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed.Load() {
		return 0, io.ErrClosedPipe
	}
	if time.Now().After(b.nextRefresh) {
		b.nextRefresh = time.Now().Add(uploadIdleTimeout / 2)
		if err := b.conn.SetReadDeadline(time.Now().Add(uploadIdleTimeout)); err != nil {
			return 0, err
		}
		if b.closed.Load() {
			return 0, io.ErrClosedPipe
		}
	}
	n, err := b.reader.Read(p)
	if err == io.EOF {
		for key := range b.trailers {
			for _, value := range b.header.PeekAllTrailer(key) {
				b.trailers[key] = append(b.trailers[key], string(value))
			}
		}
		b.trailers = nil
	}
	return n, err
}

// Close interrupts an unfinished body read before the front end drains or retires the client.
func (b *uploadBody) Close() error {
	b.stop.Do(func() {
		b.closed.Store(true)
		if !b.mu.TryLock() {
			b.conn.SetReadDeadline(time.Now())
			b.mu.Lock()
		}
		b.mu.Unlock()
	})
	return nil
}
