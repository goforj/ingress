// Package report builds portable reports from immutable ingress benchmark samples.
package report

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	"github.com/goforj/ingress/scripts/internal/lab"
)

// Plan records benchmark inputs and build provenance.
type Plan struct {
	Runtime      string            `json:"runtime,omitempty"`
	Schema       int               `json:"schema"`
	Native       bool              `json:"native,omitempty"`
	Pooled       bool              `json:"pooled,omitempty"`
	Dirty        bool              `json:"dirty"`
	Profile      bool              `json:"profile"`
	Heap         bool              `json:"heap"`
	NativeImage  string            `json:"native_image,omitempty"`
	Workload     string            `json:"workload"`
	Started      string            `json:"started"`
	Image        string            `json:"image"`
	Commit       string            `json:"commit"`
	Arch         string            `json:"arch,omitempty"`
	Go           string            `json:"go,omitempty"`
	Build        string            `json:"build,omitempty"`
	BinarySHA256 string            `json:"binary_sha256,omitempty"`
	Seconds      int               `json:"seconds"`
	Repeat       int               `json:"repeat"`
	Controls     map[string]string `json:"controls,omitempty"`
	Cases        map[string]int    `json:"cases"`
	Order        []string          `json:"-"`
	ControlOrder []string          `json:"-"`
}

// objectKeys preserves JSON object ordering used in published tables and CSV.
func objectKeys(data []byte) ([]string, error) {
	d := json.NewDecoder(bytes.NewReader(data))
	if _, err := d.Token(); err != nil {
		return nil, err
	}
	var keys []string
	for d.More() {
		t, err := d.Token()
		if err != nil {
			return nil, err
		}
		keys = append(keys, t.(string))
		var value json.RawMessage
		if err = d.Decode(&value); err != nil {
			return nil, err
		}
	}
	_, err := d.Token()
	return keys, err
}

// UnmarshalJSON preserves workload and pinned-image ordering from the original plan.
func (p *Plan) UnmarshalJSON(data []byte) error {
	type plain Plan
	var value plain
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	*p = Plan(value)
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	var err error
	if v, ok := raw["cases"]; ok && string(v) != "null" {
		p.Order, err = objectKeys(v)
		if err != nil {
			return err
		}
	}
	if v, ok := raw["controls"]; ok && string(v) != "null" {
		p.ControlOrder, err = objectKeys(v)
	}
	return err
}

// orderedKeys adds new map entries deterministically after known input keys.
func orderedKeys[V any](values map[string]V, order []string) []string {
	result := []string{}
	seen := map[string]bool{}
	for _, key := range order {
		if _, ok := values[key]; ok && !seen[key] {
			result = append(result, key)
			seen[key] = true
		}
	}
	extra := []string{}
	for key := range values {
		if !seen[key] {
			extra = append(extra, key)
		}
	}
	sort.Strings(extra)
	return append(result, extra...)
}

// orderedObject serializes maps in their recorded input order.
func orderedObject[V any](values map[string]V, order []string) json.RawMessage {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, key := range orderedKeys(values, order) {
		if i > 0 {
			b.WriteByte(',')
		}
		k, _ := json.Marshal(key)
		v, _ := json.Marshal(values[key])
		b.Write(k)
		b.WriteByte(':')
		b.Write(v)
	}
	b.WriteByte('}')
	return b.Bytes()
}

// MarshalJSON preserves case and control ordering for new run plans.
func (p Plan) MarshalJSON() ([]byte, error) {
	type plain Plan
	data, err := json.Marshal(plain(p))
	if err != nil {
		return nil, err
	}
	var raw map[string]json.RawMessage
	if err = json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	raw["cases"] = orderedObject(p.Cases, p.Order)
	if p.Controls != nil {
		raw["controls"] = orderedObject(p.Controls, p.ControlOrder)
	}
	// Preserve the ordering used in saved plans for reviewable diffs.
	return orderedObject(raw, []string{
		"runtime", "native", "pooled", "profile", "heap", "schema", "controls",
		"workload", "started", "image", "cases", "seconds", "repeat", "commit", "dirty",
		"arch", "go", "build", "binary_sha256", "native_image",
	}), nil
}

// Sample contains all observed fields, including optional profiling measurements.
type Sample map[string]any

// Run holds original benchmark inputs and samples in their recorded order.
type Run struct {
	Plan    Plan
	Host    map[string]any
	Samples []Sample
	fields  []string
}

// number converts decoded JSON measurements without discarding their CSV spelling.
func number(value any) float64 {
	switch v := value.(type) {
	case json.Number:
		n, _ := v.Float64()
		return n
	case float64:
		return v
	case int:
		return float64(v)
	case int64:
		return float64(v)
	}
	return 0
}

// text returns the textual value of an input field.
func text(value any) string {
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}

// Load validates a complete run before any derived artifacts are written.
func Load(folder string) (*Run, error) {
	data, err := os.ReadFile(filepath.Join(folder, "plan.json"))
	if err != nil {
		return nil, err
	}
	if err = validateJSON(data); err != nil {
		return nil, err
	}
	var provenance map[string]json.RawMessage
	if err = json.Unmarshal(data, &provenance); err != nil {
		return nil, err
	}
	if value := strings.TrimSpace(string(provenance["dirty"])); value != "true" && value != "false" {
		return nil, fmt.Errorf("Missing or invalid dirty provenance")
	}
	r := &Run{}
	if err = json.Unmarshal(data, &r.Plan); err != nil {
		return nil, err
	}
	data, err = os.ReadFile(filepath.Join(folder, "samples.jsonl"))
	if err != nil {
		return nil, err
	}
	hosts := 0
	seenFields := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		if err = validateJSON([]byte(line)); err != nil {
			return nil, err
		}
		var row Sample
		d := json.NewDecoder(strings.NewReader(line))
		d.UseNumber()
		if err = d.Decode(&row); err != nil {
			return nil, err
		}
		switch row["kind"] {
		case "host":
			hosts++
			r.Host = row
		case "sample":
			r.Samples = append(r.Samples, row)
			keys, e := objectKeys([]byte(line))
			if e != nil {
				return nil, e
			}
			for _, key := range keys {
				if key != "kind" && !seenFields[key] {
					r.fields = append(r.fields, key)
					seenFields[key] = true
				}
			}
		default:
			return nil, fmt.Errorf("Unknown benchmark record kind")
		}
	}
	p := r.Plan
	if err = validatePlan(p, len(r.Samples)); err != nil {
		return nil, err
	}
	if !validString(r.Host["arch"]) || !validString(r.Host["docker"]) || !validNumber(r.Host["cpus"], true) || number(r.Host["cpus"]) < 1 {
		return nil, fmt.Errorf("Invalid host metadata")
	}
	_, traefik := p.Controls["traefik"]
	_, caddy := p.Controls["caddy"]
	_, nginx := p.Controls["nginx"]
	if p.Schema == 2 && (len(p.Controls) != 3 || !traefik || !caddy || !nginx || strings.TrimSpace(p.Controls["traefik"]) == "" || strings.TrimSpace(p.Controls["caddy"]) == "" || p.Controls["nginx"] != p.Image) {
		return nil, fmt.Errorf("Missing or inconsistent proxy images")
	}
	expectedCount := 0
	for mode := range p.Cases {
		count := 2
		if p.Schema == 2 {
			count = len(lab.Engines(mode))
		}
		if count == 0 || p.Repeat > (len(r.Samples)-expectedCount)/count {
			return nil, fmt.Errorf("Incomplete or incompatible run in %s", folder)
		}
		expectedCount += count * p.Repeat
	}
	if expectedCount != len(r.Samples) {
		return nil, fmt.Errorf("Incomplete or incompatible run in %s", folder)
	}
	expected := map[string]bool{}
	for mode := range p.Cases {
		engines := []string{"go", "nginx"}
		if p.Schema == 2 {
			engines = lab.Engines(mode)
		}
		for _, engine := range engines {
			for trial := 1; trial <= p.Repeat; trial++ {
				expected[fmt.Sprintf("%s/%s/%d", mode, engine, trial)] = true
			}
		}
	}
	incomplete := func() (*Run, error) { return nil, fmt.Errorf("Incomplete or incompatible run in %s", folder) }
	if hosts != 1 {
		return incomplete()
	}
	for _, row := range r.Samples {
		if err = validateSample(row, p); err != nil {
			return nil, err
		}
		key := fmt.Sprintf("%s/%s/%d", text(row["mode"]), text(row["engine"]), int(number(row["trial"])))
		if !expected[key] {
			return incomplete()
		}
		delete(expected, key)
		mode := text(row["mode"])
		elapsed := number(row["elapsed"])
		rate := number(row["rate"])
		want := number(row["verified"]) / elapsed
		if number(row["clients"]) != float64(p.Cases[mode]) || elapsed <= 0 ||
			(mode != "churn" && elapsed < float64(p.Seconds)) ||
			math.Abs(rate-want) > 1e-9*math.Max(math.Abs(rate), math.Abs(want)) ||
			number(row["p99_us"]) < number(row["p50_us"]) {
			return nil, fmt.Errorf("Inconsistent sample in %s", folder)
		}
	}
	heap := p.Heap
	for _, row := range r.Samples {
		if _, ok := row["heap_alloc"]; ok && row["engine"] == "go" {
			heap = true
		}
	}
	if heap {
		for _, row := range r.Samples {
			if row["engine"] == "go" {
				if _, ok := row["heap_alloc"]; !ok {
					return nil, fmt.Errorf("Incomplete sample heap snapshot")
				}
			}
		}
	}
	return r, nil
}

// Passed checks verification and workload-specific continuity requirements.
func Passed(row Sample) bool {
	mode := text(row["mode"])
	verified := number(row["verified"])
	if verified <= 0 || number(row["errors"]) != 0 || number(row["first_p99_us"]) >= 100000 {
		return false
	}
	switch {
	case strings.HasPrefix(mode, "hold"):
		return verified == number(row["clients"])
	case mode == "churn":
		return verified == 15000
	default:
		return true
	}
}

// Group selects matching samples while retaining trial order.
func (r *Run) Group(mode, engine string) []Sample {
	var rows []Sample
	for _, row := range r.Samples {
		if row["mode"] == mode && row["engine"] == engine {
			rows = append(rows, row)
		}
	}
	return rows
}

// CheckPlan rejects comparisons that changed the workload or pinned controls.
func CheckPlan(plan, previous Plan) error {
	if !reflect.DeepEqual(plan.Controls, previous.Controls) {
		return fmt.Errorf("Use matching trials and pinned proxies. Record a new baseline for this lineup.")
	}
	if previous.Workload != plan.Workload {
		return fmt.Errorf("The driver or workload configuration changed. Use --report to replay the saved run, or record a fresh baseline without --compare.")
	}
	if previous.Seconds != plan.Seconds || previous.Repeat != plan.Repeat || previous.Image != plan.Image || !reflect.DeepEqual(previous.Cases, plan.Cases) || !reflect.DeepEqual(orderedKeys(previous.Cases, previous.Order), orderedKeys(plan.Cases, plan.Order)) {
		return fmt.Errorf("Use matching trials, workloads, duration and image")
	}
	return nil
}

// allPassed keeps failed trials visible across each aggregate.
func allPassed(items []Sample) bool {
	for _, row := range items {
		if !Passed(row) {
			return false
		}
	}
	return true
}

// aggregate returns a trial median or sampled maximum without changing inputs.
func aggregate(items []Sample, field string, maximum bool) float64 {
	values := make([]float64, len(items))
	for i, row := range items {
		values[i] = number(row[field])
	}
	if maximum {
		value := values[0]
		for _, v := range values[1:] {
			value = math.Max(value, v)
		}
		return value
	}
	return lab.Median(values)
}

// Measurement keeps table labels and chart lengths in the same units before rounding.
func Measurement(items []Sample, field string) float64 {
	if len(items) == 0 {
		return 0
	}
	switch field {
	case "rate":
		key := "rate"
		if strings.HasPrefix(text(items[0]["mode"]), "hold") {
			key = "verified"
		}
		return aggregate(items, key, false)
	case "peak_bytes":
		return aggregate(items, field, true) / 1048576
	case "cpu_seconds":
		values := make([]float64, len(items))
		for i, row := range items {
			values[i] = number(row[field]) * 1e6 / number(row["verified"])
		}
		return lab.Median(values)
	default:
		return aggregate(items, field, false) / 1000
	}
}

// Cell formats aggregate measurements with explicit unavailable and failed states.
func Cell(items []Sample, field string) string {
	if len(items) == 0 {
		return "N/A"
	}
	if field == "errors" {
		sum := 0.0
		for _, row := range items {
			sum += number(row["errors"])
		}
		return lab.Number(sum, 0)
	}
	if !allPassed(items) {
		return "FAIL"
	}
	digits := 2
	if field == "rate" {
		digits = 0
	}
	return lab.Number(Measurement(items, field), digits)
}

// Record promotes passing raw inputs atomically with their derived report and provenance.
func Record(folder, root, name, baseline string) (dest string, err error) {
	dest, err = lab.RecordPath(root, name)
	if err != nil {
		return "", err
	}
	if err = os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
		return "", err
	}
	if err = os.Mkdir(dest, 0755); err != nil {
		return "", err
	}
	created := dest
	defer func() {
		if err != nil {
			os.RemoveAll(created)
		}
	}()
	for _, name := range []string{"plan.json", "samples.jsonl"} {
		var data []byte
		data, err = os.ReadFile(filepath.Join(folder, name))
		if err != nil {
			return "", err
		}
		if err = os.WriteFile(filepath.Join(dest, name), data, 0644); err != nil {
			return "", err
		}
	}
	var good bool
	good, err = Render(dest, "", nil)
	if err != nil {
		return "", err
	}
	if !good {
		return "", fmt.Errorf("Cannot promote a failed run to a baseline")
	}
	if baseline != "" {
		if _, err = Render(dest, baseline, nil); err != nil {
			return "", err
		}
		var prev *Run
		prev, err = Load(baseline)
		if err != nil {
			return "", err
		}
		err = os.WriteFile(filepath.Join(dest, "baseline.txt"), []byte(prev.Plan.Started+"\n"), 0644)
	}
	return dest, err
}

// writeFile saves deterministic UTF-8 reports.
func writeFile(folder, name, content string) error {
	return os.WriteFile(filepath.Join(folder, name), []byte(content), 0644)
}

// copyTo writes a complete generated artifact to the requested output.
func copyTo(w io.Writer, value string) error {
	_, err := io.WriteString(w, value)
	return err
}
