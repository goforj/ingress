package benchmark

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/goforj/ingress/scripts/internal/lab"
	"github.com/goforj/ingress/scripts/internal/report"
)

// worker owns one isolated network and its JSON event stream.
type worker struct {
	out, errOut     io.Writer
	folder, network string
	plan            report.Plan
}

// docker bounds Docker control calls so failed daemons cannot hang cleanup indefinitely.
func (w *worker) docker(ctx context.Context, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 180*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Stderr = w.errOut
	data, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("docker %s: %w", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(data)), nil
}

// cleanup invokes Docker independently of the cancelled measurement context.
func (w *worker) cleanup(args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_, err := w.docker(ctx, args...)
	return err
}

// emit keeps worker stdout restricted to complete JSON records.
func (w *worker) emit(row map[string]any) error { return json.NewEncoder(w.out).Encode(row) }

// cpuTimes excludes scheduling counters from the CPU accounting sample.
func cpuTimes(group string) (map[string]int64, error) {
	data, err := os.ReadFile(filepath.Join(group, "cpu.stat"))
	if err != nil {
		return nil, err
	}
	values := map[string]int64{}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		if !slices.Contains([]string{"usage_usec", "user_usec", "system_usec"}, fields[0]) {
			continue
		}
		value, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil {
			return nil, err
		}
		values[fields[0]] = value
	}
	if len(values) != 3 {
		return nil, fmt.Errorf("incomplete CPU accounting in %s", group)
	}
	return values, nil
}

// cgroup resolves the container's unified Linux accounting directory.
func (w *worker) cgroup(ctx context.Context, name string) (string, error) {
	pid, err := w.docker(ctx, "inspect", "-f", "{{.State.Pid}}", name)
	if err != nil {
		return "", err
	}
	if _, err = strconv.Atoi(pid); err != nil {
		return "", err
	}
	data, err := os.ReadFile("/proc/" + pid + "/cgroup")
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(data), "\n") {
		if path, ok := strings.CutPrefix(line, "0::"); ok {
			return "/sys/fs/cgroup" + path, nil
		}
	}
	return "", fmt.Errorf("container %s has no cgroup v2 accounting", name)
}

// containerArgs keeps client, backend and proxy resource limits identical to saved runs.
func (w *worker) containerArgs(role, image string, args []string, profile bool) ([]string, error) {
	cpus := map[string]int{"backend": 3, "proxy": 2, "client": 4}[role]
	name := w.network + "-" + role
	cmd := []string{
		"run", "--name", name, "--network", w.network, "--network-alias", role,
		"--cpus", strconv.Itoa(cpus), "--memory", "4g", "--ulimit", "nofile=400000:400000",
		"--sysctl", "net.ipv4.ip_local_port_range=10240 65535",
		"-e", fmt.Sprintf("GOMAXPROCS=%d", cpus), "-v", w.folder + "/app:/app:ro",
	}
	if role == "proxy" {
		cmd = append(cmd, "-v", w.folder+"/cert:/cert:ro", "-v", w.folder+"/active.conf:/nginx.conf:ro")
	}
	if role == "client" {
		cmd = append(cmd, "-v", w.folder+"/cert/cert.pem:/lab/cert.pem:ro")
	} else {
		cmd = append(cmd, "-d")
	}
	if profile {
		cmd = append(cmd, "-v", w.folder+"/measure:/measure", "-e", "INGRESS_PROFILE=1")
	}
	if slices.Equal(args, []string{"native"}) {
		cmd = append(cmd, "-v", w.folder+"/policy:/etc/forj:ro", w.network)
	} else if len(args) > 0 && slices.Contains([]string{"caddy", "traefik"}, args[0]) {
		filename, config, control := lab.Control(args[0], w.plan.Native)
		if err := os.WriteFile(filepath.Join(w.folder, filename), []byte(config), 0600); err != nil {
			return nil, err
		}
		cmd = append(cmd, "-v", w.folder+"/"+filename+":/"+filename+":ro")
		cmd = append(cmd, control[:2]...)
		cmd = append(cmd, image)
		cmd = append(cmd, control[2:]...)
	} else if slices.Equal(args, []string{"nginx"}) {
		cmd = append(cmd, "--entrypoint", "nginx", image, "-c", "/nginx.conf", "-g", "daemon off;")
	} else {
		cmd = append(cmd, "--entrypoint", "/app", image, role)
		cmd = append(cmd, args...)
	}
	return cmd, nil
}

// startContainer verifies detached startup before registering the native routes.
func (w *worker) startContainer(ctx context.Context, role, image string, args []string, profile bool) error {
	cmd, err := w.containerArgs(role, image, args, profile)
	if err != nil {
		return err
	}
	startCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if _, err = w.docker(startCtx, cmd...); err != nil {
		return err
	}
	timer := time.NewTimer(500 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
	}
	name := w.network + "-" + role
	running, err := w.docker(ctx, "inspect", "-f", "{{.State.Running}}", name)
	if err != nil {
		return err
	}
	if running != "true" {
		logs, _ := w.docker(ctx, "logs", name)
		return fmt.Errorf("container %s stopped: %s", name, logs)
	}
	if slices.Equal(args, []string{"native"}) {
		for _, flag := range [][2]string{{"--domain", "fixture.test"}, {"--listen", "tcp:9000"}, {"--listen", "udp:9000"}} {
			if _, err = w.docker(ctx, "exec", name, "ingress", "register", "--project", "lab", flag[0], flag[1], "--upstream", "backend:7000"); err != nil {
				return err
			}
		}
	}
	return nil
}

// activeConfig applies the native HTTPS routing and required connection capacity.
func activeConfig(config string, native bool, clients int) string {
	if native {
		config = strings.ReplaceAll(config, "listen 8080;", "listen 443 ssl;")
		config = strings.ReplaceAll(config, "listen 8443 ssl;", "")
		config = strings.ReplaceAll(config, "http {", "http {\n server { listen 80; return 308 https://$host$request_uri; }")
		config = strings.ReplaceAll(
			config, "proxy_set_header Connection",
			"proxy_set_header Host $host;\n   proxy_set_header X-Real-IP $remote_addr;\n   proxy_set_header X-Forwarded-Port 443;\n   proxy_set_header Connection",
		)
	}
	return strings.ReplaceAll(config, "worker_connections 2048", fmt.Sprintf("worker_connections %d", max(2048, clients*2)))
}

// measure samples proxy cgroup counters only after the client reports warmup completion.
func (w *worker) measure(ctx context.Context, engine, mode string, clients int) (result map[string]any, err error) {
	if err = os.WriteFile(filepath.Join(w.folder, "active.conf"), []byte(activeConfig(lab.NginxConfig, w.plan.Native, clients)), 0600); err != nil {
		return nil, err
	}
	var args []string
	if engine == "nginx" {
		args = []string{"nginx"}
	}
	if w.plan.Native && engine == "go" {
		args = []string{"native"}
	}
	if engine == "caddy" || engine == "traefik" {
		args = []string{engine}
	}
	profile := w.plan.Profile && engine == "go"
	if profile {
		if err = os.MkdirAll(filepath.Join(w.folder, "measure"), 0755); err != nil {
			return nil, err
		}
		if err = os.Remove(filepath.Join(w.folder, "measure/probe")); err != nil && !os.IsNotExist(err) {
			return nil, err
		}
	}
	image := w.plan.Image
	if pinned, ok := w.plan.Controls[engine]; ok {
		image = pinned
	}
	defer func() {
		err = errors.Join(err, w.cleanup("rm", "-fv", w.network+"-proxy"))
	}()
	if err = w.startContainer(ctx, "proxy", image, args, profile); err != nil {
		return nil, err
	}
	group, err := w.cgroup(ctx, w.network+"-proxy")
	if err != nil {
		return nil, err
	}
	clientMode := mode
	if w.plan.Native && engine == "traefik" && mode == "http" {
		clientMode = "redirect301"
	}
	clientArgs := []string{clientMode, strconv.Itoa(clients), strconv.Itoa(w.plan.Seconds)}
	if w.plan.Native {
		clientArgs = append(clientArgs, "native")
	}
	cmdArgs, err := w.containerArgs("client", w.plan.Image, clientArgs, profile)
	if err != nil {
		return nil, err
	}
	proc := exec.CommandContext(ctx, "docker", cmdArgs...)
	proc.Stderr = w.errOut
	stdout, err := proc.StdoutPipe()
	if err != nil {
		return nil, err
	}
	defer func() {
		err = errors.Join(err, w.cleanup("rm", "-fv", w.network+"-client"))
	}()
	if err = proc.Start(); err != nil {
		return nil, err
	}
	reader := bufio.NewReader(stdout)
	ready, readErr := reader.ReadString('\n')
	if readErr != nil || strings.TrimSpace(ready) != "ready" {
		logs, _ := w.docker(ctx, "logs", w.network+"-proxy")
		fmt.Fprintln(w.errOut, logs[:min(len(logs), 500)])
		_ = proc.Process.Kill()
		_ = proc.Wait()
		return nil, fmt.Errorf("%s %s warmup failed", engine, mode)
	}
	before, err := cpuTimes(group)
	if err != nil {
		_ = proc.Process.Kill()
		_ = proc.Wait()
		return nil, err
	}
	result, peak, err := monitor(proc, reader, group)
	if err != nil {
		return nil, fmt.Errorf("%s %s failed: %w", engine, mode, err)
	}
	after, err := cpuTimes(group)
	if err != nil {
		return nil, err
	}
	if profile {
		data, err := os.ReadFile(filepath.Join(w.folder, "measure/cpu.pprof"))
		if err != nil {
			return nil, err
		}
		result["cpu_profile"] = base64.StdEncoding.EncodeToString(data)
	}
	result["peak_bytes"] = peak
	result["cpu_seconds"] = float64(after["usage_usec"]-before["usage_usec"]) / 1e6
	result["user_cpu_seconds"] = float64(after["user_usec"]-before["user_usec"]) / 1e6
	result["system_cpu_seconds"] = float64(after["system_usec"]-before["system_usec"]) / 1e6
	return result, nil
}

// driverResult requires exactly one result object after the warmup signal.
// A truncated or duplicated result must never become a completed measurement.
func driverResult(reader io.Reader) (map[string]any, error) {
	var result map[string]any
	decoder := json.NewDecoder(reader)
	if err := decoder.Decode(&result); err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("missing driver result")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, errors.New("unexpected data after driver result")
	}
	return result, nil
}

// monitor samples memory while the driver runs and reaps it on every exit.
// Wait must follow the last read because it closes the stdout pipe.
func monitor(proc *exec.Cmd, reader io.Reader, group string) (map[string]any, int64, error) {
	type reading struct {
		result map[string]any
		err    error
	}
	done := make(chan reading, 1)
	go func() {
		result, err := driverResult(reader)
		if err != nil {
			_ = proc.Process.Kill()
		}
		done <- reading{result, errors.Join(err, proc.Wait())}
	}()
	var peak int64
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		current, err := memoryBytes(group)
		if err != nil {
			_ = proc.Process.Kill()
			<-done
			return nil, 0, err
		}
		peak = max(peak, current)
		select {
		case sample := <-done:
			return sample.result, peak, sample.err
		case <-ticker.C:
		}
	}
}

// memoryBytes reads the cgroup counter without substituting zero on a failed sample.
func memoryBytes(group string) (int64, error) {
	data, err := os.ReadFile(filepath.Join(group, "memory.current"))
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64)
}

// headroom rejects a capacity run before exhausting host connection tracking.
func headroom(folder string) error {
	count, err := os.ReadFile(filepath.Join(folder, "nf_conntrack_count"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	limit, err := os.ReadFile(filepath.Join(folder, "nf_conntrack_max"))
	if err != nil {
		return err
	}
	current, err := strconv.ParseInt(strings.TrimSpace(string(count)), 10, 64)
	if err != nil {
		return err
	}
	maximum, err := strconv.ParseInt(strings.TrimSpace(string(limit)), 10, 64)
	if err != nil {
		return err
	}
	if maximum-current < 110000 {
		return fmt.Errorf("Insufficient connection tracking headroom for 50,000 proxied connections")
	}
	return nil
}

// Worker executes the fixed copied plan and always attempts to remove its resources.
func Worker(ctx context.Context, out, errOut io.Writer) (result error) {
	folder, err := os.Getwd()
	if err != nil {
		return err
	}
	data, err := os.ReadFile("plan.json")
	if err != nil {
		return err
	}
	w := &worker{out: out, errOut: errOut, folder: folder}
	if err = json.Unmarshal(data, &w.plan); err != nil {
		return err
	}
	if _, err = os.Stat("/sys/fs/cgroup/cgroup.controllers"); err != nil {
		return fmt.Errorf("Run on a Linux Docker host with cgroup v2")
	}
	for _, engine := range w.plan.ControlOrder {
		if _, err = w.docker(ctx, "pull", w.plan.Controls[engine]); err != nil {
			return err
		}
	}
	kernel, err := output(ctx, folder, "uname", "-r")
	if err != nil {
		return err
	}
	arch, err := output(ctx, folder, "uname", "-m")
	if err != nil {
		return err
	}
	cpuInfo, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return err
	}
	model := "unknown"
	for _, line := range strings.Split(string(cpuInfo), "\n") {
		if strings.HasPrefix(line, "model name") {
			_, model, _ = strings.Cut(line, ":")
			model = strings.TrimSpace(model)
			break
		}
	}
	dockerVersion, err := w.docker(ctx, "version", "--format", "{{.Server.Version}}")
	if err != nil {
		return err
	}
	imageID, err := w.docker(ctx, "image", "inspect", "-f", "{{.Id}}", w.plan.Image)
	if err != nil {
		return err
	}
	if err = w.emit(map[string]any{
		"kind": "host", "arch": arch, "kernel": kernel, "cpus": runtime.NumCPU(), "cpu_model": model,
		"docker": dockerVersion, "image_id": imageID,
	}); err != nil {
		return err
	}
	if err = os.Mkdir("cert", 0700); err != nil {
		return err
	}
	if err = invoke(ctx, folder, nil, nil, errOut, errOut,
		"openssl", "req", "-x509", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:prime256v1",
		"-nodes", "-days", "1", "-keyout", "cert/key.pem", "-out", "cert/cert.pem",
		"-subj", "/CN=fixture.test", "-addext", "subjectAltName=DNS:fixture.test",
	); err != nil {
		return err
	}
	var random [6]byte
	if _, err = rand.Read(random[:]); err != nil {
		return err
	}
	w.network = fmt.Sprintf("ingress-bench-%x", random)
	if _, err = w.docker(ctx, "network", "create", "--internal", w.network); err != nil {
		return err
	}
	defer func() {
		result = errors.Join(result, w.cleanup("network", "rm", w.network))
	}()
	if w.plan.Native {
		if err = os.Mkdir("policy", 0700); err != nil {
			return err
		}
		if err = os.WriteFile("policy/ingress.yml", []byte("tls:\n  zones:\n    fixture.test:\n      certificate: /cert/cert.pem\n      key: /cert/key.pem\n"), 0600); err != nil {
			return err
		}
		archive, err := os.Open("native.tar")
		if err != nil {
			return err
		}
		buildCtx, cancel := context.WithTimeout(ctx, 300*time.Second)
		err = invoke(buildCtx, folder, nil, archive, io.Discard, errOut, "docker", "build", "--quiet", "-t", w.network, "-")
		cancel()
		_ = archive.Close()
		if err != nil {
			return err
		}
		defer func() { result = errors.Join(result, w.cleanup("image", "rm", w.network)) }()
		id, err := w.docker(ctx, "image", "inspect", "--format", "{{.Id}}", w.network)
		if err != nil {
			return err
		}
		if err = w.emit(map[string]any{"kind": "image", "id": id}); err != nil {
			return err
		}
	}
	defer func() {
		result = errors.Join(result, w.cleanup("rm", "-fv", w.network+"-backend"))
	}()
	if err = w.startContainer(ctx, "backend", w.plan.Image, nil, false); err != nil {
		return err
	}
	for i := 0; i < w.plan.Repeat; i++ {
		for _, mode := range w.plan.Order {
			engines := slices.Clone(lab.Engines(mode))
			if i%2 != 0 {
				slices.Reverse(engines)
			}
			for _, engine := range engines {
				if mode == "hold50k" {
					if err = headroom("/proc/sys/net/netfilter"); err != nil {
						return err
					}
				}
				if err = w.emit(map[string]any{"kind": "start", "engine": engine, "mode": mode, "trial": i + 1}); err != nil {
					return err
				}
				grace := 60
				if mode == "hold50k" {
					grace = 240
				}
				measureCtx, cancel := context.WithTimeout(ctx, time.Duration(w.plan.Seconds+grace)*time.Second)
				result, err := w.measure(measureCtx, engine, mode, w.plan.Cases[mode])
				cancel()
				if err != nil {
					return err
				}
				result["kind"] = "sample"
				result["engine"] = engine
				result["mode"] = mode
				result["trial"] = i + 1
				result["clients"] = w.plan.Cases[mode]
				if err = w.emit(result); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
