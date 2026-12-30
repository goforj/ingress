package soak

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/goforj/ingress/scripts/internal/lab"
	"goforj.dev/command"
)

// issuer requests short-lived certificates so renewal is observable during a soak.
const issuer = "issuer.lab.test {\n    tls internal\n    acme_server {\n        lifetime 15m\n    }\n}\n"

// Command runs the deployable image and pinned controls at bounded rates.
type Command struct {
	Minutes int
	Output  string
	Image   string
	Driver  string
}

// Define retains the soak runner's duration and prebuilt input options.
func (c *Command) Define(cmd *command.Command) {
	cmd.Name("soak").Summary("Run paced ingress traffic on a Linux Docker host")
	cmd.Example("Check one route switch", "./bench/run soak --minutes 1")
	cmd.Flag(&c.Minutes).Placeholder("n").Default(240).Help("Duration in minutes (1 to 1440)")
	cmd.Flag(&c.Output).Placeholder("dir").Validate(lab.NonEmpty).Help("New result directory")
	cmd.Flag(&c.Image).Placeholder("image").Validate(lab.NonEmpty).Help("Use an existing GoForj image instead of building")
	cmd.Flag(&c.Driver).Placeholder("path").Validate(lab.NonEmpty).Help("Use an existing Linux driver")
}

// Run validates before building and preserves cleanup when a termination signal arrives.
func (c *Command) Run(cmd *command.Command) error {
	if c.Minutes < 1 || c.Minutes > 1440 {
		return lab.Usagef("use 1 to 1440 minutes")
	}
	if runtime.GOOS != "linux" {
		return lab.Usagef("run on a Linux Docker host with cgroup v2")
	}
	if s, e := os.Stat("/sys/fs/cgroup/cgroup.controllers"); e != nil || !s.Mode().IsRegular() {
		return lab.Usagef("run on a Linux Docker host with cgroup v2")
	}
	if c.Output == "" {
		c.Output = filepath.Join(lab.Bench(), "results", time.Now().UTC().Format("soak-20060102T150405Z"))
	}
	if _, e := os.Lstat(c.Output); e == nil {
		return lab.Usagef("output directory already exists: %s", c.Output)
	} else if !os.IsNotExist(e) {
		return e
	}
	scratch, e := os.MkdirTemp("/tmp", "ingress-driver-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(scratch)
	r := newRunner(cmd.Context(), cmd.Stdout())
	if e = r.build(c, scratch); e != nil {
		return e
	}
	output, e := filepath.Abs(c.Output)
	if e != nil {
		return e
	}
	if e = lab.CreateOutput(output); e != nil {
		return e
	}
	if e = r.execute(c, output); e != nil {
		return e
	}
	text, passed, e := save(output)
	if e != nil {
		return e
	}
	if _, e = io.WriteString(cmd.Stdout(), text); e != nil {
		return e
	}
	if !passed {
		return lab.ErrFailed
	}
	return nil
}

// runner isolates external operations so orchestration can be checked without Docker.
type runner struct {
	ctx             context.Context
	out             io.Writer
	dockerFn        func(...string) (string, error)
	waitFn          func(int64) error
	resourcesFn     func(string, string) (map[string]any, error)
	pathsFn         func(string) (string, string, error)
	processFn       func(string, string, []string, ...string) (string, error)
	cleanupDockerFn func(...string) (string, error)
	cleanups        []func() error
}

// process bounds external operations and returns useful stderr on failure.
func process(ctx context.Context, dir, name string, env []string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	if env != nil {
		cmd.Env = env
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	data, e := cmd.Output()
	if e != nil {
		if stderr.Len() > 0 {
			return "", fmt.Errorf("%s: %s", name, strings.TrimSpace(stderr.String()))
		}
		return "", e
	}
	return strings.TrimSpace(string(data)), nil
}

// newRunner binds cancellation and command timeouts to each external operation.
func newRunner(ctx context.Context, out io.Writer) *runner {
	r := &runner{ctx: ctx, out: out}
	r.processFn = func(dir, name string, env []string, args ...string) (string, error) {
		if name == "openssl" {
			bounded, cancel := context.WithTimeout(ctx, 15*time.Second)
			defer cancel()
			return process(bounded, dir, name, env, args...)
		}
		return process(ctx, dir, name, env, args...)
	}
	r.dockerFn = func(args ...string) (string, error) {
		bounded, cancel := context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
		return process(bounded, "", "docker", nil, args...)
	}
	r.cleanupDockerFn = func(args ...string) (string, error) {
		bounded, cancel := context.WithTimeout(context.WithoutCancel(ctx), 60*time.Second)
		defer cancel()
		return process(bounded, "", "docker", nil, args...)
	}
	r.waitFn = func(at int64) error {
		timer := time.NewTimer(max(0, time.Until(time.Unix(at, 0))))
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
			return nil
		}
	}
	r.resourcesFn = resources
	r.pathsFn = r.resourcePaths
	return r
}

// cleanup unwinds containers before their networks even after cancellation.
func (r *runner) cleanup() error {
	var failures []error
	for i := len(r.cleanups) - 1; i >= 0; i-- {
		failures = append(failures, r.cleanups[i]())
	}
	r.cleanups = nil
	return errors.Join(failures...)
}

// remove gives every cleanup an uncancelled timeout and identifies failures by resource.
func (r *runner) remove(args ...string) error {
	_, err := r.cleanupDockerFn(args...)
	if err != nil {
		return fmt.Errorf("cleanup docker %s: %w", strings.Join(args, " "), err)
	}
	return nil
}

// start applies equal resource limits without publishing any host ports.
func (r *runner) start(net, role string, args ...string) (string, error) {
	name := net + "-" + role
	base := []string{
		"run", "-d", "--name", name, "--network", net, "--network-alias", role, "--cpus", "1",
		"--memory", "256m", "--memory-swap", "256m", "--log-driver", "json-file", "--log-opt",
		"max-size=12m", "--log-opt", "max-file=2", "-e", "GOMAXPROCS=1",
	}
	cid, e := r.dockerFn(append(base, args...)...)
	if e != nil {
		return "", e
	}
	r.cleanups = append(r.cleanups, func() error { return r.remove("rm", "-fv", cid) })
	return name, nil
}

// manage invokes the image's own management interface.
func (r *runner) manage(name string, args ...string) (string, error) {
	return r.dockerFn(append([]string{"exec", name, "ingress"}, args...)...)
}

// register switches only the fixture hostname's upstream.
func (r *runner) register(name string, port int) error {
	_, e := r.manage(name, "register", "--project", "lab", "--domain", "fixture.test", "--upstream", fmt.Sprintf("backend:%d", port))
	return e
}

// ready retries startup failures while respecting cancellation.
func (r *runner) ready(fn func() (string, error)) (string, error) {
	var e error
	for attempt := 0; attempt < 30; attempt++ {
		var s string
		s, e = fn()
		if e == nil {
			return s, nil
		}
		if attempt < 29 {
			if e = r.waitFn(time.Now().Unix() + 1); e != nil {
				return "", e
			}
		}
	}
	return "", e
}

// target retains the resources created for one isolated proxy.
type target struct{ net, proxy, cert, proc, group string }

// prepare builds isolated networks and certificates for one proxy.
func (r *runner) prepare(path, engine string, images map[string]string, driver string) (target, error) {
	var t target
	var nonce [6]byte
	if _, e := rand.Read(nonce[:]); e != nil {
		return t, e
	}
	t.net = "ingress-soak-" + hex.EncodeToString(nonce[:])
	network, e := r.dockerFn("network", "create", "--internal", t.net)
	if e != nil {
		return t, e
	}
	r.cleanups = append(r.cleanups, func() error { return r.remove("network", "rm", network) })
	if e = os.Mkdir(path, 0755); e != nil {
		return t, e
	}
	t.cert = filepath.Join(path, "cert.pem")
	if _, e = r.start(t.net, "backend", "-v", driver+":/app:ro", "--entrypoint", "/app", images["nginx"], "soak-backend"); e != nil {
		return t, e
	}
	if engine == "go" {
		if e = os.WriteFile(filepath.Join(path, "Issuer"), []byte(issuer), 0644); e != nil {
			return t, e
		}
		ca, e := r.start(t.net, "issuer.lab.test", "-v", path+"/Issuer:/etc/caddy/Caddyfile:ro", lab.Caddy)
		if e != nil {
			return t, e
		}
		if _, e = r.ready(func() (string, error) {
			return r.dockerFn("cp", ca+":/data/caddy/pki/authorities/local/root.crt", t.cert)
		}); e != nil {
			return t, e
		}
		t.proxy, e = r.start(
			t.net, "proxy", "--network-alias", "fixture.test", "-v", t.cert+":/etc/ingress/ca.pem:ro",
			"-e", "INGRESS_ACME_DIRECTORY=https://issuer.lab.test/acme/local/directory", images[engine],
		)
		if e != nil {
			return t, e
		}
		if _, e = r.ready(func() (string, error) { return r.manage(t.proxy, "health") }); e != nil {
			return t, e
		}
		if e = r.register(t.proxy, 7000); e != nil {
			return t, e
		}
		if _, e = r.manage(t.proxy, "register", "--project", "lab", "--listeners", `{"tcp:9000":"backend:7000","udp:9000":"backend:7000"}`); e != nil {
			return t, e
		}
		if _, e = r.ready(func() (string, error) { return r.manage(t.proxy, "status", "--domain", "fixture.test") }); e != nil {
			return t, e
		}
	} else {
		if _, e = r.processFn(
			"", "openssl", nil, "req", "-x509", "-newkey", "ec", "-pkeyopt",
			"ec_paramgen_curve:prime256v1", "-nodes", "-days", "2", "-keyout",
			filepath.Join(path, "key.pem"), "-out", t.cert, "-subj", "/CN=fixture.test", "-addext",
			"subjectAltName=DNS:fixture.test",
		); e != nil {
			return t, e
		}
		filename, config, args := lab.Control(engine, true)
		if engine == "nginx" {
			filename = "nginx.conf"
			config = strings.ReplaceAll(
				strings.ReplaceAll(strings.ReplaceAll(lab.NginxConfig, "listen 8080;", ""), "listen 8443 ssl;", "listen 443 ssl;"),
				"http {", "http {\n server { listen 80; return 308 https://$host$request_uri; }",
			)
			args = []string{"--entrypoint", "nginx", "-c", "/nginx.conf", "-g", "daemon off;"}
		}
		if e = os.WriteFile(filepath.Join(path, filename), []byte(config), 0644); e != nil {
			return t, e
		}
		launch := []string{"-v", path + ":/cert:ro", "-v", filepath.Join(path, filename) + ":/" + filename + ":ro"}
		launch = append(launch, args[:2]...)
		launch = append(launch, images[engine])
		launch = append(launch, args[2:]...)
		t.proxy, e = r.start(t.net, "proxy", launch...)
		if e != nil {
			return t, e
		}
	}
	t.proc, t.group, e = r.pathsFn(t.proxy)
	return t, e
}

// resourcePaths resolves the host cgroup belonging to a proxy container.
func (r *runner) resourcePaths(proxy string) (string, string, error) {
	pid, e := r.dockerFn("inspect", "-f", "{{.State.Pid}}", proxy)
	if e != nil {
		return "", "", e
	}
	proc := filepath.Join("/proc", pid)
	data, e := os.ReadFile(filepath.Join(proc, "cgroup"))
	if e != nil {
		return "", "", e
	}
	parts := strings.Split(string(data), "0::")
	return proc, "/sys/fs/cgroup" + strings.TrimSpace(parts[len(parts)-1]), nil
}

// readPairs parses kernel counters without silently discarding malformed values.
func readPairs(path string) (map[string]int64, error) {
	data, e := os.ReadFile(path)
	if e != nil {
		return nil, e
	}
	m := map[string]int64{}
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return nil, fmt.Errorf("invalid counters in %s", path)
		}
		n, e := strconv.ParseInt(fields[1], 10, 64)
		if e != nil {
			return nil, e
		}
		m[fields[0]] = n
	}
	return m, nil
}

// readCount parses single-value cgroup counters.
func readCount(path string) (int64, error) {
	data, e := os.ReadFile(path)
	if e != nil {
		return 0, e
	}
	return strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64)
}

// resources retains optional fd and socket data when host permissions permit it.
func resources(proc, group string) (map[string]any, error) {
	memory, e := readPairs(filepath.Join(group, "memory.stat"))
	if e != nil {
		return nil, e
	}
	events, e := readPairs(filepath.Join(group, "memory.events"))
	if e != nil {
		return nil, e
	}
	cpu, e := readPairs(filepath.Join(group, "cpu.stat"))
	if e != nil {
		return nil, e
	}
	for _, required := range []struct {
		values map[string]int64
		key    string
	}{{memory, "anon"}, {events, "oom_kill"}, {cpu, "usage_usec"}} {
		if _, ok := required.values[required.key]; !ok {
			return nil, fmt.Errorf("missing kernel counter %s", required.key)
		}
	}
	total, e := readCount(filepath.Join(group, "memory.current"))
	if e != nil {
		return nil, e
	}
	tasks, e := readCount(filepath.Join(group, "pids.current"))
	if e != nil {
		return nil, e
	}
	row := map[string]any{
		"anon_bytes":   memory["anon"],
		"socket_bytes": memory["sock"],
		"memory_bytes": total,
		"cpu_us":       cpu["usage_usec"],
		"throttled_us": cpu["throttled_usec"],
		"oom_kills":    events["oom_kill"],
		"tasks":        tasks,
	}
	fds, e := os.ReadDir(filepath.Join(proc, "fd"))
	if e == nil {
		row["open_fds"] = len(fds)
	} else if !os.IsPermission(e) {
		return nil, e
	}
	socketValues := map[string]int{}
	permitted := true
	for _, proto := range []string{"tcp", "udp"} {
		n := 0
		for _, ip := range []string{"", "6"} {
			data, e := os.ReadFile(filepath.Join(proc, "net", proto+ip))
			if os.IsNotExist(e) {
				continue
			}
			if os.IsPermission(e) {
				permitted = false
				break
			}
			if e != nil {
				return nil, e
			}
			lines := strings.Split(strings.TrimSpace(string(data)), "\n")
			for _, line := range lines[1:] {
				fields := strings.Fields(line)
				if len(fields) < 4 {
					return nil, fmt.Errorf("invalid %s socket table", proto)
				}
				if proto == "udp" || fields[3] == "01" {
					n++
				}
			}
		}
		socketValues[proto+"_sockets"] = n
	}
	if permitted {
		for k, v := range socketValues {
			row[k] = v
		}
	}
	return row, nil
}

// fingerprint hashes the exact executable rather than a removed source script.
func fingerprint(path string) (string, error) {
	f, e := os.Open(path)
	if e != nil {
		return "", e
	}
	defer f.Close()
	h := sha256.New()
	if _, e = io.Copy(h, f); e != nil {
		return "", e
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// build preserves supplied inputs and builds only missing driver or image artifacts.
func (r *runner) build(c *Command, scratch string) error {
	var e error
	if c.Driver != "" {
		c.Driver, e = filepath.Abs(c.Driver)
		if e != nil {
			return e
		}
		if _, e = os.Stat(c.Driver); e != nil {
			return e
		}
	} else {
		c.Driver = filepath.Join(scratch, "driver")
		env := lab.DriverEnv(os.Environ(), runtime.GOARCH)
		if _, e = r.processFn(lab.Bench(), "go", env, "build", "-mod=readonly", "-trimpath", "-o", c.Driver, "."); e != nil {
			return e
		}
	}
	if c.Image == "" {
		c.Image, e = r.processFn(lab.Root(), "docker", nil, "build", "--quiet", ".")
	}
	return e
}

// execute records evidence before traffic and always unwinds allocated resources.
func (r *runner) execute(c *Command, output string) (err error) {
	tmp, e := os.MkdirTemp("/tmp", "ingress-soak-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(tmp)
	defer func() { err = errors.Join(err, r.cleanup()) }()
	images := map[string]string{"go": c.Image, "nginx": lab.Nginx, "caddy": lab.Caddy, "traefik": lab.Traefik}
	targets := map[string]target{}
	ids := map[string]string{}
	for _, engine := range current {
		t, e := r.prepare(filepath.Join(tmp, engine), engine, images, c.Driver)
		if e != nil {
			return e
		}
		targets[engine] = t
		id, e := r.dockerFn("inspect", "-f", "{{.Image}}", t.proxy)
		if e != nil {
			return e
		}
		ids[engine] = id
	}
	start := time.Now().Unix() + 15
	driverHash, e := fingerprint(c.Driver)
	if e != nil {
		return e
	}
	executable, e := os.Executable()
	if e != nil {
		return e
	}
	runnerHash, e := fingerprint(executable)
	if e != nil {
		return e
	}
	arch, e := r.processFn("", "uname", nil, "-m")
	if e != nil {
		return e
	}
	kernel, e := r.processFn("", "uname", nil, "-r")
	if e != nil {
		return e
	}
	version, e := r.dockerFn("version", "--format", "{{.Server.Version}}")
	if e != nil {
		return e
	}
	p := map[string]any{
		"start":         start,
		"minutes":       c.Minutes,
		"images":        images,
		"image_ids":     ids,
		"arch":          arch,
		"kernel":        kernel,
		"driver_sha256": driverHash,
		"runner_sha256": runnerHash,
		"docker":        version,
	}
	data, e := json.MarshalIndent(p, "", "  ")
	if e != nil {
		return e
	}
	if e = os.WriteFile(filepath.Join(output, "plan.json"), append(data, '\n'), 0644); e != nil {
		return e
	}
	clients := map[string]string{}
	for _, engine := range current {
		t := targets[engine]
		client, e := r.start(
			t.net, "client", "-v", c.Driver+":/app:ro", "-v", t.cert+":/lab/cert.pem:ro", "--entrypoint",
			"/app", lab.Nginx, "soak", engine, strconv.FormatInt(start, 10), strconv.Itoa(c.Minutes),
		)
		if e != nil {
			return e
		}
		clients[engine] = client
	}
	fmt.Fprintf(r.out, "Starting soak. Results in %s\n", output)
	f, e := os.Create(filepath.Join(output, "samples.jsonl"))
	if e != nil {
		return e
	}
	defer f.Close()
	encoder := json.NewEncoder(f)
	for minute := 0; minute <= c.Minutes; minute++ {
		delay := int64(2)
		if minute == c.Minutes {
			delay = 7
		}
		if e = r.waitFn(start + int64(minute)*60 + delay); e != nil {
			return e
		}
		for _, engine := range current {
			t := targets[engine]
			row, e := r.resourcesFn(t.proc, t.group)
			if e != nil {
				return e
			}
			row["engine"], row["minute"], row["time"] = engine, minute, time.Now().Unix()
			if engine == "go" {
				s, e := r.manage(t.proxy, "status", "--domain", "fixture.test")
				if e != nil {
					if r.ctx.Err() != nil {
						return r.ctx.Err()
					}
					row["certificate_error"] = true
				} else {
					var status map[string]any
					if e = json.Unmarshal([]byte(s), &status); e != nil {
						return e
					}
					row["expires"] = status["expires"]
				}
			}
			if minute > 0 {
				s, e := r.dockerFn("logs", "--tail", "1", clients[engine])
				if e != nil {
					return e
				}
				var line struct {
					Minute  int             `json:"minute"`
					Traffic json.RawMessage `json:"traffic"`
				}
				if e = json.Unmarshal([]byte(s), &line); e != nil {
					return e
				}
				if line.Minute != minute {
					return fmt.Errorf("%s missing minute %d", engine, minute)
				}
				row["traffic"] = line.Traffic
			}
			if e = encoder.Encode(row); e != nil {
				return e
			}
		}
		if minute%interval == 0 && minute < c.Minutes {
			if e = r.waitFn(start + int64(minute)*60 + 25); e != nil {
				return e
			}
			port := 7000
			if minute/interval%2 == 0 {
				port = 7001
			}
			if e = r.register(targets["go"].proxy, port); e != nil {
				return e
			}
			if _, e = r.manage(targets["go"].proxy, "drain", "--domain", "fixture.test"); e != nil {
				return e
			}
		}
		if minute%15 == 0 {
			fmt.Fprintln(r.out, "Sampled minute", minute)
		}
	}
	for _, engine := range current {
		s, e := r.dockerFn("wait", clients[engine])
		if e != nil {
			return e
		}
		if s != "0" {
			return fmt.Errorf("%s driver failed", engine)
		}
	}
	return nil
}
