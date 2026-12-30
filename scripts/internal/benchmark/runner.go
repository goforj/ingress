package benchmark

import (
	"archive/tar"
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/goforj/ingress/scripts/internal/lab"
	"github.com/goforj/ingress/scripts/internal/report"
)

// sshHost excludes shell syntax and option-like SSH destinations.
var sshHost = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.@-]*$`)

// remoteScratch limits remote cleanup to the directory created by mktemp.
var remoteScratch = regexp.MustCompile(`^/tmp/ingress-bench\.[A-Za-z0-9]{10}$`)

// output captures metadata without mixing it into the worker record stream.
func output(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = dir
	data, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && len(exit.Stderr) > 0 {
			return "", fmt.Errorf("%s: %s: %w", args[0], strings.TrimSpace(string(exit.Stderr)), err)
		}
		return "", fmt.Errorf("%s: %w", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(data)), nil
}

// invoke directs build diagnostics to the caller while retaining cancellation.
func invoke(ctx context.Context, dir string, env []string, stdin io.Reader, out, errOut io.Writer, args ...string) error {
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdin = stdin
	cmd.Stdout = out
	cmd.Stderr = errOut
	return cmd.Run()
}

// build compiles the workload and worker for the host without requiring remote Go.
func build(ctx context.Context, folder, host string, errOut io.Writer) (string, string, string, error) {
	machine := runtime.GOARCH
	if host != "" {
		var err error
		machine, err = output(ctx, lab.Bench(), "ssh", host, "uname -m")
		if err != nil {
			return "", "", "", err
		}
	}
	arch := map[string]string{"x86_64": "amd64", "amd64": "amd64", "aarch64": "arm64", "arm64": "arm64"}[machine]
	if arch == "" {
		return "", "", "", fmt.Errorf("Unsupported Docker host architecture %s", machine)
	}
	env := lab.DriverEnv(os.Environ(), arch)
	for _, target := range []struct{ dir, name, pkg string }{{lab.Bench(), "app", "."}, {filepath.Join(lab.Root(), "scripts"), "worker", "./cmd/worker"}} {
		if err := invoke(ctx, target.dir, env, nil, errOut, errOut, "go", "build", "-mod=readonly", "-trimpath", "-o", filepath.Join(folder, target.name), target.pkg); err != nil {
			return "", "", "", err
		}
	}
	binary, err := os.ReadFile(filepath.Join(folder, "app"))
	if err != nil {
		return "", "", "", err
	}
	version, err := output(ctx, lab.Bench(), "go", "version")
	if err != nil {
		return "", "", "", err
	}
	return arch, version, fmt.Sprintf("%x", sha256.Sum256(binary)), nil
}

// packageNative mirrors every shipping image source input in a USTAR archive.
func packageNative(folder string, profile, heap bool) (result error) {
	file, err := os.Create(filepath.Join(folder, "native.tar"))
	if err != nil {
		return err
	}
	defer func() {
		if err := file.Close(); result == nil {
			result = err
		}
	}()
	archive := tar.NewWriter(file)
	defer func() {
		if err := archive.Close(); result == nil {
			result = err
		}
	}()
	var entries [][2]string
	if profile {
		entries = append(entries, [2]string{filepath.Join(lab.Bench(), "profile.go.tmpl"), "bench_profile.go"})
	}
	if heap {
		entries = append(entries, [2]string{filepath.Join(lab.Bench(), "heap.go.tmpl"), "bench_heap.go"})
	}
	for _, pattern := range []string{
		"Dockerfile", ".dockerignore", "go.mod", "go.sum", "*.go", "internal/transport/*.go",
		"internal/tlspolicy/*.go", "internal/http1/*.go",
	} {
		paths, err := filepath.Glob(filepath.Join(lab.Root(), pattern))
		if err != nil {
			return err
		}
		for _, path := range paths {
			name, err := filepath.Rel(lab.Root(), path)
			if err != nil {
				return err
			}
			entries = append(entries, [2]string{path, filepath.ToSlash(name)})
		}
	}
	for _, entry := range entries {
		info, err := os.Stat(entry[0])
		if err != nil {
			return err
		}
		header, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		header.Name = entry[1]
		header.Format = tar.FormatUSTAR
		header.AccessTime = time.Time{}
		header.ChangeTime = time.Time{}
		header.ModTime = header.ModTime.Truncate(time.Second)
		if err = archive.WriteHeader(header); err != nil {
			return err
		}
		input, err := os.Open(entry[0])
		if err != nil {
			return err
		}
		_, err = io.Copy(archive, input)
		closeErr := input.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

// workloadHash includes the actual Go worker and shared proxy configuration sources.
func workloadHash(profile, heap bool) (string, error) {
	hash := sha256.New()
	var names []string
	if profile {
		names = append(names, "bench/profile.go.tmpl")
	}
	if heap {
		names = append(names, "bench/heap.go.tmpl")
	}
	hash.Write([]byte("default-image-v1"))
	names = append(names,
		"bench/driver.go", "bench/fixture.go", "scripts/internal/lab/nginx.conf",
		"scripts/internal/benchmark/worker.go", "scripts/cmd/worker/main.go",
		"scripts/internal/lab/proxies.go", "scripts/internal/lab/images.env",
	)
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(lab.Root(), name))
		if err != nil {
			return "", err
		}
		hash.Write(data)
	}
	return fmt.Sprintf("%x", hash.Sum(nil)), nil
}

// saveProfiles decodes profiles before removing their inline copies from saved records.
func saveProfiles(dest string, row map[string]any, heap bool) error {
	mode, ok := row["mode"].(string)
	if !ok || cases[mode] == 0 {
		return fmt.Errorf("invalid profile workload")
	}
	trial, ok := row["trial"].(float64)
	if !ok || trial < 1 || trial > 10 || trial != float64(int(trial)) {
		return fmt.Errorf("invalid profile trial")
	}
	kinds := []string{"cpu"}
	if heap {
		kinds = append(kinds, "heap")
	}
	for _, kind := range kinds {
		encoded, ok := row[kind+"_profile"].(string)
		if !ok {
			return fmt.Errorf("missing %s profile", kind)
		}
		data, err := base64.StdEncoding.Strict().DecodeString(encoded)
		if err != nil {
			return err
		}
		if err = os.WriteFile(filepath.Join(dest, fmt.Sprintf("%s-%d.%s.pprof", mode, int(trial), kind)), data, 0600); err != nil {
			return err
		}
		delete(row, kind+"_profile")
	}
	return nil
}

// workerCommand copies only fixed scratch inputs and returns bounded remote cleanup.
func workerCommand(ctx context.Context, folder, host string, errOut io.Writer) ([]string, func() error, error) {
	if host == "" {
		return []string{filepath.Join(folder, "worker")}, func() error { return nil }, nil
	}
	remote, err := output(ctx, lab.Bench(), "ssh", host, "mktemp -d /tmp/ingress-bench.XXXXXXXXXX")
	if err != nil {
		return nil, nil, err
	}
	if !remoteScratch.MatchString(remote) {
		return nil, nil, fmt.Errorf("Unexpected remote scratch directory")
	}
	cleanup := func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		return invoke(ctx, lab.Bench(), nil, nil, errOut, errOut, "ssh", host, "rm -rf -- "+remote)
	}
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, nil, errors.Join(err, cleanup())
	}
	args := []string{"scp", "-q"}
	for _, entry := range entries {
		args = append(args, filepath.Join(folder, entry.Name()))
	}
	args = append(args, host+":"+remote+"/")
	if err = invoke(ctx, lab.Bench(), nil, nil, errOut, errOut, args...); err != nil {
		return nil, nil, errors.Join(err, cleanup())
	}
	return []string{"ssh", host, "cd " + remote + " && exec ./worker"}, cleanup, nil
}

// writePlan preserves the complete settings whenever the native image ID arrives.
func writePlan(path string, plan report.Plan) error {
	data, err := json.MarshalIndent(plan, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0600)
}

// execute saves each completed sample immediately so failed runs remain inspectable.
func (c *Command) execute(ctx context.Context, selected map[string]int, order []string, baseline *report.Plan, out, errOut io.Writer) (dest string, result error) {
	if c.Host == "" && runtime.GOOS != "linux" {
		return "", fmt.Errorf("Use --host USER@HOST to run on a Linux Docker host")
	}
	if c.Host != "" && !sshHost.MatchString(c.Host) {
		return "", fmt.Errorf("Use an SSH host or alias")
	}
	workload, err := workloadHash(c.Profile, c.Heap)
	if err != nil {
		return "", err
	}
	plan := report.Plan{
		Runtime: "go", Native: true, Schema: 2, Profile: c.Profile, Heap: c.Heap,
		Controls:     map[string]string{"traefik": lab.Traefik, "caddy": lab.Caddy, "nginx": lab.Nginx},
		ControlOrder: []string{"traefik", "caddy", "nginx"},
		Workload:     workload, Image: lab.Nginx, Cases: selected, Order: order,
		Seconds: *c.Seconds, Repeat: *c.Repeat,
	}
	if baseline != nil {
		if err = report.CheckPlan(plan, *baseline); err != nil {
			return "", err
		}
	}
	plan.Started = time.Now().UTC().Format("20060102T150405.000000Z")
	dest = filepath.Join(lab.Bench(), "results", plan.Started)
	if err = lab.CreateOutput(dest); err != nil {
		return "", err
	}
	fmt.Fprintln(out, "Recording", dest)
	folder, err := os.MkdirTemp("/tmp", "ingress-bench-")
	if err != nil {
		return dest, err
	}
	defer func() { result = errors.Join(result, os.RemoveAll(folder)) }()
	if err = packageNative(folder, c.Profile, c.Heap); err != nil {
		return dest, err
	}
	plan.Commit, err = output(ctx, lab.Bench(), "git", "rev-parse", "HEAD")
	if err != nil {
		return dest, err
	}
	dirty, err := output(ctx, lab.Bench(), "git", "status", "--porcelain", "--", "..")
	if err != nil {
		return dest, err
	}
	plan.Dirty = dirty != ""
	plan.Arch, plan.Go, plan.BinarySHA256, err = build(ctx, folder, c.Host, errOut)
	if err != nil {
		return dest, err
	}
	plan.Build = "CGO_ENABLED=0 go build -trimpath"
	for _, path := range []string{filepath.Join(folder, "plan.json"), filepath.Join(dest, "plan.json")} {
		if err = writePlan(path, plan); err != nil {
			return dest, err
		}
	}
	args, cleanup, err := workerCommand(ctx, folder, c.Host, errOut)
	if err != nil {
		return dest, err
	}
	defer func() { result = errors.Join(result, cleanup()) }()
	samples, err := os.OpenFile(filepath.Join(dest, "samples.jsonl"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return dest, err
	}
	defer func() { result = errors.Join(result, samples.Close()) }()
	workerCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	proc := exec.CommandContext(workerCtx, args[0], args[1:]...)
	// A signal sent to the local SSH client does not reliably reach a remote
	// worker. Closing stdin reaches both local and SSH workers before cleanup.
	input, err := proc.StdinPipe()
	if err != nil {
		return dest, err
	}
	defer input.Close()
	proc.Cancel = input.Close
	proc.WaitDelay = 45 * time.Second
	proc.Dir = folder
	proc.Stderr = errOut
	stream, err := proc.StdoutPipe()
	if err != nil {
		return dest, err
	}
	defer stream.Close()
	if err = proc.Start(); err != nil {
		return dest, err
	}
	defer func() {
		if proc.ProcessState == nil {
			cancel()
			_ = stream.Close()
			_ = proc.Wait()
		}
	}()
	scanner := bufio.NewScanner(stream)
	scanner.Buffer(make([]byte, 65536), 256<<20)
	for scanner.Scan() {
		var row map[string]any
		if err = json.Unmarshal(scanner.Bytes(), &row); err != nil {
			return dest, err
		}
		if row["kind"] == "start" {
			fmt.Fprintf(out, "Trial %.0f  %s  %s\n", row["trial"], row["mode"], row["engine"])
			continue
		}
		if row["kind"] == "image" {
			plan.NativeImage, _ = row["id"].(string)
			if err = writePlan(filepath.Join(dest, "plan.json"), plan); err != nil {
				return dest, err
			}
			continue
		}
		if row["kind"] == "sample" {
			if _, ok := row["cpu_profile"]; ok {
				if err = saveProfiles(dest, row, c.Heap); err != nil {
					return dest, err
				}
			}
		}
		if err = report.WriteSample(samples, row); err != nil {
			return dest, err
		}
		if err = samples.Sync(); err != nil {
			return dest, err
		}
		if row["kind"] == "sample" {
			result := lab.Number(number(row["rate"]), 0) + "/s"
			if strings.HasPrefix(fmt.Sprint(row["mode"]), "hold") {
				result = lab.Number(number(row["verified"]), 0) + " verified"
			}
			fmt.Fprintf(out, "  %s  p99 %.2f ms  %v errors\n", result, number(row["p99_us"])/1000, row["errors"])
		}
	}
	if err = scanner.Err(); err != nil {
		return dest, err
	}
	if err = proc.Wait(); err != nil {
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		return dest, fmt.Errorf("run incomplete, raw samples kept in %s: %w", dest, err)
	}
	return dest, nil
}

// number reads numeric driver fields for progress output.
func number(value any) float64 {
	v, _ := value.(float64)
	return v
}
