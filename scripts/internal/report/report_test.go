package report

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fixture creates a complete offline run with deterministic sample fields.
func fixture(t *testing.T, root, label string, changes Sample) string {
	t.Helper()
	folder := filepath.Join(root, label)
	if err := os.MkdirAll(folder, 0755); err != nil {
		t.Fatal(err)
	}
	plan := `{"schema":1,"started":"` + label + `","cases":{"events":2},"repeat":1,"seconds":2,"image":"fixture","workload":"first","commit":"123","dirty":false}`
	if err := os.WriteFile(filepath.Join(folder, "plan.json"), []byte(plan), 0644); err != nil {
		t.Fatal(err)
	}
	rows := []Sample{{"kind": "host", "arch": "amd64", "cpus": 2, "docker": "26"}}
	for _, engine := range []string{"go", "nginx"} {
		row := Sample{
			"kind": "sample", "mode": "events", "clients": 2, "trial": 1, "engine": engine, "elapsed": 2,
			"verified": 40, "rate": 20, "errors": 0, "peak_bytes": 4096, "p50_us": 1, "p99_us": 2,
			"first_p99_us": 10,
		}
		for k, v := range changes {
			row[k] = v
		}
		rows = append(rows, row)
	}
	saveSamples(t, folder, rows)
	return folder
}

// saveSamples writes raw input without invoking the implementation under test.
func saveSamples(t *testing.T, folder string, rows []Sample) {
	t.Helper()
	var b bytes.Buffer
	encoder := json.NewEncoder(&b)
	for _, row := range rows {
		if err := encoder.Encode(row); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(folder, "samples.jsonl"), b.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
}

// savePlan updates fixture input while preserving its requested case order.
func savePlan(t *testing.T, folder string, plan Plan) {
	t.Helper()
	data, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(folder, "plan.json"), data, 0644); err != nil {
		t.Fatal(err)
	}
}

// readArtifact fails immediately when a generated artifact is missing.
func readArtifact(t *testing.T, folder, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(folder, name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestReplayAndComparison verifies repeatability and source-preserving record promotion.
func TestReplayAndComparison(t *testing.T) {
	root := t.TempDir()
	folder := fixture(t, root, "run", nil)
	good, err := Render(folder, "", nil)
	if err != nil || !good {
		t.Fatalf("render: %v %v", good, err)
	}
	before := readArtifact(t, folder, "report.md")
	if _, err = Render(folder, "", nil); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, readArtifact(t, folder, "report.md")) {
		t.Fatal("replay changed")
	}
	baseline := fixture(t, root, "control", Sample{"verified": 20, "rate": 10})
	dest, err := Record(folder, root, "candidate", baseline)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(readArtifact(t, dest, "comparison.md")), "+100.0%") {
		t.Fatal("missing comparison")
	}
	if string(readArtifact(t, dest, "baseline.txt")) != "control\n" {
		t.Fatal("baseline provenance")
	}
	for _, name := range []string{"plan.json", "samples.jsonl"} {
		if !bytes.Equal(readArtifact(t, folder, name), readArtifact(t, dest, name)) {
			t.Fatal("raw inputs changed")
		}
	}
	for _, name := range []string{"candidate", "../escape", "a/b", ""} {
		if _, err = Record(folder, root, name, ""); err == nil {
			t.Fatalf("accepted %q", name)
		}
	}
}

// TestFailuresAndValidation covers inconsistent samples and visible failed verification.
func TestFailuresAndValidation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change Sample
	}{{"rate", Sample{"rate": 2}}, {"clients", Sample{"clients": 1}}, {"latency", Sample{"p50_us": 3}}, {"duration", Sample{"elapsed": 1}}} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Load(fixture(t, t.TempDir(), "run", tc.change)); err == nil {
				t.Fatal("accepted inconsistent sample")
			}
		})
	}
	for _, tc := range []struct {
		name   string
		change Sample
	}{{"errors", Sample{"errors": 1}}, {"first", Sample{"first_p99_us": 100000}}, {"zero", Sample{"verified": 0, "rate": 0}}} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			folder := fixture(t, root, "run", tc.change)
			good, err := Render(folder, "", nil)
			if err != nil || good {
				t.Fatalf("failure: %v %v", good, err)
			}
			if !strings.Contains(string(readArtifact(t, folder, "report.md")), "FAIL") {
				t.Fatal("failure hidden")
			}
			if _, err = Record(folder, root, "failed", ""); err == nil {
				t.Fatal("promoted failure")
			}
			if _, err = os.Stat(filepath.Join(root, "failed")); !os.IsNotExist(err) {
				t.Fatal("failed promotion remains")
			}
			if _, err = Render(folder, folder, nil); err == nil || !strings.Contains(err.Error(), "Baseline contains failed samples") {
				t.Fatalf("baseline: %v", err)
			}
		})
	}
	for _, mode := range []string{"hold", "churn"} {
		if Passed(Sample{"mode": mode, "verified": 1, "clients": 10}) {
			t.Fatal("accepted incomplete workload")
		}
	}
	root := t.TempDir()
	folder := fixture(t, root, "incomplete", nil)
	saveSamples(t, folder, []Sample{{"kind": "host"}})
	if _, err := Load(folder); err == nil {
		t.Fatal("accepted incomplete run")
	}
}

// TestPlanCompatibility checks every comparison constraint and failed promotion cleanup.
func TestPlanCompatibility(t *testing.T) {
	root := t.TempDir()
	folder := fixture(t, root, "run", nil)
	run, err := Load(folder)
	if err != nil {
		t.Fatal(err)
	}
	for _, modify := range []func(*Plan){
		func(p *Plan) { p.Workload = "old" },
		func(p *Plan) { p.Repeat++ },
		func(p *Plan) { p.Seconds++ },
		func(p *Plan) { p.Image = "other" },
		func(p *Plan) { p.Cases = map[string]int{"events": 3} },
		func(p *Plan) { p.Controls = map[string]string{"caddy": "other"} },
	} {
		prior := run.Plan
		modify(&prior)
		if err = CheckPlan(run.Plan, prior); err == nil {
			t.Fatal("accepted mismatch")
		}
	}
	a := Plan{Cases: map[string]int{"api": 1, "tls": 2}, Order: []string{"api", "tls"}}
	b := a
	b.Order = []string{"tls", "api"}
	if err = CheckPlan(a, b); err == nil {
		t.Fatal("accepted reordered workloads")
	}
	baseline := fixture(t, root, "other", nil)
	prior, _ := Load(baseline)
	prior.Host["arch"] = "arm64"
	rows := append([]Sample{prior.Host}, prior.Samples...)
	saveSamples(t, baseline, rows)
	if _, err = Record(folder, root, "mismatch", baseline); err == nil {
		t.Fatal("accepted host mismatch")
	}
	if _, err = os.Stat(filepath.Join(root, "mismatch")); !os.IsNotExist(err) {
		t.Fatal("mismatched record remains")
	}
}

// TestFourProxyReport covers unsupported cases, table display, failed cells and pin validation.
func TestFourProxyReport(t *testing.T) {
	folder := fixture(t, t.TempDir(), "run", Sample{"cpu_seconds": 0.001})
	run, err := Load(folder)
	if err != nil {
		t.Fatal(err)
	}
	p := run.Plan
	p.Schema = 2
	p.Native = true
	p.Pooled = true
	p.NativeImage = "test"
	p.Cases = map[string]int{"events": 2, "udp": 2}
	p.Order = []string{"events", "udp"}
	p.Controls = map[string]string{"nginx": "fixture", "traefik": "t", "caddy": "c"}
	p.ControlOrder = []string{"nginx", "traefik", "caddy"}
	savePlan(t, folder, p)
	rows := []Sample{run.Host}
	for _, mode := range p.Order {
		for _, engine := range proxyOrder {
			if mode == "udp" && engine == "caddy" {
				continue
			}
			row := Sample{}
			for k, v := range run.Samples[0] {
				row[k] = v
			}
			row["mode"] = mode
			row["engine"] = engine
			rows = append(rows, row)
		}
	}
	saveSamples(t, folder, rows)
	var output bytes.Buffer
	if good, err := Render(folder, folder, &output); err != nil || !good {
		t.Fatalf("render: %v %v", good, err)
	}
	text := string(readArtifact(t, folder, "comparison.md"))
	for _, part := range []string{"| events | 20 | 20 | 20 | 20 |", "| udp | 20 | 20 | N/A | 20 |", "| udp | 25.00 | 25.00 | N/A | 25.00 |"} {
		if !strings.Contains(text, part) {
			t.Fatal(part)
		}
	}
	if strings.Count(output.String(), "Traefik") != 5 || !strings.Contains(output.String(), "N/A") {
		t.Fatal(output.String())
	}
	saveSamples(t, folder, rows[:len(rows)-1])
	if _, err = Load(folder); err == nil {
		t.Fatal("accepted missing proxy")
	}
	rows[2]["errors"] = 1
	saveSamples(t, folder, rows)
	if good, err := Render(folder, "", nil); err != nil || good {
		t.Fatalf("failed render: %v %v", good, err)
	}
	if !strings.Contains(string(readArtifact(t, folder, "report.md")), "| events | 20 | FAIL | 20 | 20 |") {
		t.Fatal("failure hidden")
	}
	delete(p.Controls, "traefik")
	savePlan(t, folder, p)
	if _, err = Load(folder); err == nil || !strings.Contains(err.Error(), "proxy images") {
		t.Fatal(err)
	}
}

// TestProfilesAndNativeVariants checks optional CPU, allocation and heap reporting.
func TestProfilesAndNativeVariants(t *testing.T) {
	root := t.TempDir()
	folder := fixture(
		t,
		root,
		"run",
		Sample{
			"user_cpu_seconds":   0.0001,
			"system_cpu_seconds": 0.0002,
			"proxy_allocs":       20,
			"proxy_bytes":        400,
			"gc_cycles":          1,
			"gc_cpu_seconds":     0.02,
			"pause_ns":           35000,
			"syscr":              80,
			"syscw":              40,
		},
	)
	run, err := Load(folder)
	if err != nil {
		t.Fatal(err)
	}
	p := run.Plan
	p.Profile = true
	p.Native = true
	p.NativeImage = "test-image"
	for _, variant := range []string{"standard", "pooled"} {
		savePlan(t, folder, p)
		if _, err = Render(folder, "", nil); err != nil {
			t.Fatal(err)
		}
		text := string(readArtifact(t, folder, "report.md"))
		for _, part := range []string{
			"Native Go image (" + variant + ") `test-image`", "| events | go | 2.50 | 5.00 |",
			"| events | 1 | 0.50000 | 10.00 | 1 | 20.00 | 0.035 | 2.00 | 1.00 |",
		} {
			if !strings.Contains(text, part) {
				t.Fatal(part)
			}
		}
		p.Pooled = true
	}
	if _, err = Render(folder, folder, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(readArtifact(t, folder, "comparison.md")), "| Baseline | events | 1 | 0.50000 |") {
		t.Fatal("missing baseline profiles")
	}
	rows := []Sample{
		{
			"engine": "go", "mode": "http", "trial": 1, "verified": 0, "heap_alloc": 1048576,
			"heap_inuse": 2097152, "stack_inuse": 524288, "runtime_bytes": 4194304,
		},
		{"engine": "nginx"},
	}
	lines := profiles(rows, rows)
	if lines[len(lines)-1] != "| Current | http | 1 | 1.00 | 2.00 | 0.50 | 4.00 |" {
		t.Fatal(lines)
	}
	run.Samples[0]["verified"] = 0
	if !strings.Contains(strings.Join(run.cpuBreakdown(), "\n"), "FAIL") {
		t.Fatal("missing CPU failure")
	}
	delete(run.Samples[0], "user_cpu_seconds")
	if run.cpuBreakdown() != nil {
		t.Fatal("partial CPU breakdown")
	}
	p.Runtime = "go"
	run.Plan = p
	if !strings.Contains(strings.Join(run.matrix(), "\n"), "GoForj build: **default image**.") {
		t.Fatal("runtime variant")
	}
}

// TestHoldReport preserves idle verification counts and suppresses rate deltas.
func TestHoldReport(t *testing.T) {
	folder := fixture(t, t.TempDir(), "hold", Sample{"mode": "hold", "verified": 2, "rate": 1})
	run, _ := Load(folder)
	if run != nil {
		t.Fatal("accepted mismatched mode")
	}
	data := readArtifact(t, folder, "plan.json")
	if err := os.WriteFile(filepath.Join(folder, "plan.json"), bytes.ReplaceAll(data, []byte("events"), []byte("hold")), 0644); err != nil {
		t.Fatal(err)
	}
	if good, err := Render(folder, folder, nil); err != nil || !good {
		t.Fatalf("hold: %v %v", good, err)
	}
	if !strings.Contains(string(readArtifact(t, folder, "comparison.md")), "| hold | 2 | 2 |  |") {
		t.Fatal("idle delta")
	}
}

// TestCheckedInRecords proves byte-identical reports, comparisons, CSV and raw provenance.
func TestCheckedInRecords(t *testing.T) {
	records := filepath.Join("..", "..", "..", "bench", "records")
	entries, err := os.ReadDir(records)
	if err != nil {
		t.Fatal(err)
	}
	starts := map[string]string{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		folder := filepath.Join(records, entry.Name())
		run, err := Load(folder)
		if err != nil {
			t.Fatal(err)
		}
		starts[run.Plan.Started] = folder
	}
	if len(starts) == 0 {
		t.Fatal("no records")
	}
	root := t.TempDir()
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		t.Run(entry.Name(), func(t *testing.T) {
			folder := filepath.Join(records, entry.Name())
			baseline := ""
			if ref, err := os.ReadFile(filepath.Join(folder, "baseline.txt")); err == nil {
				baseline = starts[strings.TrimSpace(string(ref))]
				if baseline == "" {
					t.Fatal("missing baseline")
				}
			}
			dest, err := Record(folder, root, entry.Name(), baseline)
			if err != nil {
				t.Fatal(err)
			}
			original, err := os.ReadDir(folder)
			if err != nil {
				t.Fatal(err)
			}
			generated, _ := os.ReadDir(dest)
			if len(original) != len(generated) {
				t.Fatalf("artifact count %d != %d", len(original), len(generated))
			}
			for _, file := range original {
				a, b := readArtifact(t, folder, file.Name()), readArtifact(t, dest, file.Name())
				if !bytes.Equal(a, b) {
					for i := 0; i < len(a) && i < len(b); i++ {
						if a[i] != b[i] {
							lo := i - 60
							if lo < 0 {
								lo = 0
							}
							hi := i + 120
							if hi > len(a) {
								hi = len(a)
							}
							hiB := i + 120
							if hiB > len(b) {
								hiB = len(b)
							}
							t.Fatalf("%s differs byte %d:\nwant %q\ngot  %q", file.Name(), i, a[lo:hi], b[lo:hiB])
						}
					}
					t.Fatalf("%s length differs %d != %d", file.Name(), len(a), len(b))
				}
			}
		})
	}
}

// TestCheckedInFailedObservations preserves failed runs as evidence without promotion.
func TestCheckedInFailedObservations(t *testing.T) {
	root := filepath.Join("..", "..", "..", "bench", "observations")
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, entry := range entries {
		folder := filepath.Join(root, entry.Name())
		if _, err = os.Stat(filepath.Join(folder, "samples.jsonl")); err != nil {
			continue
		}
		count++
		t.Run(entry.Name(), func(t *testing.T) {
			dest := t.TempDir()
			for _, name := range []string{"plan.json", "samples.jsonl"} {
				if err := os.WriteFile(filepath.Join(dest, name), readArtifact(t, folder, name), 0644); err != nil {
					t.Fatal(err)
				}
			}
			if good, err := Render(dest, "", nil); err != nil || good {
				t.Fatalf("failed observation: %v %v", good, err)
			}
			for _, name := range []string{"report.md", "results.csv"} {
				if !bytes.Equal(readArtifact(t, dest, name), readArtifact(t, folder, name)) {
					t.Fatalf("%s changed", name)
				}
			}
			if _, err = Render(dest, folder, nil); err == nil || !strings.Contains(err.Error(), "Baseline contains failed samples") {
				t.Fatal(err)
			}
		})
	}
	if count == 0 {
		t.Fatal("no failed observations")
	}
}

// TestMalformedInputs exercises missing measurements, duplicated trials and plan versions.
func TestMalformedInputs(t *testing.T) {
	for _, field := range []string{"clients", "elapsed", "verified", "rate", "p50_us", "p99_us", "first_p99_us"} {
		t.Run("missing_"+field, func(t *testing.T) {
			folder := fixture(t, t.TempDir(), "run", nil)
			run, err := Load(folder)
			if err != nil {
				t.Fatal(err)
			}
			delete(run.Samples[0], field)
			saveSamples(t, folder, append([]Sample{run.Host}, run.Samples...))
			if _, err = Load(folder); err == nil {
				t.Fatal("accepted missing measurement")
			}
		})
	}
	for _, trial := range []float64{0, 1.5, 2} {
		t.Run("trial_"+strings.ReplaceAll(string(mustJSON(t, trial)), ".", "_"), func(t *testing.T) {
			folder := fixture(t, t.TempDir(), "run", Sample{"trial": trial})
			if _, err := Load(folder); err == nil {
				t.Fatal("accepted invalid trial")
			}
		})
	}
	for _, schema := range []int{0, 3} {
		folder := fixture(t, t.TempDir(), "run", nil)
		run, _ := Load(folder)
		run.Plan.Schema = schema
		savePlan(t, folder, run.Plan)
		if _, err := Load(folder); err == nil {
			t.Fatal("accepted unsupported schema")
		}
	}
	folder := fixture(t, t.TempDir(), "run", nil)
	run, _ := Load(folder)
	saveSamples(t, folder, []Sample{run.Host, run.Samples[0], run.Samples[0]})
	if _, err := Load(folder); err == nil {
		t.Fatal("accepted duplicate trial")
	}
	saveSamples(t, folder, append([]Sample{run.Host, run.Host}, run.Samples...))
	if _, err := Load(folder); err == nil {
		t.Fatal("accepted multiple hosts")
	}
}

// mustJSON labels numeric validation fixtures without obscuring encoding failures.
func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestPlanOrderRoundTrip keeps case and image display order through runner serialization.
func TestPlanOrderRoundTrip(t *testing.T) {
	var plan Plan
	if err := json.Unmarshal([]byte(`{"cases":{"tls":2,"api":1},"controls":{"nginx":"n","traefik":"t","caddy":"c"}}`), &plan); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(`"cases":{"tls":2,"api":1}`)) || !bytes.Contains(data, []byte(`"controls":{"nginx":"n","traefik":"t","caddy":"c"}`)) {
		t.Fatal(string(data))
	}
}

// TestMeasurementValidation prevents malformed measurements from becoming passing baselines.
func TestMeasurementValidation(t *testing.T) {
	fields := []string{
		"errors", "peak_bytes", "cpu_seconds", "first_p99_us", "user_cpu_seconds",
		"system_cpu_seconds", "proxy_allocs", "proxy_bytes", "gc_cycles", "gc_cpu_seconds",
		"pause_ns", "syscr", "syscw", "heap_alloc", "heap_inuse", "stack_inuse", "runtime_bytes",
	}
	for _, field := range fields {
		for _, value := range []any{"1", nil, -1, json.Number("1e400")} {
			t.Run(field+"_"+string(mustJSON(t, value)), func(t *testing.T) {
				root := t.TempDir()
				folder := fixture(t, root, "run", Sample{field: value})
				if _, err := Load(folder); err == nil {
					t.Fatal("accepted malformed measurement")
				}
				if _, err := Record(folder, root, "promoted", ""); err == nil {
					t.Fatal("promoted malformed measurement")
				}
				if _, err := os.Stat(filepath.Join(root, "promoted")); !os.IsNotExist(err) {
					t.Fatal("failed promotion left artifacts")
				}
			})
		}
	}
	for _, field := range []string{"errors", "peak_bytes"} {
		t.Run("missing_"+field, func(t *testing.T) {
			folder := fixture(t, t.TempDir(), "run", nil)
			run, _ := Load(folder)
			delete(run.Samples[0], field)
			saveSamples(t, folder, append([]Sample{run.Host}, run.Samples...))
			if _, err := Load(folder); err == nil {
				t.Fatal("accepted missing measurement")
			}
		})
	}
	for _, field := range []string{"errors", "clients", "trial", "verified", "peak_bytes"} {
		t.Run("fraction_"+field, func(t *testing.T) {
			folder := fixture(t, t.TempDir(), "run", Sample{field: 0.5})
			if _, err := Load(folder); err == nil {
				t.Fatal("accepted fractional counter")
			}
		})
	}
}

// TestOptionalMeasurements preserves legacy runs while requiring complete enabled profiles.
func TestOptionalMeasurements(t *testing.T) {
	folder := fixture(t, t.TempDir(), "run", nil)
	run, err := Load(folder)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = Render(folder, "", nil); err != nil {
		t.Fatal("legacy run without CPU counters:", err)
	}
	run.Plan.Profile = true
	savePlan(t, folder, run.Plan)
	if _, err = Load(folder); err == nil {
		t.Fatal("accepted missing enabled profiling counters")
	}
	run.Plan.Profile = false
	savePlan(t, folder, run.Plan)
	run.Samples[0]["heap_alloc"] = 1
	saveSamples(t, folder, append([]Sample{run.Host}, run.Samples...))
	if _, err = Load(folder); err == nil {
		t.Fatal("accepted incomplete heap snapshot")
	}
	delete(run.Samples[0], "heap_alloc")
	run.Samples[0]["user_cpu_seconds"] = 1
	saveSamples(t, folder, append([]Sample{run.Host}, run.Samples...))
	if _, err = Load(folder); err == nil {
		t.Fatal("accepted incomplete CPU counters")
	}
}

// TestAmbiguousJSON rejects duplicate keys, trailing objects and unknown record kinds.
func TestAmbiguousJSON(t *testing.T) {
	for _, input := range []string{`{"kind":"host","kind":"host"}`, `{"kind":"host"} {"kind":"sample"}`, `{"kind":"unknown"}`, `null`, `[]`} {
		t.Run(input, func(t *testing.T) {
			folder := fixture(t, t.TempDir(), "run", nil)
			if err := os.WriteFile(filepath.Join(folder, "samples.jsonl"), []byte(input+"\n"), 0644); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(folder); err == nil {
				t.Fatal("accepted ambiguous sample input")
			}
		})
	}
	for _, input := range []string{`{"schema":1,"schema":2}`, `{"cases":{"http":1,"http":2}}`, `{} {}`} {
		folder := fixture(t, t.TempDir(), "run", nil)
		if err := os.WriteFile(filepath.Join(folder, "plan.json"), []byte(input), 0644); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(folder); err == nil {
			t.Fatal("accepted ambiguous plan")
		}
	}
	if err := validateJSON([]byte(strings.Repeat("[", 130) + "0" + strings.Repeat("]", 130))); err == nil {
		t.Fatal("accepted excessive nesting")
	}
}

// TestUnreasonablePlans rejects unbounded trial allocation and invalid workload dimensions.
func TestUnreasonablePlans(t *testing.T) {
	for _, modify := range []func(*Plan){
		func(p *Plan) { p.Repeat = int(^uint(0) >> 1) },
		func(p *Plan) { p.Repeat = 0 },
		func(p *Plan) { p.Seconds = 0 },
		func(p *Plan) { p.Seconds = 86401 },
		func(p *Plan) { p.Cases = nil },
		func(p *Plan) { p.Cases = map[string]int{"events": 0} },
		func(p *Plan) { p.Cases = map[string]int{"events": 10000001} },
		func(p *Plan) { p.Workload = "" },
		func(p *Plan) { p.Started = "" },
		func(p *Plan) { p.Commit = "" },
		func(p *Plan) { p.Image = "" },
	} {
		folder := fixture(t, t.TempDir(), "run", nil)
		run, _ := Load(folder)
		modify(&run.Plan)
		savePlan(t, folder, run.Plan)
		if _, err := Load(folder); err == nil {
			t.Fatal("accepted unreasonable plan")
		}
	}
	folder := fixture(t, t.TempDir(), "run", nil)
	run, _ := Load(folder)
	run.Host["cpus"] = "2"
	saveSamples(t, folder, append([]Sample{run.Host}, run.Samples...))
	if _, err := Load(folder); err == nil {
		t.Fatal("accepted invalid host")
	}
}

// TestFourProxyRequiredCounters ensures displayed CPU and enabled heap values cannot default to zero.
func TestFourProxyRequiredCounters(t *testing.T) {
	folder := fixture(t, t.TempDir(), "run", Sample{"cpu_seconds": 0.001})
	run, _ := Load(folder)
	p := run.Plan
	p.Schema = 2
	p.Controls = map[string]string{"traefik": "t", "caddy": "c", "nginx": "fixture"}
	savePlan(t, folder, p)
	rows := []Sample{run.Host}
	for _, engine := range proxyOrder {
		row := Sample{}
		for key, value := range run.Samples[0] {
			row[key] = value
		}
		row["engine"] = engine
		rows = append(rows, row)
	}
	saveSamples(t, folder, rows)
	if _, err := Load(folder); err != nil {
		t.Fatal(err)
	}
	delete(rows[1], "cpu_seconds")
	saveSamples(t, folder, rows)
	if _, err := Load(folder); err == nil {
		t.Fatal("accepted missing matrix CPU")
	}
	rows[1]["cpu_seconds"] = 0.001
	saveSamples(t, folder, rows)
	p.Controls["caddy"] = ""
	savePlan(t, folder, p)
	if _, err := Load(folder); err == nil {
		t.Fatal("accepted empty image pin")
	}
	p.Controls["caddy"] = "c"
	p.Repeat = 2
	savePlan(t, folder, p)
	more := []Sample{run.Host}
	for _, row := range rows[1:] {
		more = append(more, row)
		copy := Sample{}
		for key, value := range row {
			copy[key] = value
		}
		copy["trial"] = 2
		more = append(more, copy)
	}
	for _, field := range []string{"heap_alloc", "heap_inuse", "stack_inuse", "runtime_bytes"} {
		more[1][field] = 1
	}
	saveSamples(t, folder, more)
	if _, err := Load(folder); err == nil {
		t.Fatal("accepted missing heap trial")
	}
}

// TestDirtyProvenanceRequiresBoolean preserves the distinction between clean and unknown inputs.
func TestDirtyProvenanceRequiresBoolean(t *testing.T) {
	for _, replacement := range []string{"", `,"dirty":null`, `,"dirty":"false"`} {
		folder := fixture(t, t.TempDir(), "run", nil)
		data := readArtifact(t, folder, "plan.json")
		data = bytes.ReplaceAll(data, []byte(`,"dirty":false`), []byte(replacement))
		if err := os.WriteFile(filepath.Join(folder, "plan.json"), data, 0644); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(folder); err == nil {
			t.Fatal("accepted unknown dirty provenance")
		}
	}
}
