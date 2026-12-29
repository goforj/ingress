package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/signal"
	"syscall"
)

// serveListeners rebuilds an isolated transport set from its command on every startup.
func serveListeners(project, raw string) error {
	want, err := listenerTargets(project, raw)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT, syscall.SIGQUIT)
	defer stop()
	return new(edge).runListeners(ctx, want, &http.Server{Addr: "127.0.0.1:18081"})
}

// listenerTargets validates and probes the same listener map used by managed deployments.
func listenerTargets(project, raw string) (map[string]string, error) {
	routes, err := syncListeners(nil, project, raw, true)
	if err != nil {
		return nil, err
	}
	want := make(map[string]string, len(routes))
	for _, r := range routes {
		want[r.Listen] = r.Upstream
	}
	return want, nil
}

// runListeners exposes health only after every transport socket has been reserved.
// Its health handler cannot read or replace the shared deployment snapshot.
func (e *edge) runListeners(ctx context.Context, want map[string]string, health *http.Server) error {
	data, err := json.Marshal(want)
	if err != nil {
		return err
	}
	version := fmt.Sprintf("%x", sha256.Sum256(data))
	health.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		io.WriteString(w, version)
	})
	if err := e.ports.apply(want); err != nil {
		return err
	}
	return e.runServers(ctx, []*http.Server{health})
}
