package deploy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/goforj/ingress/scripts/internal/lab"
)

// runner scopes Docker targeting to child processes and keeps cleanup local.
type runner struct {
	ctx    context.Context
	env    []string
	out    io.Writer
	invoke func(string, []string, ...string) (string, error)
}

// run captures output while retaining command failures and their stderr.
func (r *runner) run(dir string, env []string, args ...string) (string, error) {
	if r.invoke != nil {
		return r.invoke(dir, env, args...)
	}
	cmd := exec.CommandContext(r.ctx, args[0], args[1:]...)
	cmd.Dir = dir
	cmd.Env = r.env
	if env != nil {
		cmd.Env = env
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	b, e := cmd.Output()
	if e != nil {
		return "", fmt.Errorf("%s failed: %w: %s", args[0], e, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(string(b)), nil
}

// docker uses the runner's isolated daemon environment.
func (r *runner) docker(args ...string) (string, error) {
	return r.run("", nil, append([]string{"docker"}, args...)...)
}

// attempt retains unsuccessful deployment output for recovery assertions.
func (r *runner) attempt(dir string, timeout time.Duration, args ...string) (string, string, error) {
	ctx, cancel := context.WithTimeout(r.ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = dir
	cmd.Env = r.env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	e := cmd.Run()
	if ctx.Err() != nil {
		return stdout.String(), stderr.String(), ctx.Err()
	}
	return stdout.String(), stderr.String(), e
}

// cleanup executes every registered operation even after an earlier cleanup fails.
type cleanup struct{ steps []func() error }

// add records reverse acquisition order for owned resources.
func (c *cleanup) add(fn func() error) { c.steps = append(c.steps, fn) }

// close joins failures rather than hiding leaked lab resources.
func (c *cleanup) close() error {
	var errs []error
	for i := len(c.steps) - 1; i >= 0; i-- {
		if e := c.steps[i](); e != nil {
			errs = append(errs, e)
		}
	}
	c.steps = nil
	return errors.Join(errs...)
}

// cleanupDocker allows owned resources to be removed after invocation cancellation.
func (r *runner) cleanupDocker(args ...string) error {
	copy := *r
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	copy.ctx = ctx
	_, e := copy.docker(args...)
	return e
}

// create registers ownership immediately after successful Docker creation.
func (r *runner) create(stack *cleanup, args ...string) (string, error) {
	id, e := r.docker(append([]string{"create"}, args...)...)
	if e != nil {
		return "", e
	}
	stack.add(func() error { return r.cleanupDocker("rm", "-fv", id) })
	return id, nil
}

// network creates an internal network and records its exact ID for cleanup.
func (r *runner) network(stack *cleanup, name string) (string, error) {
	id, e := r.docker("network", "create", "--internal", name)
	if e != nil {
		return "", e
	}
	stack.add(func() error { return r.cleanupDocker("network", "rm", id) })
	return id, nil
}

// read keeps fixture file errors visible to the caller.
func read(path string) (string, error) {
	b, e := os.ReadFile(path)
	return string(b), e
}

// write makes temporary lab evidence private by default.
func write(path, text string) error { return os.WriteFile(path, []byte(text), 0600) }

// writeJSON preserves machine-readable records with a terminating newline.
func writeJSON(path string, value any) error {
	b, e := json.MarshalIndent(value, "", "  ")
	if e != nil {
		return e
	}
	return write(path, string(b)+"\n")
}

// template resolves checked-in source templates independently of the caller's cwd.
func template(name string) (string, error) { return read(filepath.Join(lab.Bench(), "deploy", name)) }

// environment replaces selected child variables without changing the parent process.
func environment(base []string, updates map[string]string, remove ...string) []string {
	out := []string{}
	for _, item := range base {
		k, _, _ := strings.Cut(item, "=")
		if _, ok := updates[k]; !ok && !slices.Contains(remove, k) {
			out = append(out, item)
		}
	}
	for k, v := range updates {
		out = append(out, k+"="+v)
	}
	return out
}

// removeApp removes only resources owned by the exact fixture project.
func (r *runner) removeApp(path, project string) error {
	compose := filepath.Join(path, "deploy/production/compose.yaml")
	if _, e := os.Stat(compose); os.IsNotExist(e) {
		return nil
	} else if e != nil {
		return e
	}
	if _, e := r.docker("compose", "-p", project, "-f", compose, "down", "--volumes", "--remove-orphans"); e != nil {
		return e
	}
	label := "label=com.docker.compose.project=" + project
	tags, e := r.docker("image", "ls", "--filter", label, "--format", "{{.Repository}}:{{.Tag}}")
	if e != nil {
		return e
	}
	for _, tag := range strings.Fields(tags) {
		if strings.HasPrefix(tag, project+"-") && strings.HasSuffix(tag, ":latest") {
			if _, e = r.docker("image", "rm", "--no-prune", tag); e != nil {
				return e
			}
		}
	}
	unused, e := r.docker("image", "ls", "-aq", "--no-trunc", "--filter", label, "--filter", "dangling=true")
	if e != nil {
		return e
	}
	seen := map[string]bool{}
	for _, id := range strings.Fields(unused) {
		if seen[id] {
			continue
		}
		seen[id] = true
		if _, e = r.docker("image", "rm", "--no-prune", id); e != nil {
			return e
		}
	}
	owned, e := r.docker("network", "ls", "-q", "--filter", "label=dev.goforj.proxy="+project)
	if e != nil {
		return e
	}
	for _, id := range strings.Fields(owned) {
		name, e := r.docker("network", "inspect", "--format", "{{.Name}}", id)
		if e != nil {
			return e
		}
		if name == project+"-ingress" {
			if _, e = r.docker("network", "rm", id); e != nil {
				return e
			}
		}
	}
	return nil
}

// jsonDecode centralizes decoding for captured CLI output.
func jsonDecode(text string, dest any) error { return json.Unmarshal([]byte(text), dest) }
