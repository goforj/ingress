package deploy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/goforj/ingress/scripts/internal/lab"
)

// saveSamples retains resource observations without host names or local container IDs.
func saveSamples(raw, edge, driver, dest string) error {
	samples := map[string][][2]string{"proxy": {}, "client": {}}
	for _, text := range regexp.MustCompile(`\{[^}]+\}`).FindAllString(raw, -1) {
		var entry map[string]string
		if e := json.Unmarshal([]byte(text), &entry); e != nil {
			return e
		}
		if (entry["ID"] != edge && entry["ID"] != driver) || !strings.HasSuffix(entry["CPUPerc"], "%") {
			continue
		}
		role := "client"
		if entry["ID"] == edge {
			role = "proxy"
		}
		samples[role] = append(samples[role], [2]string{entry["CPUPerc"], strings.Split(entry["MemUsage"], " / ")[0]})
	}
	if len(samples["proxy"]) == 0 || len(samples["client"]) == 0 {
		return fmt.Errorf("no Docker resource samples")
	}
	b, e := json.Marshal(samples)
	if e != nil {
		return e
	}
	return write(dest, string(b)+"\n")
}

// auditWrites checks persistence before and after recreating the generated Compose stack.
func (r *runner) auditWrites(root, issuer string) (map[string]receiptRecord, error) {
	capture := func() (receiptRecord, error) {
		ids, e := r.docker("exec", issuer, "curl", "-fsS", "--max-time", "10", "--cacert", caPath, "https://shop.lab.test/api/v1/receipts")
		if e != nil {
			return receiptRecord{}, e
		}
		lines := []string{}
		if ids != "" {
			lines = strings.Split(ids, "\n")
		}
		return reconcile(lines), nil
	}
	deployed, e := capture()
	if e != nil {
		return nil, e
	}
	for _, operation := range []string{"down", "up"} {
		if _, e = r.run(filepath.Join(root, "shop"), nil, "forj", "use", "production", operation); e != nil {
			return nil, e
		}
	}
	if e = r.probe(issuer, "shop", 1); e != nil {
		return nil, e
	}
	recreated, e := capture()
	if e != nil {
		return nil, e
	}
	return map[string]receiptRecord{"deployed": deployed, "recreated": recreated}, nil
}

// trial captures complete traffic, resource, and recovery evidence before reconciliation.
func (r *runner) trial(root, output string, route routing, projects map[string]string, issuer, name string) (passed bool, err error) {
	result := filepath.Join(output, name)
	if err = os.MkdirAll(result, 0700); err != nil {
		return false, err
	}
	stack := &cleanup{}
	defer func() { err = errors.Join(err, stack.close()) }()
	args := []string{
		"--network", route.net, "--cpus", "3", "--memory", "512m", "--memory-swap", "512m",
		"--entrypoint", "/check", lab.Caddy, "-plan", plans[name], "-h2", "25",
	}
	if name == "burst" {
		args = append(args, "-burst")
	}
	driver, err := r.create(stack, args...)
	if err != nil {
		return false, err
	}
	if _, err = r.docker("cp", filepath.Join(root, "check"), driver+":/check"); err != nil {
		return false, err
	}
	if _, err = r.docker("cp", route.cert, driver+":/test-ca.pem"); err != nil {
		return false, err
	}
	if _, err = r.docker("start", driver); err != nil {
		return false, err
	}
	fmt.Fprintln(r.out, "Checking", name, "on", lab.Label(filepath.Base(output)))
	stats, err := os.CreateTemp(root, "stats-")
	if err != nil {
		return false, err
	}
	defer stats.Close()
	watcher := exec.CommandContext(r.ctx, "docker", "stats", "--no-trunc", "--format", "{{json .}}", route.edge, driver)
	watcher.Env = r.env
	watcher.Stdout = stats
	watcher.Stderr = os.Stderr
	if err = watcher.Start(); err != nil {
		return false, err
	}
	stopped := false
	stop := func() error {
		if stopped {
			return nil
		}
		stopped = true
		signalErr := watcher.Process.Signal(syscall.SIGTERM)
		done := make(chan error, 1)
		go func() { done <- watcher.Wait() }()
		select {
		case <-done:
			if signalErr != nil && !errors.Is(signalErr, os.ErrProcessDone) {
				return signalErr
			}
			return nil
		case <-time.After(15 * time.Second):
			_ = watcher.Process.Kill()
			<-done
			return fmt.Errorf("Docker resource watcher did not stop")
		}
	}
	defer func() { err = errors.Join(err, stop()) }()
	events := json.RawMessage(`{}`)
	if name == "switch" || isDrain(name) || database(name) != "" {
		select {
		case <-r.ctx.Done():
			return false, r.ctx.Err()
		case <-time.After(7 * time.Second):
		}
		events, err = r.switchApp(root, projects, issuer, driver, result)
		if err != nil {
			return false, err
		}
	}
	copy := *r
	ctx, cancel := context.WithTimeout(r.ctx, 300*time.Second)
	defer cancel()
	copy.ctx = ctx
	code, err := copy.docker("wait", driver)
	if err != nil {
		return false, err
	}
	if err = stop(); err != nil {
		return false, err
	}
	if _, err = stats.Seek(0, 0); err != nil {
		return false, err
	}
	raw, err := os.ReadFile(stats.Name())
	if err != nil {
		return false, err
	}
	if err = saveSamples(string(raw), route.edge, driver, filepath.Join(result, "resources.json")); err != nil {
		return false, err
	}
	logs := exec.CommandContext(r.ctx, "docker", "logs", driver)
	logs.Env = r.env
	var stdout, stderr bytes.Buffer
	logs.Stdout = &stdout
	logs.Stderr = &stderr
	if err = logs.Run(); err != nil {
		return false, err
	}
	if err = write(filepath.Join(result, "samples.jsonl"), stdout.String()); err != nil {
		return false, err
	}
	states, err := r.docker("inspect", "--format", "{{.State.Status}} {{.State.ExitCode}} {{.State.OOMKilled}} {{.RestartCount}}", route.edge, driver)
	if err != nil {
		return false, err
	}
	logFields := strings.Fields(stderr.String())
	if len(logFields) < 4 {
		return false, fmt.Errorf("missing traffic driver start timestamp")
	}
	info := runInfo{Plan: plans[name], Start: logFields[3], HTTP2: 25, States: strings.Split(states, "\n"), Events: events}
	if database(name) != "" && code == "0" {
		info.Receipts, err = r.auditWrites(root, issuer)
		if err != nil {
			return false, err
		}
	}
	if err = writeJSON(filepath.Join(result, "run.json"), info); err != nil {
		return false, err
	}
	if code != "0" {
		return false, fmt.Errorf("traffic client failed")
	}
	return summarize(result, slices.Contains(controls, filepath.Base(output)), r.out)
}
