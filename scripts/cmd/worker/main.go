// Command worker executes a copied benchmark plan on its Linux Docker host.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/goforj/ingress/scripts/internal/benchmark"
)

// watchLauncher converts a closed SSH channel into cancellation, even during
// a quiet trial when the worker would otherwise have nothing to write.
func watchLauncher(input io.Reader, stop context.CancelFunc) {
	_, _ = io.Copy(io.Discard, input)
	stop()
}

// main lets the worker clean up on signals and on launcher disconnect.
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGPIPE)
	go watchLauncher(os.Stdin, stop)
	err := benchmark.Worker(ctx, os.Stdout, os.Stderr)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
