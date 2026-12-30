// Command run benchmarks Ingress, replays saved results and verifies release images.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"strings"
	"syscall"

	"github.com/goforj/ingress/scripts/internal/benchmark"
	"github.com/goforj/ingress/scripts/internal/deploy"
	"github.com/goforj/ingress/scripts/internal/lab"
	"github.com/goforj/ingress/scripts/internal/readme"
	"github.com/goforj/ingress/scripts/internal/soak"
	"goforj.dev/command"
)

// tools documents the shorthand that keeps existing benchmark invocations valid.
type tools struct{}

// Define gives the command list an offline example and a short live trial.
func (*tools) Define(cmd *command.Command) {
	cmd.Name("run").Summary("Benchmark GoForj Ingress and verify saved results")
	cmd.Description("Benchmark is the default. Use ./bench/run benchmark --help for workload options.")
	cmd.Example("Replay a saved run without Docker", "./bench/run --report bench/records/unified")
	cmd.Example("Try two workloads on a Linux Docker host", "./bench/run --host docker@lab --cases tls api --seconds 5")
}

// expandCases preserves space-separated workload lists while letting the command
// library bind and validate the repeated flag. Literal arguments stay untouched.
func expandCases(args []string) []string {
	if !slices.Contains(args, "--cases") {
		return args
	}
	expanded := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			return append(expanded, args[i:]...)
		}
		expanded = append(expanded, arg)
		if arg != "--cases" {
			continue
		}
		first := i + 1
		for i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
			i++
			if i > first {
				expanded = append(expanded, "--cases")
			}
			expanded = append(expanded, args[i])
		}
	}
	return expanded
}

// run keeps diagnostics off stdout so reports remain suitable for redirection.
func run(ctx context.Context, args []string, out, errOut io.Writer) int {
	app := command.New("run")
	app.Root(&tools{})
	app.Add(&benchmark.Command{}, &soak.Command{}, &soak.ReportCommand{}, &deploy.Command{}, &deploy.ReplayCommand{}, &readme.Command{}, &releaseCommand{})
	app.Default("benchmark")
	app.Streams(os.Stdin, out, errOut)
	app.HelpFunc(func(w io.Writer, h command.Help) error {
		h.Path = "./bench/" + h.Path
		return (command.HelpOptions{ShowExamples: true, ShowDefaults: true}).Render(w, h)
	})
	app.Use(func(next command.Handler) command.Handler {
		return func(ctx context.Context, cmd *command.Command) error {
			err := next(ctx, cmd)
			var usage *lab.UsageError
			if errors.As(err, &usage) {
				return &command.UsageError{Path: cmd.Path(), Err: usage}
			}
			return err
		}
	})
	err := app.Run(ctx, expandCases(args))
	if err == nil {
		return 0
	}
	if err == lab.ErrFailed {
		return 1
	}
	code := 1
	var usage *command.UsageError
	if errors.As(err, &usage) {
		usage.Path = "./bench/" + usage.Path
		code = usage.ExitCode()
	} else if len(args) > 0 && args[0] == "verify-release" {
		// Existing release jobs rely on exit 2 for invalid archives and missing tags.
		code = 2
	}
	_ = app.PrintError(err)
	return code
}

// main cancels long-running trials before their deferred Docker cleanup runs.
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	if deploy.IsDockerAdapter() {
		err := deploy.DockerAdapter(ctx, os.Args[1:])
		stop()
		if err != nil {
			var exit *exec.ExitError
			if errors.As(err, &exit) && exit.ExitCode() > 0 {
				os.Exit(exit.ExitCode())
			}
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}
