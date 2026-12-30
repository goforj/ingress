package benchmark

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/goforj/ingress/scripts/internal/lab"
	"github.com/goforj/ingress/scripts/internal/report"
)

// executionOutput cancels at the parsed start event without relying on a timer.
type executionOutput struct {
	bytes.Buffer
	cancel context.CancelFunc
}

// Write cancels only after the launcher has started reading the worker stream.
func (w *executionOutput) Write(data []byte) (int, error) {
	n, err := w.Buffer.Write(data)
	if w.cancel != nil && strings.Contains(string(data), "Trial ") {
		w.cancel()
	}
	return n, err
}

// executionFixture supplies isolated build inputs and local stand-ins for every subprocess.
func executionFixture(t *testing.T, scenario string) string {
	t.Helper()
	root := t.TempDir()
	for _, name := range []string{
		"bench/driver.go", "bench/fixture.go", "bench/profile.go.tmpl", "bench/heap.go.tmpl",
		"scripts/internal/lab/nginx.conf", "scripts/internal/lab/images.env",
		"scripts/internal/lab/proxies.go", "scripts/internal/benchmark/worker.go",
		"scripts/cmd/worker/main.go",
	} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("fixture\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	scripts := map[string]string{
		"git": `#!/bin/sh
if [ "$1" = rev-parse ]; then printf '%s\n' 0123456789012345678901234567890123456789; fi
`,
		"go": `#!/bin/sh
if [ "$1" = version ]; then echo 'go version go1.27.0 fixture/fixture'; exit 0; fi
while [ "$#" -gt 0 ]; do
 if [ "$1" = -o ]; then shift; printf binary > "$1"; exit 0; fi
 shift
done
exit 1
`,
		"scp": `#!/bin/sh
for source in "$@"; do
 case "$source" in
  */plan.json) cp "$source" "$TEST_EXEC_ROOT/transferred-plan.json"; dirname "$source" > "$TEST_EXEC_ROOT/scratch" ;;
 esac
done
`,
		"ssh": `#!/bin/sh
case "$2" in
 'uname -m') echo x86_64 ;;
 'mktemp -d /tmp/ingress-bench.XXXXXXXXXX') echo /tmp/ingress-bench.1234567890 ;;
 'rm -rf -- /tmp/ingress-bench.1234567890') echo cleaned > "$TEST_EXEC_ROOT/cleanup" ;;
 'cd /tmp/ingress-bench.1234567890 && exec ./worker')
  cat "$TEST_EXEC_ROOT/stream"
  case "$TEST_EXEC_SCENARIO" in
   cancel) cat > /dev/null; echo eof > "$TEST_EXEC_ROOT/eof"; exit 7 ;;
   partial) exit 7 ;;
  esac
  ;;
 *) exit 99 ;;
esac
`,
	}
	bin := filepath.Join(root, "bin")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	for name, script := range scripts {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("INGRESS_ROOT", root)
	t.Setenv("TEST_EXEC_ROOT", root)
	t.Setenv("TEST_EXEC_SCENARIO", scenario)
	var stream bytes.Buffer
	encoder := json.NewEncoder(&stream)
	for _, row := range []map[string]any{
		{"kind": "host", "arch": "x86_64", "kernel": "fixture", "cpus": 9, "docker": "fixture", "image_id": "sha256:control"},
		{"kind": "image", "id": "sha256:native"},
		{"kind": "start", "mode": "http", "engine": "go", "trial": 1},
	} {
		if err := encoder.Encode(row); err != nil {
			t.Fatal(err)
		}
	}
	if scenario != "cancel" {
		for i, engine := range lab.Engines("http") {
			row := map[string]any{
				"kind": "sample", "mode": "http", "engine": engine, "trial": 1, "clients": 1, "elapsed": 1,
				"verified": 10, "rate": 10, "errors": 0, "p50_us": 100, "p99_us": 200, "peak_bytes": 1024,
				"cpu_seconds": 0.1,
			}
			if engine == "go" {
				row["cpu_profile"] = "Y3B1"
				row["heap_profile"] = "aGVhcA=="
				for _, field := range []string{
					"proxy_allocs", "proxy_bytes", "gc_cycles", "gc_cpu_seconds", "pause_ns", "syscr", "syscw",
					"heap_alloc", "heap_inuse", "stack_inuse", "runtime_bytes",
				} {
					row[field] = 1
				}
			}
			if err := encoder.Encode(row); err != nil {
				t.Fatal(err)
			}
			if scenario == "partial" || scenario == "invalid" {
				if i != 0 {
					t.Fatal("unexpected engine order")
				}
				break
			}
		}
	}
	if scenario == "invalid" {
		stream.WriteString("invalid JSON\n")
	}
	if err := os.WriteFile(filepath.Join(root, "stream"), stream.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return root
}

// TestExecuteOffline exercises new runs, replay, retained failures and stdin EOF cancellation.
func TestExecuteOffline(t *testing.T) {
	for _, scenario := range []string{"complete", "partial", "invalid", "cancel"} {
		t.Run(scenario, func(t *testing.T) {
			root := executionFixture(t, scenario)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			out := &executionOutput{}
			if scenario == "cancel" {
				out.cancel = cancel
			}
			seconds, repeat := 1, 1
			cmd := &Command{Host: "fixture", Seconds: &seconds, Repeat: &repeat, Profile: true, Heap: true}
			dest, err := cmd.execute(ctx, map[string]int{"http": 1}, []string{"http"}, nil, out, io.Discard)
			if (err != nil) != (scenario != "complete") {
				t.Fatalf("execute: %v", err)
			}
			if scenario == "partial" && !strings.Contains(err.Error(), "raw samples kept in "+dest) {
				t.Fatalf("failure lost saved-run location: %v", err)
			}
			if scenario == "invalid" {
				var syntax *json.SyntaxError
				if !errors.As(err, &syntax) {
					t.Fatalf("invalid stream error lost: %v", err)
				}
			}
			if scenario == "cancel" {
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("cancellation lost: %v", err)
				}
				if data, readErr := os.ReadFile(filepath.Join(root, "eof")); readErr != nil || string(data) != "eof\n" {
					t.Fatalf("worker did not receive stdin EOF: %q %v", data, readErr)
				}
			}
			for _, name := range []string{"cleanup", "transferred-plan.json"} {
				if _, err := os.Stat(filepath.Join(root, name)); err != nil {
					t.Fatal(err)
				}
			}
			scratch, readErr := os.ReadFile(filepath.Join(root, "scratch"))
			if readErr != nil {
				t.Fatal(readErr)
			}
			if _, err := os.Stat(strings.TrimSpace(string(scratch))); !os.IsNotExist(err) {
				t.Fatalf("local scratch retained: %v", err)
			}
			transferred, readErr := os.ReadFile(filepath.Join(root, "transferred-plan.json"))
			if readErr != nil {
				t.Fatal(readErr)
			}
			var initial report.Plan
			if err := json.Unmarshal(transferred, &initial); err != nil {
				t.Fatal(err)
			}
			if initial.NativeImage != "" || initial.Arch != "amd64" || !initial.Profile || !initial.Heap {
				t.Fatalf("transferred plan: %+v", initial)
			}
			data, readErr := os.ReadFile(filepath.Join(dest, "plan.json"))
			if readErr != nil {
				t.Fatal(readErr)
			}
			var plan report.Plan
			if err := json.Unmarshal(data, &plan); err != nil {
				t.Fatal(err)
			}
			if plan.NativeImage != "sha256:native" || plan.Arch != "amd64" || plan.BinarySHA256 == "" || plan.Commit == "" || plan.Dirty || plan.Cases["http"] != 1 {
				t.Fatalf("incomplete provenance: %+v", plan)
			}
			data, readErr = os.ReadFile(filepath.Join(dest, "samples.jsonl"))
			if readErr != nil {
				t.Fatal(readErr)
			}
			lines := strings.Split(strings.TrimSpace(string(data)), "\n")
			want := 5
			if scenario != "complete" {
				want = 2
			}
			if scenario == "cancel" {
				want = 1
			}
			if len(lines) != want || strings.Contains(string(data), "_profile") || strings.Contains(string(data), `"kind":"start"`) || strings.Contains(string(data), `"kind":"image"`) {
				t.Fatalf("saved records: %s", data)
			}
			if scenario != "cancel" {
				for _, kind := range []string{"cpu", "heap"} {
					data, err := os.ReadFile(filepath.Join(dest, "http-1."+kind+".pprof"))
					if err != nil || string(data) != kind {
						t.Fatalf("profile %s: %q %v", kind, data, err)
					}
				}
			}
			if scenario != "complete" {
				if _, err := report.Load(dest); err == nil {
					t.Fatal("partial run accepted as complete")
				}
				return
			}
			if ok, err := report.Render(dest, "", nil); err != nil || !ok {
				t.Fatalf("replay: %v %v", ok, err)
			}
			data, readErr = os.ReadFile(filepath.Join(dest, "results.csv"))
			if readErr != nil {
				t.Fatal(readErr)
			}
			records, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
			if err != nil || len(records) != 5 {
				t.Fatalf("CSV replay: %v %v", records, err)
			}
			if !strings.Contains(out.String(), "Trial 1  http  go") || !strings.Contains(out.String(), "10/s") {
				t.Fatalf("missing progress: %s", out.String())
			}
		})
	}
}
