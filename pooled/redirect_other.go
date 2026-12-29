//go:build !linux

package pooled

import (
	"net"

	"github.com/valyala/fasthttp"
)

// ServeRedirects uses the regular HTTP server where epoll is unavailable.
func ServeRedirects(s *fasthttp.Server, l net.Listener, _ func(*fasthttp.RequestHeader, *fasthttp.Response) bool) error {
	return s.Serve(l)
}
