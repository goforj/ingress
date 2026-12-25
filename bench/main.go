// Package main compares a pooled HTTP/1.1 implementation on the private lab network.
package main

import (
	"log"
	"os"
	"time"

	"github.com/goforj/ingress/pooled"
	"github.com/valyala/fasthttp"
)

// forwarder restricts the experiment to one preconfigured upstream.
func forwarder(addr string) fasthttp.RequestHandler {
	client := pooled.NewClient(addr)
	client.ReadTimeout = 4 * time.Second
	client.WriteTimeout = 4 * time.Second
	return func(ctx *fasthttp.RequestCtx) { pooled.Forward(ctx, client, string(ctx.Request.Header.Host()), nil) }
}

// serveProxy isolates the experimental server from the shipping ingress binary.
func serveProxy() {
	handler := forwarder("backend:7000")
	go func() { log.Fatal(pooled.Server(handler).ListenAndServe(":8080")) }()
	log.Fatal(pooled.Server(handler).ListenAndServeTLS(":8443", "/cert/cert.pem", "/cert/key.pem"))
}

// main only accepts roles on the private benchmark network.
func main() {
	if len(os.Args) < 2 {
		log.Fatal("missing benchmark role")
	}
	switch os.Args[1] {
	case "backend":
		serveBackend()
	case "proxy":
		go serveTransport()
		serveProxy()
	case "client":
		runClient()
	case "soak-backend":
		serveSoakBackend()
	case "soak":
		runSoak()
	default:
		log.Fatal("expected backend, proxy, client, soak-backend or soak")
	}
}
