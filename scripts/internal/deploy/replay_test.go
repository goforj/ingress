package deploy

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/goforj/ingress/scripts/internal/lab"
)

// comparisonFixture creates environment evidence while leaving workload files untouched.
func comparisonFixture(t *testing.T, root, variant string, overrides map[string]any) string {
	t.Helper()
	path := filepath.Join(root, variant)
	if e := os.MkdirAll(path, 0700); e != nil {
		t.Fatal(e)
	}
	meta := map[string]any{"docker": "fixture", "cli": "fixture", "go": "fixture", "source": "fixture", "driver": "fixture", "dirty": false, "variant": variant}
	for k, v := range overrides {
		meta[k] = v
	}
	if e := writeJSON(filepath.Join(path, "environment.json"), meta); e != nil {
		t.Fatal(e)
	}
	return path
}

// TestComparisonInputs rejects incomplete, duplicate, and incomparable run environments.
func TestComparisonInputs(t *testing.T) {
	root := t.TempDir()
	native := comparisonFixture(t, root, "native", nil)
	pooled := comparisonFixture(t, root, "pooled", nil)
	release := comparisonFixture(t, root, "release", nil)
	if _, e := loadRuns([]string{native, pooled, release}); e == nil || !strings.Contains(e.Error(), "need native") {
		t.Fatal(e)
	}
	for _, name := range []string{"traefik", "caddy"} {
		if e := os.Mkdir(filepath.Join(native, name), 0700); e != nil {
			t.Fatal(e)
		}
	}
	runs, e := loadRuns([]string{native, pooled, release})
	if e != nil || len(runs) != 5 {
		t.Fatal(runs, e)
	}
	if _, e = loadRuns([]string{native, native}); e == nil || !strings.Contains(e.Error(), "duplicate run") {
		t.Fatal(e)
	}
	if _, e = loadRuns([]string{comparisonFixture(t, root, "caddy", nil)}); e == nil || !strings.Contains(e.Error(), "invalid variant") {
		t.Fatal(e)
	}
	other := comparisonFixture(t, t.TempDir(), "release", map[string]any{"driver": "other"})
	if _, e = loadRuns([]string{native, other}); e == nil || !strings.Contains(e.Error(), "mismatched") {
		t.Fatal(e)
	}
	current := comparisonFixture(t, t.TempDir(), "go", nil)
	if _, e = loadRuns([]string{current}); e == nil || !strings.Contains(e.Error(), "need go") {
		t.Fatal(e)
	}
	for _, name := range controls {
		if e = os.Mkdir(filepath.Join(current, name), 0700); e != nil {
			t.Fatal(e)
		}
	}
	runs, e = loadRuns([]string{current})
	if e != nil || len(runs) != 4 {
		t.Fatal(runs, e)
	}
}

// TestRecordedComparisonMatchesPublishedTables protects all historical report calculations.
func TestRecordedComparisonMatchesPublishedTables(t *testing.T) {
	root := filepath.Join(lab.Bench(), "observations/forj-deploy-7cd30aa")
	paths, e := filepath.Glob(filepath.Join(root, "run-*"))
	if e != nil {
		t.Fatal(e)
	}
	text, e := tables(paths)
	if e != nil {
		t.Fatal(e)
	}
	report, e := read(filepath.Join(root, "report.md"))
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(report, text) {
		t.Fatal("regenerated tables differ from the published comparison")
	}
	runs, e := loadRuns(paths)
	if e != nil {
		t.Fatal(e)
	}
	expected := map[string][]string{
		"native":  {"0", "0", "0"},
		"pooled":  {"0", "0", "27,943"},
		"traefik": {"N/A", "0", "556,603"},
		"caddy":   {"N/A", "0", "0"},
		"release": {"4", "63,957", "0"},
	}
	for name, want := range expected {
		m, e := metrics(runs[name])
		if e != nil {
			t.Fatal(e)
		}
		actual := []string{}
		for _, name := range []string{"switch", "ramp", "pressure"} {
			v, ok := m[name+"/misses"]
			if !ok {
				v = "N/A"
			}
			actual = append(actual, v)
		}
		if !reflect.DeepEqual(actual, want) {
			t.Fatal(name, actual, want)
		}
	}
}

// TestOOMMetricsOmitsLatency preserves OOM failures while retaining all misses.
func TestOOMMetricsOmitsLatency(t *testing.T) {
	root := filepath.Join(lab.Bench(), "observations/forj-deploy-7cd30aa/run-native/traefik")
	m, e := metrics(root)
	if e != nil {
		t.Fatal(e)
	}
	if m["pressure/result"] != "OOM" || m["pressure/misses"] != "556,603" {
		t.Fatal(m)
	}
	for _, key := range []string{"pressure/shop/p99", "pressure/ledger/p99", "recovery/ledger/p99"} {
		if _, ok := m[key]; ok {
			t.Fatalf("partial OOM latency %s", key)
		}
	}
	dir := t.TempDir()
	if e = writeJSON(filepath.Join(dir, "resources.json"), map[string]any{"proxy": [][2]string{{"155.2%", "170MiB"}, {"8%", "768KiB"}, {"0%", "0B"}}}); e != nil {
		t.Fatal(e)
	}
	cpu, memory, e := peak(dir)
	if e != nil || cpu != "155%" || memory != "170.0" {
		t.Fatal(cpu, memory, e)
	}
}

// TestFirstDeploymentOwnsProxyOnFailures covers every post-creation verification failure.
func TestFirstDeploymentOwnsProxyOnFailures(t *testing.T) {
	bin := t.TempDir()
	if e := os.WriteFile(filepath.Join(bin, "docker"), []byte("#!/bin/sh\nexit 99\n"), 0700); e != nil {
		t.Fatal(e)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, mode := range []string{"not-created", "error", "wrong-engine", "wrong-image", "go"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			output := t.TempDir()
			removed := []string{}
			r := runner{ctx: context.Background(), env: os.Environ(), out: io.Discard}
			r.invoke = func(dir string, env []string, args ...string) (string, error) {
				if args[0] == "forj" {
					if dir != filepath.Join(root, "shop") {
						t.Fatal(dir)
					}
					if mode != "not-created" {
						if e := write(filepath.Join(root, "bootstrap/edge.id"), "edge"); e != nil {
							t.Fatal(e)
						}
						if e := write(filepath.Join(root, "bootstrap/launch.json"), `["image"]`); e != nil {
							t.Fatal(e)
						}
					}
					if mode == "error" {
						return "", fmt.Errorf("failed deployment")
					}
					if mode == "wrong-engine" {
						return `{"proxy":"pooled"}`, nil
					}
					return `{"proxy":"GoForj Ingress"}`, nil
				}
				if args[1] == "rm" {
					removed = append(removed, args[len(args)-1])
					return "", nil
				}
				if mode == "wrong-image" {
					return "other", nil
				}
				return "image", nil
			}
			stack := &cleanup{}
			edge, image, e := r.firstDeployment(stack, root, "private", &Command{Host: "docker@lab", Output: output})
			if mode == "go" {
				if e != nil || edge != "edge" || image != "image" {
					t.Fatal(edge, image, e)
				}
			} else if e == nil {
				t.Fatal("expected verification failure")
			}
			if e = stack.close(); e != nil {
				t.Fatal(e)
			}
			if mode == "not-created" {
				if len(removed) != 0 {
					t.Fatal(removed)
				}
			} else if !reflect.DeepEqual(removed, []string{"edge"}) {
				t.Fatal(removed)
			}
		})
	}
}
