package soak

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/goforj/ingress/scripts/internal/lab"
	"goforj.dev/command"
)

// fakeRunner simulates container startup and traffic without a daemon or sleeps.
func fakeRunner(t *testing.T, fault string) (*runner, *[][]string) {
	t.Helper()
	r := newRunner(context.Background(), io.Discard)
	calls := [][]string{}
	minutes := map[string]int{}
	r.waitFn = func(int64) error { return nil }
	r.pathsFn = func(string) (string, string, error) { return "", "", nil }
	r.resourcesFn = func(string, string) (map[string]any, error) { return map[string]any{"oom_kills": 0}, nil }
	r.processFn = func(string, string, []string, ...string) (string, error) { return "test", nil }
	r.dockerFn = func(args ...string) (string, error) {
		calls = append(calls, slices.Clone(args))
		switch args[0] {
		case "network":
			return args[len(args)-1], nil
		case "run":
			for _, flag := range []string{"-p", "--publish"} {
				if slices.Contains(args, flag) {
					t.Error("published host port")
				}
			}
			for flag, want := range map[string]string{"--cpus": "1", "--memory": "256m"} {
				i := slices.Index(args, flag)
				if i < 0 || args[i+1] != want {
					t.Errorf("resource limit %s", flag)
				}
			}
			return args[slices.Index(args, "--name")+1], nil
		case "exec":
			if args[3] == "status" {
				minutes["status"]++
				if fault == "certificate" && minutes["status"] == 3 {
					return "", errors.New("failed certificate")
				}
				return `{"expires":"2026-12-25T10:15:00Z"}`, nil
			}
		case "logs":
			name := args[len(args)-1]
			minutes[name]++
			minute := minutes[name]
			if fault == "gap" {
				minute = 0
			}
			errors := 0
			if fault == "exchange" {
				errors = 1
			}
			return fmt.Sprintf(`{"minute":%d,"traffic":{"api":{"errors":%d}}}`, minute, errors), nil
		case "wait":
			if fault == "driver" {
				return "1", nil
			}
			return "0", nil
		}
		return "test", nil
	}
	r.cleanupDockerFn = func(args ...string) (string, error) { return r.dockerFn(args...) }
	return r, &calls
}

// checkCleanup verifies all thirteen containers and four internal networks unwind.
func checkCleanup(t *testing.T, calls [][]string) {
	t.Helper()
	nets, containers, removedNets, removedContainers := []string{}, []string{}, []string{}, []string{}
	for _, a := range calls {
		switch a[0] {
		case "network":
			if a[1] == "create" {
				nets = append(nets, a[len(a)-1])
				if !slices.Contains(a, "--internal") {
					t.Error("external network")
				}
			} else if a[1] == "rm" {
				removedNets = append(removedNets, a[len(a)-1])
			}
		case "run":
			containers = append(containers, a[slices.Index(a, "--name")+1])
		case "rm":
			removedContainers = append(removedContainers, a[len(a)-1])
		}
	}
	for _, list := range [][]string{nets, containers, removedNets, removedContainers} {
		slices.Sort(list)
	}
	if len(nets) != 4 || len(containers) != 13 || !reflect.DeepEqual(nets, removedNets) || !reflect.DeepEqual(containers, removedContainers) {
		t.Fatalf("leaked resources: %d/%d networks, %d/%d containers", len(nets), len(removedNets), len(containers), len(removedContainers))
	}
}

// TestExecute checks switch timing, recovery evidence, driver failures and cleanup.
func TestExecute(t *testing.T) {
	for _, fault := range []string{"", "gap", "driver", "certificate", "exchange"} {
		t.Run(fault, func(t *testing.T) {
			r, calls := fakeRunner(t, fault)
			folder := t.TempDir()
			driver := filepath.Join(folder, "app")
			if e := os.WriteFile(driver, []byte("test"), 0600); e != nil {
				t.Fatal(e)
			}
			minutes := 2
			if fault == "" {
				minutes = 6
			}
			e := r.execute(&Command{Minutes: minutes, Image: "go-image", Driver: driver}, folder)
			if fault == "gap" || fault == "driver" {
				if e == nil || !strings.Contains(e.Error(), map[string]string{"gap": "missing minute", "driver": "driver failed"}[fault]) {
					t.Fatal(e)
				}
			} else if e != nil {
				t.Fatal(e)
			}
			checkCleanup(t, *calls)
			if fault == "" {
				var p plan
				data, e := os.ReadFile(filepath.Join(folder, "plan.json"))
				if e != nil {
					t.Fatal(e)
				}
				if e = json.Unmarshal(data, &p); e != nil || p.Minutes != 6 || len(p.ImageIDs) != 4 {
					t.Fatal(p, e)
				}
				data, e = os.ReadFile(filepath.Join(folder, "samples.jsonl"))
				if e != nil || len(strings.Split(strings.TrimSpace(string(data)), "\n")) != 28 {
					t.Fatal("sample count", e)
				}
				switches := []string{}
				drains := 0
				for _, a := range *calls {
					if a[0] == "exec" && slices.Contains(a, "--upstream") {
						switches = append(switches, a[len(a)-1])
					}
					if slices.Contains(a, "drain") {
						drains++
					}
				}
				if !reflect.DeepEqual(switches, []string{"backend:7000", "backend:7001", "backend:7000"}) || drains != 2 {
					t.Fatal(switches, drains)
				}
			}
			if fault == "certificate" || fault == "exchange" {
				data, e := os.ReadFile(filepath.Join(folder, "samples.jsonl"))
				if e != nil {
					t.Fatal(e)
				}
				lines := strings.Split(strings.TrimSpace(string(data)), "\n")
				needle := `"certificate_error":true`
				if fault == "exchange" {
					needle = `"errors":1`
				}
				if len(lines) != 12 || !strings.Contains(lines[4], needle) {
					t.Fatal("missing recovery evidence")
				}
			}
		})
	}
}

// TestReady retries startup at most thirty times and stops after recovery.
func TestReady(t *testing.T) {
	r, _ := fakeRunner(t, "")
	calls := 0
	got, e := r.ready(func() (string, error) {
		calls++
		if calls == 1 {
			return "", errors.New("not ready")
		}
		return "ready", nil
	})
	if e != nil || got != "ready" || calls != 2 {
		t.Fatal(got, e, calls)
	}
	calls = 0
	_, e = r.ready(func() (string, error) { calls++; return "", errors.New("not ready") })
	if e == nil || calls != 30 {
		t.Fatal(e, calls)
	}
	r.waitFn = func(int64) error { return context.Canceled }
	_, e = r.ready(func() (string, error) { return "", errors.New("not ready") })
	if !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}

// TestResources checks cgroup memory, CPU, descriptors and network counters.
func TestResources(t *testing.T) {
	root := t.TempDir()
	for name, data := range map[string]string{
		"memory.stat":    "anon 400\nsock 8",
		"memory.events":  "oom_kill 0",
		"cpu.stat":       "usage_usec 123\nthrottled_usec 6",
		"memory.current": "550",
		"pids.current":   "8",
		"net/tcp":        "header\n0 a b 01\n1 a b 06",
		"net/tcp6":       "header\n0 a b 01",
		"net/udp":        "header\n0 a b 07",
		"fd/0":           "",
	} {
		path := filepath.Join(root, name)
		if e := os.MkdirAll(filepath.Dir(path), 0755); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(path, []byte(data), 0600); e != nil {
			t.Fatal(e)
		}
	}
	stats, e := resources(root, root)
	if e != nil {
		t.Fatal(e)
	}
	want := map[string]any{
		"anon_bytes":   int64(400),
		"socket_bytes": int64(8),
		"memory_bytes": int64(550),
		"cpu_us":       int64(123),
		"throttled_us": int64(6),
		"oom_kills":    int64(0),
		"tasks":        int64(8),
		"open_fds":     1,
		"tcp_sockets":  2,
		"udp_sockets":  1,
	}
	if !reflect.DeepEqual(stats, want) {
		t.Fatal(stats)
	}
	if e = os.WriteFile(filepath.Join(root, "cpu.stat"), []byte("bad"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = resources(root, root); e == nil {
		t.Fatal("accepted malformed kernel data")
	}
}

// TestBuild preserves supplied inputs and sets reproducible driver build settings.
func TestBuild(t *testing.T) {
	t.Setenv("GOCACHE", "/example/cache")
	r, _ := fakeRunner(t, "")
	calls := []string{}
	r.processFn = func(dir, name string, env []string, args ...string) (string, error) {
		calls = append(calls, name)
		if name == "go" {
			for _, v := range []string{"GOWORK=off", "CGO_ENABLED=0", "GOOS=linux", "GOCACHE=/example/cache"} {
				if !slices.Contains(env, v) {
					t.Error("missing build setting", v)
				}
			}
		}
		return "native-id", nil
	}
	scratch := t.TempDir()
	c := &Command{}
	if e := r.build(c, scratch); e != nil {
		t.Fatal(e)
	}
	if c.Driver != filepath.Join(scratch, "driver") || c.Image != "native-id" || !reflect.DeepEqual(calls, []string{"go", "docker"}) {
		t.Fatal(c, calls)
	}
	if e := os.WriteFile(c.Driver, []byte("test"), 0600); e != nil {
		t.Fatal(e)
	}
	calls = nil
	if e := r.build(c, scratch); e != nil || len(calls) != 0 {
		t.Fatal(e, calls)
	}
	c.Driver = filepath.Join(scratch, "missing")
	if e := r.build(c, scratch); e == nil {
		t.Fatal("accepted missing driver")
	}
}

// TestCommandValidation rejects unsupported durations before creating output.
func TestCommandValidation(t *testing.T) {
	for _, minutes := range []string{"0", "1441"} {
		app := command.New("soak")
		app.Root(&Command{})
		app.Streams(strings.NewReader(""), io.Discard, io.Discard)
		output := filepath.Join(t.TempDir(), "run")
		if e := app.Run(context.Background(), []string{"--minutes", minutes, "--output", output}); e == nil {
			t.Fatal("accepted duration")
		}
		if _, e := os.Stat(output); !os.IsNotExist(e) {
			t.Fatal("created output before validation")
		}
	}
}

// TestCancellationUnwindsResources verifies interruption preserves cleanup ordering.
func TestCancellationUnwindsResources(t *testing.T) {
	r, calls := fakeRunner(t, "")
	r.waitFn = func(int64) error { return context.Canceled }
	folder := t.TempDir()
	driver := filepath.Join(folder, "app")
	if e := os.WriteFile(driver, []byte("test"), 0600); e != nil {
		t.Fatal(e)
	}
	e := r.execute(&Command{Minutes: 1, Image: "test", Driver: driver}, folder)
	if !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	checkCleanup(t, *calls)
}

// TestStandalonePrebuilt runs orchestration from a scratch directory without repository files.
func TestStandalonePrebuilt(t *testing.T) {
	scratch := t.TempDir()
	t.Chdir(scratch)
	r, calls := fakeRunner(t, "")
	driver := filepath.Join(scratch, "app")
	if e := os.WriteFile(driver, []byte("binary"), 0600); e != nil {
		t.Fatal(e)
	}
	c := &Command{Minutes: 1, Image: "existing", Driver: driver}
	r.processFn = func(_ string, name string, _ []string, args ...string) (string, error) {
		if name == "go" || name == "docker" {
			t.Fatal("built a prebuilt input")
		}
		return "test", nil
	}
	if e := r.build(c, scratch); e != nil {
		t.Fatal(e)
	}
	if e := r.execute(c, scratch); e != nil {
		t.Fatal(e)
	}
	checkCleanup(t, *calls)
	var p map[string]any
	data, e := os.ReadFile(filepath.Join(scratch, "plan.json"))
	if e != nil {
		t.Fatal(e)
	}
	if e = json.Unmarshal(data, &p); e != nil {
		t.Fatal(e)
	}
	hash, e := fingerprint(driver)
	if e != nil || p["driver_sha256"] != hash || len(p["runner_sha256"].(string)) != 64 {
		t.Fatal("missing binary provenance", e)
	}
}

// TestPreparationFailure cleans up only the resources that were actually created.
func TestPreparationFailure(t *testing.T) {
	r, calls := fakeRunner(t, "")
	docker := r.dockerFn
	r.dockerFn = func(args ...string) (string, error) {
		if args[0] == "run" && strings.HasSuffix(args[slices.Index(args, "--name")+1], "-proxy") {
			return "", errors.New("startup failed")
		}
		return docker(args...)
	}
	scratch := t.TempDir()
	driver := filepath.Join(scratch, "app")
	if e := os.WriteFile(driver, []byte("test"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := r.execute(&Command{Minutes: 1, Driver: driver}, scratch); e == nil {
		t.Fatal("accepted failed proxy startup")
	}
	removed := []string{}
	for _, a := range *calls {
		if a[0] == "rm" {
			removed = append(removed, a[len(a)-1])
		}
	}
	if len(removed) != 2 || !strings.HasSuffix(removed[0], "-issuer.lab.test") || !strings.HasSuffix(removed[1], "-backend") {
		t.Fatal(removed)
	}
}

// TestMissingKernelCounters rejects absent required kernel measurements.
func TestMissingKernelCounters(t *testing.T) {
	for _, omitted := range []string{"anon", "oom_kill", "usage_usec"} {
		root := t.TempDir()
		for file, contents := range map[string]string{
			"memory.stat":   "anon 400\nsock 8",
			"memory.events": "oom_kill 0",
			"cpu.stat":      "usage_usec 123\nthrottled_usec 6",
		} {
			lines := []string{}
			for _, line := range strings.Split(contents, "\n") {
				if !strings.HasPrefix(line, omitted+" ") {
					lines = append(lines, line)
				}
			}
			if len(lines) == 0 {
				lines = append(lines, "other 0")
			}
			if e := os.WriteFile(filepath.Join(root, file), []byte(strings.Join(lines, "\n")), 0600); e != nil {
				t.Fatal(e)
			}
		}
		if _, e := resources(root, root); e == nil || !strings.Contains(e.Error(), "missing kernel counter") {
			t.Fatal(omitted, e)
		}
	}
}

// TestCleanupFailures keeps removing resources and joins failures with the run error.
func TestCleanupFailures(t *testing.T) {
	for _, fault := range []string{"", "gap", "cancel"} {
		t.Run(fault, func(t *testing.T) {
			r, calls := fakeRunner(t, fault)
			cleanupFailure := errors.New("cannot remove resource")
			docker := r.dockerFn
			r.cleanupDockerFn = func(args ...string) (string, error) {
				_, _ = docker(args...)
				return "", cleanupFailure
			}
			if fault == "cancel" {
				r.waitFn = func(int64) error { return context.Canceled }
			}
			folder := t.TempDir()
			driver := filepath.Join(folder, "app")
			if err := os.WriteFile(driver, []byte("test"), 0600); err != nil {
				t.Fatal(err)
			}
			err := r.execute(&Command{Minutes: 1, Image: "existing", Driver: driver}, folder)
			if !errors.Is(err, cleanupFailure) {
				t.Fatalf("cleanup failure lost: %v", err)
			}
			if fault == "gap" && !strings.Contains(err.Error(), "missing minute") {
				t.Fatalf("run failure lost: %v", err)
			}
			if fault == "cancel" && !errors.Is(err, context.Canceled) {
				t.Fatalf("cancellation lost: %v", err)
			}
			if strings.Count(err.Error(), "cleanup docker ") != 17 {
				t.Fatalf("missing cleanup failures: %v", err)
			}
			checkCleanup(t, *calls)
		})
	}
}

// TestCleanupAfterCancellation uses a real subprocess to verify cleanup ignores cancellation.
func TestCleanupAfterCancellation(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "cleanup.log")
	docker := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$SOAK_CLEANUP_LOG\"\nprintf 'removal failed\\n' >&2\nexit 1\n"
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(docker), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("SOAK_CLEANUP_LOG", logPath)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := newRunner(ctx, io.Discard)
	r.cleanups = []func() error{
		func() error { return r.remove("network", "rm", "network-id") },
		func() error { return r.remove("rm", "-fv", "container-id") },
	}
	err := r.cleanup()
	if err == nil || strings.Count(err.Error(), "removal failed") != 2 {
		t.Fatalf("cleanup errors: %v", err)
	}
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "rm -fv container-id\nnetwork rm network-id\n" {
		t.Fatalf("cleanup order: %s", data)
	}
}

// TestCreateOutput reserves fresh directories and refuses existing paths without modifying them.
func TestCreateOutput(t *testing.T) {
	root := t.TempDir()
	fresh := filepath.Join(root, "parent", "fresh")
	if err := lab.CreateOutput(fresh); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(fresh, "marker")
	if err := os.WriteFile(marker, []byte("preserve"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := lab.CreateOutput(fresh); !errors.Is(err, os.ErrExist) {
		t.Fatalf("existing directory accepted: %v", err)
	}
	data, err := os.ReadFile(marker)
	if err != nil || string(data) != "preserve" {
		t.Fatalf("existing output changed: %s, %v", data, err)
	}
	link := filepath.Join(root, "dangling")
	if err := os.Symlink(filepath.Join(root, "absent"), link); err != nil {
		t.Fatal(err)
	}
	if err := lab.CreateOutput(link); !errors.Is(err, os.ErrExist) {
		t.Fatalf("dangling symlink accepted: %v", err)
	}
	if _, err := os.Lstat(link); err != nil {
		t.Fatal(err)
	}
	parentFile := filepath.Join(root, "file")
	if err := os.WriteFile(parentFile, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := lab.CreateOutput(filepath.Join(parentFile, "child")); err == nil {
		t.Fatal("accepted file parent")
	}
}
