package benchmark

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/goforj/ingress/scripts/internal/lab"
	"github.com/goforj/ingress/scripts/internal/report"
	"goforj.dev/command"
)

// TestWorkloadClients checks default, inherited and explicitly overridden concurrency.
func TestWorkloadClients(t *testing.T) {
	selected, order, err := workloadClients(nil, nil, nil)
	if err != nil || !slices.Equal(order, defaults) || len(selected) != 10 {
		t.Fatalf("defaults: %v %v %v", selected, order, err)
	}
	if cases["tls2k"] != 2000 || slices.Contains(defaults, "tls2k") || slices.Contains(defaults, "hold50k") {
		t.Fatal("capacity cases must be opt-in")
	}
	for _, mode := range scalable {
		baseline := &report.Plan{Cases: map[string]int{mode: 4}}
		for _, count := range []int{1, 512, 2048} {
			selected, _, err = workloadClients([]string{mode}, &count, nil)
			if err != nil || selected[mode] != count {
				t.Fatalf("%s %d: %v %v", mode, count, selected, err)
			}
		}
		selected, _, err = workloadClients([]string{mode}, nil, baseline)
		if err != nil || selected[mode] != 4 {
			t.Fatalf("inherit: %v %v", selected, err)
		}
		count := 8
		selected, _, err = workloadClients([]string{mode}, &count, baseline)
		if err != nil || selected[mode] != 8 {
			t.Fatalf("override: %v %v", selected, err)
		}
	}
	selected, _, err = workloadClients([]string{"tls"}, nil, &report.Plan{Cases: map[string]int{"http": 4}})
	if err != nil || selected["tls"] != 512 {
		t.Fatalf("unmatched baseline: %v %v", selected, err)
	}
	for _, test := range []struct {
		names []string
		count int
	}{{nil, 1}, {[]string{"tls", "api"}, 1}, {[]string{"hold"}, 2}, {[]string{"http"}, 0}, {[]string{"api"}, 2049}} {
		if _, _, err = workloadClients(test.names, &test.count, nil); err == nil {
			t.Fatalf("accepted %v %d", test.names, test.count)
		}
	}
	if _, _, err = workloadClients([]string{"missing"}, nil, nil); err == nil {
		t.Fatal("accepted unknown case")
	}
}

// runCLI invokes the same command binding used by the launcher without process exits.
func runCLI(args ...string) error {
	app := command.New("benchmark")
	app.Root(&Command{})
	app.Streams(strings.NewReader(""), io.Discard, io.Discard)
	return app.Run(context.Background(), args)
}

// TestConflictingSettings rejects invalid settings before attempting host access.
func TestConflictingSettings(t *testing.T) {
	for _, args := range [][]string{
		{"--native"},
		{"--pooled"},
		{"--report", "run", "--seconds", "5"},
		{"--report", "run", "--host", "lab"},
		{"--report", "run", "--clients", "2"},
		{"--report", "run", "--heap"},
		{"--clients", "1"},
		{"--cases", "hold", "--clients", "2"},
		{"--cases", "http", "--clients", "0"},
		{"--cases", "api", "--clients", "2049"},
		{"--cases", "api", "--cases", "api"},
		{"--repeat", "0"},
		{"--seconds", "301"},
		{"--cases", "unknown"},
	} {
		if err := runCLI(args...); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
}

// TestCPUTimes restricts accounting to the three measurement counters.
func TestCPUTimes(t *testing.T) {
	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "cpu.stat"), []byte("usage_usec 50\nsystem_usec 10\nnr_periods 5\nuser_usec 40\n"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := cpuTimes(folder)
	want := map[string]int64{"usage_usec": 50, "user_usec": 40, "system_usec": 10}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%v %v", got, err)
	}
	if err = os.WriteFile(filepath.Join(folder, "cpu.stat"), []byte("usage_usec invalid\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = cpuTimes(folder); err == nil {
		t.Fatal("accepted invalid CPU counter")
	}
	if err = os.WriteFile(filepath.Join(folder, "cpu.stat"), []byte("usage_usec 50\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = cpuTimes(folder); err == nil {
		t.Fatal("accepted incomplete CPU accounting")
	}
	if _, err = cpuTimes(t.TempDir()); err == nil {
		t.Fatal("accepted missing CPU counter file")
	}
}

// TestMonitor requires one complete driver result and a valid memory sample,
// including when the command exits unsuccessfully after writing valid JSON.
func TestMonitor(t *testing.T) {
	for _, tc := range []struct {
		name, output, memory string
		exit                 int
	}{
		{"complete", `{"verified":20}`, "8192", 0},
		{"truncated", `{"verified":`, "8192", 0},
		{"null", "null", "8192", 0},
		{"duplicate", `{"verified":20} {}`, "8192", 0},
		{"trailing", `{"verified":20} noise`, "8192", 0},
		{"failed", `{"verified":20}`, "8192", 1},
		{"missing counter", `{"verified":20}`, "", 0},
		{"invalid counter", `{"verified":20}`, "bad", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if tc.memory != "" {
				if err := os.WriteFile(filepath.Join(root, "memory.current"), []byte(tc.memory+"\n"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, "sh", "-c", `printf '%s\n' "$1"; exit "$2"`, "driver", tc.output, strconv.Itoa(tc.exit))
			reader, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err = cmd.Start(); err != nil {
				t.Fatal(err)
			}
			result, peak, err := monitor(cmd, reader, root)
			if cmd.ProcessState == nil || ctx.Err() != nil {
				t.Fatal("driver was not reaped promptly")
			}
			if tc.name == "complete" {
				if err != nil || result["verified"] != float64(20) || peak != 8192 {
					t.Fatal(result, peak, err)
				}
			} else if err == nil {
				t.Fatal("accepted invalid measurement")
			}
		})
	}
}

// TestNativeArchive preserves profile templates and all native transport source inputs.
func TestNativeArchive(t *testing.T) {
	for _, heap := range []bool{false, true} {
		folder := t.TempDir()
		if err := packageNative(folder, true, heap); err != nil {
			t.Fatal(err)
		}
		file, err := os.Open(filepath.Join(folder, "native.tar"))
		if err != nil {
			t.Fatal(err)
		}
		archive := tar.NewReader(file)
		names := []string{}
		for {
			header, err := archive.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			names = append(names, header.Name)
		}
		file.Close()
		if !slices.Contains(names, "bench_profile.go") || slices.Contains(names, "bench_heap.go") != heap || !slices.ContainsFunc(names, func(name string) bool { return strings.HasPrefix(name, "internal/transport/") }) || !slices.ContainsFunc(names, func(name string) bool { return strings.HasPrefix(name, "internal/http1/") }) || slices.ContainsFunc(names, func(name string) bool { return strings.HasPrefix(name, "pooled/") }) {
			t.Fatalf("archive inputs: %v", names)
		}
	}
}

// TestSaveProfiles preserves the metadata and removes inline binary payloads.
func TestSaveProfiles(t *testing.T) {
	for _, heap := range []bool{false, true} {
		folder := t.TempDir()
		row := map[string]any{"mode": "http", "trial": float64(1), "cpu_profile": "Y3B1"}
		if heap {
			row["heap_profile"] = "aGVhcA=="
		}
		if err := saveProfiles(folder, row, heap); err != nil {
			t.Fatal(err)
		}
		if len(row) != 2 {
			t.Fatalf("inline profile retained: %v", row)
		}
		for _, kind := range []string{"cpu", "heap"} {
			data, err := os.ReadFile(filepath.Join(folder, "http-1."+kind+".pprof"))
			if kind == "heap" && !heap {
				if !os.IsNotExist(err) {
					t.Fatal(err)
				}
				continue
			}
			if err != nil || string(data) != kind {
				t.Fatalf("%s: %s %v", kind, data, err)
			}
		}
	}
	for _, row := range []map[string]any{
		{"mode": "../escape", "trial": float64(1), "cpu_profile": "Y3B1"},
		{"mode": "http", "trial": float64(0), "cpu_profile": "Y3B1"},
		{"mode": "http", "trial": float64(1), "cpu_profile": "!"},
		{"mode": "http", "trial": float64(1)},
	} {
		if err := saveProfiles(t.TempDir(), row, false); err == nil {
			t.Fatalf("accepted %v", row)
		}
	}
}

// TestContainerArguments preserves resource limits and each engine's entry point.
func TestContainerArguments(t *testing.T) {
	w := &worker{folder: t.TempDir(), network: "ingress-bench-test", plan: report.Plan{Native: true}}
	for _, test := range []struct {
		role     string
		args     []string
		profile  bool
		contains []string
	}{{"backend", nil, false, []string{"--cpus", "3", "-d", "--entrypoint", "/app", "backend"}}, {"client", []string{"tls", "8", "1", "native"}, true, []string{"4", "INGRESS_PROFILE=1", "/app", "tls"}}, {"proxy", []string{"native"}, false, []string{"2", "ingress-bench-test"}}, {"proxy", []string{"nginx"}, false, []string{"nginx", "/nginx.conf", "daemon off;"}}, {"proxy", []string{"caddy"}, false, []string{"caddy"}}, {"proxy", []string{"traefik"}, false, []string{"traefik"}}} {
		args, err := w.containerArgs(test.role, "image", test.args, test.profile)
		if err != nil {
			t.Fatal(err)
		}
		for _, value := range test.contains {
			if !slices.Contains(args, value) {
				t.Fatalf("%s missing %q: %v", test.role, value, args)
			}
		}
		if test.role == "client" && slices.Contains(args, "-d") {
			t.Fatal("client must remain attached")
		}
	}
	config := activeConfig("http { listen 8080; listen 8443 ssl; worker_connections 2048; proxy_set_header Connection", true, 50000)
	for _, value := range []string{"listen 443 ssl;", "return 308 https://$host$request_uri;", "worker_connections 100000", "X-Forwarded-Port 443"} {
		if !strings.Contains(config, value) {
			t.Fatalf("missing %s", value)
		}
	}
	if strings.Contains(config, "listen 8443 ssl;") {
		t.Fatal("native extra listener retained")
	}
}

// TestHeadroom rejects insufficient connection tracking before creating clients.
func TestHeadroom(t *testing.T) {
	folder := t.TempDir()
	if err := headroom(folder); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		count, limit string
		fail         bool
	}{{"1", "110001", false}, {"2", "110001", true}, {"bad", "110001", true}, {"1", "bad", true}} {
		if err := os.WriteFile(filepath.Join(folder, "nf_conntrack_count"), []byte(test.count), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, "nf_conntrack_max"), []byte(test.limit), 0600); err != nil {
			t.Fatal(err)
		}
		if err := headroom(folder); (err != nil) != test.fail {
			t.Fatalf("%v: %v", test, err)
		}
	}
}

// TestReplayCommand renders saved data without a Linux host or worker build.
func TestReplayCommand(t *testing.T) {
	source := filepath.Join(lab.Bench(), "records", "linux-amd64")
	folder := t.TempDir()
	for _, name := range []string{"plan.json", "samples.jsonl"} {
		data, err := os.ReadFile(filepath.Join(source, name))
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(folder, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := runCLI("--report", folder, "--compare", folder); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"report.md", "comparison.md", "results.csv"} {
		if _, err := os.Stat(filepath.Join(folder, name)); err != nil {
			t.Fatal(err)
		}
	}
}

// TestWorkloadFingerprintChanges tracks shared proxy pins and the actual worker code.
func TestWorkloadFingerprintChanges(t *testing.T) {
	original := lab.Root()
	root := t.TempDir()
	for _, name := range []string{
		"bench/driver.go", "bench/fixture.go", "scripts/internal/lab/nginx.conf",
		"scripts/internal/benchmark/worker.go", "scripts/cmd/worker/main.go",
		"scripts/internal/lab/proxies.go", "scripts/internal/lab/images.env",
	} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(original, name))
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("INGRESS_ROOT", root)
	before, err := workloadHash(false, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"scripts/internal/benchmark/worker.go", "scripts/cmd/worker/main.go",
		"scripts/internal/lab/proxies.go", "scripts/internal/lab/images.env",
	} {
		path := filepath.Join(root, name)
		file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		file.WriteString("\n")
		file.Close()
		after, err := workloadHash(false, false)
		if err != nil || before == after {
			t.Fatalf("fingerprint omitted %s: %v", name, err)
		}
		before = after
	}
	if _, err = workloadHash(true, false); err == nil {
		t.Fatal("missing profile source ignored")
	}
}

// TestPlanWrite retains selected order for subsequent worker execution.
func TestPlanWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plan.json")
	plan := report.Plan{Cases: map[string]int{"tls": 1, "http": 2}, Order: []string{"tls", "http"}}
	if err := writePlan(path, plan); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got report.Plan
	if err = json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Order, plan.Order) || !bytes.Contains(data, []byte(`"profile": false`)) || !bytes.Contains(data, []byte(`"heap": false`)) {
		t.Fatal(string(data))
	}
	if !remoteScratch.MatchString("/tmp/ingress-bench.1234567890") || remoteScratch.MatchString("/tmp/ingress-bench.1234567890;rm -rf /") || sshHost.MatchString("-oProxyCommand=bad") {
		t.Fatal("unsafe SSH destination accepted")
	}
}

// TestReportUsageError distinguishes invalid flag combinations from failed samples.
func TestReportUsageError(t *testing.T) {
	err := runCLI("--report", "unused", "--heap")
	var usage *lab.UsageError
	if !errors.As(err, &usage) {
		t.Fatalf("want usage error: %v", err)
	}
	var out bytes.Buffer
	w := &worker{out: &out}
	if err = w.emit(map[string]any{"kind": "start"}); err != nil {
		t.Fatal(err)
	}
	if !json.Valid(bytes.TrimSpace(out.Bytes())) {
		t.Fatal(out.String())
	}
}

// TestWorkerTransferCleanup verifies cleanup after failed copies using local SSH stand-ins.
func TestWorkerTransferCleanup(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\ncase \"$2\" in\n 'mktemp -d /tmp/ingress-bench.XXXXXXXXXX') printf '%s\\n' \"$TEST_REMOTE\" ;;\n *) printf '%s\\n' \"$*\" >> \"$TEST_LOG\" ;;\nesac\n"
	for name, text := range map[string]string{"ssh": script, "scp": "#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$TEST_LOG\"\nexit \"${TEST_SCP_EXIT:-0}\"\n"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(text), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("TEST_REMOTE", "/tmp/ingress-bench.1234567890")
	t.Setenv("TEST_LOG", filepath.Join(root, "commands"))
	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "worker"), []byte("worker"), 0700); err != nil {
		t.Fatal(err)
	}
	args, cleanup, err := workerCommand(context.Background(), folder, "lab", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(args, []string{"ssh", "lab", "cd /tmp/ingress-bench.1234567890 && exec ./worker"}) {
		t.Fatal(args)
	}
	if err = cleanup(); err != nil {
		t.Fatal(err)
	}
	log, err := os.ReadFile(filepath.Join(root, "commands"))
	if err != nil || !strings.Contains(string(log), "lab rm -rf -- /tmp/ingress-bench.1234567890") {
		t.Fatalf("%s %v", log, err)
	}
	if err = os.Remove(filepath.Join(root, "commands")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEST_SCP_EXIT", "1")
	if _, _, err = workerCommand(context.Background(), folder, "lab", io.Discard); err == nil {
		t.Fatal("copy failure ignored")
	}
	log, err = os.ReadFile(filepath.Join(root, "commands"))
	if err != nil || !strings.Contains(string(log), "lab rm -rf -- /tmp/ingress-bench.1234567890") {
		t.Fatalf("copy failure leaked scratch: %s %v", log, err)
	}
	t.Setenv("TEST_REMOTE", "/tmp/ingress-bench.1234567890;echo bad")
	if _, _, err = workerCommand(context.Background(), folder, "lab", io.Discard); err == nil {
		t.Fatal("unsafe directory accepted")
	}
	local, cleanup, err := workerCommand(context.Background(), folder, "", io.Discard)
	if err != nil || !slices.Equal(local, []string{filepath.Join(folder, "worker")}) {
		t.Fatalf("%v %v", local, err)
	}
	if err = cleanup(); err != nil {
		t.Fatal(err)
	}
}

// TestBuildCrossCompilesBothPrograms checks host architecture and build metadata without remote access.
func TestBuildCrossCompilesBothPrograms(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	for _, dir := range []string{bin, filepath.Join(root, "bench"), filepath.Join(root, "scripts")} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	goScript := "#!/bin/sh\nif [ \"$1\" = version ]; then echo 'go version go1.27.0 test/test'; exit 0; fi\nprintf '%s %s %s %s\\n' \"$GOOS\" \"$GOARCH\" \"$CGO_ENABLED\" \"$GOWORK\" >> \"$TEST_BUILD_LOG\"\nwhile [ \"$#\" -gt 0 ]; do if [ \"$1\" = -o ]; then shift; printf binary > \"$1\"; exit 0; fi; shift; done\nexit 1\n"
	for name, script := range map[string]string{"go": goScript, "ssh": "#!/bin/sh\nprintf '%s\\n' \"$TEST_MACHINE\"\n"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("INGRESS_ROOT", root)
	t.Setenv("TEST_MACHINE", "aarch64")
	t.Setenv("TEST_BUILD_LOG", filepath.Join(root, "build.log"))
	folder := t.TempDir()
	arch, version, digest, err := build(context.Background(), folder, "lab", io.Discard)
	if err != nil || arch != "arm64" || !strings.Contains(version, "go1.27.0") || len(digest) != 64 {
		t.Fatalf("%q %q %q %v", arch, version, digest, err)
	}
	for _, name := range []string{"app", "worker"} {
		if data, err := os.ReadFile(filepath.Join(folder, name)); err != nil || string(data) != "binary" {
			t.Fatalf("%s: %s %v", name, data, err)
		}
	}
	log, err := os.ReadFile(filepath.Join(root, "build.log"))
	if err != nil || string(log) != "linux arm64 0 off\nlinux arm64 0 off\n" {
		t.Fatalf("build environment: %s %v", log, err)
	}
	t.Setenv("TEST_MACHINE", "s390x")
	if _, _, _, err = build(context.Background(), t.TempDir(), "lab", io.Discard); err == nil {
		t.Fatal("unsupported host architecture accepted")
	}
}
