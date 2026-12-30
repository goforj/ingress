package readme

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/goforj/ingress/scripts/internal/lab"
	"github.com/goforj/ingress/scripts/internal/report"
)

// recorded uses real trial shapes, including optional controls and metadata.
func recorded(t *testing.T, name string) *report.Run {
	t.Helper()
	r, err := report.Load(filepath.Join(lab.Bench(), name))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// read keeps fixture failures distinct from assertions about generated content.
func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestPublishedResults checks every checked-in mirror against the source trials.
func TestPublishedResults(t *testing.T) {
	root := lab.Root()
	files, err := artifacts(root)
	if err != nil {
		t.Fatal(err)
	}
	for path, content := range files {
		if got := read(t, filepath.Join(root, path)); got != content {
			t.Errorf("%s is stale, run ./bench/run charts", path)
		}
	}
	readme := read(t, filepath.Join(root, "README.md"))
	_, summary, found := strings.Cut(readme, "## Benchmarks")
	if !found || strings.Contains(strings.ToLower(summary), "pooled") || !strings.Contains(summary, `href="BENCHMARKS.md"`) {
		t.Error("the README needs a single benchmark story linked to BENCHMARKS.md")
	}
	for _, name := range []string{"throughput", "mixed-api", "workloads", "memory"} {
		for _, suffix := range []string{".svg", "-compact.svg"} {
			path := "docs/images/" + name + suffix
			if files[path] == "" || !strings.Contains(files["BENCHMARKS.md"], path) {
				t.Errorf("missing figure or reference %s", path)
			}
			if name == "throughput" && (!strings.Contains(summary, path) || strings.Contains(strings.ToLower(files[path]), "pooled")) {
				t.Errorf("unexpected feature chart %s", path)
			}
		}
	}
}

// TestMatch checks both sides of the comparison before any numbers can be published.
func TestMatch(t *testing.T) {
	current, prior := recorded(t, featured), recorded(t, baseline)
	if err := match(current, prior, prior.Plan.Started); err != nil {
		t.Fatal(err)
	}
	if err := match(current, prior, "unrelated"); err == nil {
		t.Error("ignored the saved baseline timestamp")
	}
	for _, change := range []func(*report.Run){
		func(r *report.Run) { r.Plan.Pooled = true },
		func(r *report.Run) { r.Plan.Runtime = "" },
		func(r *report.Run) { r.Plan.Dirty = true },
		func(r *report.Run) { r.Plan.Profile = true },
		func(r *report.Run) { r.Plan.Heap = true },
		func(r *report.Run) { r.Plan.NativeImage = "" },
		func(r *report.Run) { r.Plan.Cases = map[string]int{"http": 64} },
		func(r *report.Run) { r.Samples = nil },
		func(r *report.Run) { r.Samples = []report.Sample{{"errors": 1, "verified": 10}} },
		func(r *report.Run) { r.Host = nil },
		func(r *report.Run) { r.Plan.Cases = maps.Clone(r.Plan.Cases); r.Plan.Cases["api"]++ },
		func(r *report.Run) { r.Plan.Controls = nil },
		func(r *report.Run) { r.Plan.Repeat++ },
		func(r *report.Run) { r.Plan.Workload = "different" },
	} {
		for _, previous := range []bool{false, true} {
			a, b := *current, *prior
			if previous {
				change(&b)
			} else {
				change(&a)
			}
			if err := match(&a, &b, prior.Plan.Started); err == nil {
				t.Errorf("accepted incompatible comparison %+v / %+v", a.Plan, b.Plan)
			}
		}
	}
}

// TestSweep requires comparable inputs even when an individual proxy has misses.
func TestSweep(t *testing.T) {
	r, full := recorded(t, featured), recorded(t, sweep)
	for i, change := range []func(*report.Plan){
		func(p *report.Plan) { p.Dirty = true },
		func(p *report.Plan) { p.Pooled = true },
		func(p *report.Plan) { p.Runtime = "" },
		func(p *report.Plan) { p.Profile = true },
		func(p *report.Plan) { p.Schema = 1 },
		func(p *report.Plan) { p.Cases = nil },
		func(p *report.Plan) { p.Cases = maps.Clone(p.Cases); delete(p.Cases, "api"); p.Cases["unknown"] = 1 },
		func(p *report.Plan) { p.NativeImage = "other" },
		func(p *report.Plan) { p.Controls = nil },
		func(p *report.Plan) { p.Workload = "changed" },
	} {
		bad := *full
		change(&bad.Plan)
		if _, err := snapshot(r, &bad, map[string]string{}); err == nil {
			t.Errorf("accepted bad sweep %d", i)
		}
	}
	full.Group("tls", "go")[0]["errors"] = 1
	text, err := snapshot(r, full, map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"passed 9 of 10 workloads", "| HTTPS, 1 KiB | FAIL |", full.Plan.Commit} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %s", want)
		}
	}
}

// TestColumns rejects unverified headlines and defines an all-zero scale.
func TestColumns(t *testing.T) {
	r := recorded(t, featured)
	if _, err := column(r, "", "", "unknown", "rate"); err == nil {
		t.Fatal("accepted an empty column")
	}
	r.Group("api", "go")[0]["errors"] = 1
	if err := figures(r, map[string]string{}); err == nil {
		t.Fatal("published a failed trial")
	}
	for _, engine := range lab.Engines("tls") {
		for _, s := range r.Group("tls", engine) {
			s["cpu_seconds"] = 0
		}
	}
	col, err := column(r, "", "", "tls", "cpu_seconds")
	if err != nil || col.Fractions != [4]float64{} || col.Values != [4]string{"0.00", "0.00", "0.00", "0.00"} {
		t.Fatalf("zero column = %+v, %v", col, err)
	}
}

// TestTransportTable checks each published row against the corresponding run.
func TestTransportTable(t *testing.T) {
	guide := read(t, filepath.Join(lab.Bench(), "README.md"))
	for _, mode := range []string{"tcp", "udp"} {
		for _, source := range []string{"records/pooled-" + mode + "-4", "records/pooled-" + mode + "-64", transports} {
			r := recorded(t, source)
			count := lab.Number(float64(r.Plan.Cases[mode]), 0)
			label := "[" + strings.ToUpper(mode) + ", " + count + "](" + source + "/report.md)"
			reportText := read(t, filepath.Join(lab.Bench(), source, "report.md"))
			_, rest, ok := strings.Cut(reportText, "\n| "+mode+" |")
			row, _, _ := strings.Cut(rest, "\n")
			if !ok || strings.Count(guide, "| "+label+" |"+row) != 1 {
				t.Errorf("transport row does not match %s", source)
			}
		}
	}
}

// TestSection preserves surrounding prose and rejects ambiguous edit boundaries.
func TestSection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "example.md")
	const start, end = "<!-- demo:start -->", "<!-- demo:end -->"
	if _, err := section(path, "demo", "new"); err == nil {
		t.Fatal("missing file accepted")
	}
	for _, source := range []string{"", start, end, end + start, start + start + end, start + end + end, "before" + start + "old" + end + "after"} {
		if err := os.WriteFile(path, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
		got, err := section(path, "demo", "new")
		if strings.Contains(source, "old") {
			if err != nil || got != "before"+start+"\n\nnew\n\n"+end+"after" {
				t.Fatalf("section %q, %v", got, err)
			}
		} else if err == nil {
			t.Errorf("accepted %q", source)
		}
	}
}
