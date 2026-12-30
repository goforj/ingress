package report

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"

	"github.com/goforj/ingress/scripts/internal/lab"
)

// tableTitles defines the stable order of the published matrix.
var tableTitles = []string{
	"Verified operations per second", "Total errors", "p99 latency in milliseconds",
	"Peak memory in MiB", "CPU microseconds per verified operation",
}

// tableFields maps each published matrix to its measurement.
var tableFields = []string{"rate", "errors", "p99_us", "peak_bytes", "cpu_seconds"}

// proxyOrder preserves the public comparison column order.
var proxyOrder = []string{"go", "traefik", "caddy", "nginx"}

// table builds one comparison matrix in the original workload order.
func (r *Run) table(field string) [][]string {
	rows := [][]string{{"Workload", "GoForj", "Traefik", "Caddy", "NGINX"}}
	for _, mode := range orderedKeys(r.Plan.Cases, r.Plan.Order) {
		row := []string{mode}
		for _, engine := range proxyOrder {
			row = append(row, Cell(r.Group(mode, engine), field))
		}
		rows = append(rows, row)
	}
	return rows
}

// matrix describes the build and all four pinned proxies.
func (r *Run) matrix() []string {
	p := r.Plan
	variant := "standalone lab"
	if p.Runtime == "go" {
		variant = "default image"
	} else if p.Native {
		variant = "standard"
		if p.Pooled {
			variant = "pooled"
		}
	}
	notes := []string{fmt.Sprintf("GoForj build: **%s**.", variant)}
	if _, ok := p.Cases["http"]; ok {
		if p.Native {
			notes = append(notes, "HTTP checks the HTTPS destination and permanent GET redirect (301 for Traefik, 308 for the others).")
		} else {
			notes = append(notes, "HTTP verifies cleartext forwarding.")
		}
	}
	idle, unsupported := false, false
	for mode := range p.Cases {
		idle = idle || strings.HasPrefix(mode, "hold")
		found := false
		for _, engine := range lab.Engines(mode) {
			found = found || engine == "caddy"
		}
		unsupported = unsupported || !found
	}
	if idle {
		notes = append(notes, "Idle rows show verified connections after the wait.")
	}
	if unsupported {
		notes = append(notes, "N/A marks raw TCP and UDP workloads unavailable in stock Caddy.")
	}
	if !allPassed(r.Samples) {
		notes = append(notes, "**FAIL** marks failed verification. See the trial medians for counts and observed rates.")
	}
	lines := []string{strings.Join(notes, " "), ""}
	for i, title := range tableTitles {
		table := r.table(tableFields[i])
		lines = append(lines, "## "+title, "", "| "+strings.Join(table[0], " | ")+" |", "|---|---:|---:|---:|---:|")
		for _, row := range table[1:] {
			lines = append(lines, "| "+strings.Join(row, " | ")+" |")
		}
		lines = append(lines, "")
	}
	lines = append(lines, "## Proxy images", "")
	if p.Native {
		lines = append(lines, fmt.Sprintf("- GoForj: `%s`", p.NativeImage))
	}
	for _, engine := range orderedKeys(p.Controls, p.ControlOrder) {
		lines = append(lines, fmt.Sprintf("- %s: `%s`", lab.Label(engine), p.Controls[engine]))
	}
	return append(lines, "", "## Trial medians", "")
}

// PrintTables displays a compact matrix for interactive replay.
func (r *Run) PrintTables(w io.Writer) error {
	for mode := range r.Plan.Cases {
		if strings.HasPrefix(mode, "hold") {
			if err := copyTo(w, "Idle rows show verified connections after the wait.\n"); err != nil {
				return err
			}
			break
		}
	}
	for i, title := range tableTitles {
		if err := copyTo(w, "\n"+title+"\n"); err != nil {
			return err
		}
		table := r.table(tableFields[i])
		widths := make([]int, len(table[0]))
		for _, row := range table {
			for i, value := range row {
				if len(value) > widths[i] {
					widths[i] = len(value)
				}
			}
		}
		for _, row := range table {
			values := make([]string, len(row))
			for i, value := range row {
				if i == 0 {
					values[i] = value + strings.Repeat(" ", widths[i]-len(value))
				} else {
					values[i] = strings.Repeat(" ", widths[i]-len(value)) + value
				}
			}
			if err := copyTo(w, strings.Join(values, "  ")+"\n"); err != nil {
				return err
			}
		}
	}
	return copyTo(w, "\n")
}

// groupKeys retains first-seen workload and engine ordering in raw samples.
func (r *Run) groupKeys() [][2]string {
	var keys [][2]string
	seen := map[[2]string]bool{}
	for _, row := range r.Samples {
		key := [2]string{text(row["mode"]), text(row["engine"])}
		if !seen[key] {
			keys = append(keys, key)
			seen[key] = true
		}
	}
	return keys
}

// percent matches the signed one-decimal change used in saved reports.
func percent(new, old float64) string {
	if old == 0 {
		return ""
	}
	return fmt.Sprintf("%+.1f%%", (new/old-1)*100)
}

// summary renders legacy two-proxy reports without changing their historical layout.
func (r *Run) summary() []string {
	lines := []string{
		"## Go compared with NGINX", "",
		"Rates count verified operations per second. Idle tests show connections verified after the wait. A positive rate difference favors Go.",
		"",
		"| Workload | Go | NGINX | Rate difference | Go p99 ms | NGINX p99 ms | Go peak MiB | NGINX peak MiB |",
		"|---|---:|---:|---:|---:|---:|---:|---:|",
	}
	seen := map[string]bool{}
	for _, key := range r.groupKeys() {
		mode := key[0]
		if seen[mode] {
			continue
		}
		seen[mode] = true
		goRows, nginx := r.Group(mode, "go"), r.Group(mode, "nginx")
		idle := strings.HasPrefix(mode, "hold")
		field := "rate"
		if idle {
			field = "verified"
		}
		a, b := aggregate(goRows, field, false), aggregate(nginx, field, false)
		delta := ""
		if !idle {
			delta = percent(a, b)
		}
		if !allPassed(goRows) || !allPassed(nginx) {
			delta = "FAIL"
		}
		lines = append(
			lines,
			fmt.Sprintf(
				"| %s | %s | %s | %s | %.2f | %.2f | %.1f | %.1f |", mode, lab.Number(a, 0), lab.Number(b, 0),
				delta, aggregate(goRows, "p99_us", false)/1000, aggregate(nginx, "p99_us", false)/1000,
				aggregate(goRows, "peak_bytes", true)/1048576, aggregate(nginx, "peak_bytes", true)/1048576,
			),
		)
	}
	return append(lines, "", "## Trial medians", "")
}

// detail renders trial medians and optional same-proxy baseline deltas.
func detail(key [2]string, items, prior []Sample) string {
	mode, engine := key[0], key[1]
	good := allPassed(items)
	change := ""
	if len(prior) > 0 {
		delta := func(field string, maximum bool) string {
			old := aggregate(prior, field, maximum)
			if !good {
				return ""
			}
			return percent(aggregate(items, field, maximum), old)
		}
		speed := ""
		if !strings.HasPrefix(mode, "hold") {
			speed = delta("rate", false)
		}
		change = fmt.Sprintf(" %s | %s | %s |", speed, delta("p99_us", false), delta("peak_bytes", true))
	}
	rate := "idle"
	if !strings.HasPrefix(mode, "hold") {
		rate = lab.Number(aggregate(items, "rate", false), 0)
	}
	event := ""
	if mode == "events" {
		event = fmt.Sprintf("%.2f", aggregate(items, "first_p99_us", false)/1000)
	}
	errors := 0.0
	for _, row := range items {
		errors += number(row["errors"])
	}
	status := ""
	if !good {
		status = " FAIL"
	}
	return fmt.Sprintf(
		"| %s | %s | %s | %s | %.2f | %.2f | %s | %.1f | %.0f%s |%s", mode, engine,
		text(items[0]["clients"]), rate, aggregate(items, "p50_us", false)/1000,
		aggregate(items, "p99_us", false)/1000, event, aggregate(items, "peak_bytes", true)/1048576,
		errors, status, change,
	)
}

// cpuBreakdown includes split CPU measurements only when every trial supplies them.
func (r *Run) cpuBreakdown() []string {
	for _, row := range r.Samples {
		if _, ok := row["user_cpu_seconds"]; !ok {
			return nil
		}
		if _, ok := row["system_cpu_seconds"]; !ok {
			return nil
		}
	}
	lines := []string{
		"", "## Proxy CPU per verified operation", "",
		"Median microseconds of CPU time across trials, measured in the proxy container after warmup. Failed trials are marked FAIL.",
		"", "| Workload | Proxy | User µs | Kernel µs |", "|---|---|---:|---:|",
	}
	for _, key := range r.groupKeys() {
		items := r.Group(key[0], key[1])
		if !allPassed(items) {
			lines = append(lines, fmt.Sprintf("| %s | %s | FAIL | FAIL |", key[0], key[1]))
			continue
		}
		values := []float64{}
		for _, field := range []string{"user_cpu_seconds", "system_cpu_seconds"} {
			trials := []float64{}
			for _, row := range items {
				trials = append(trials, number(row[field])*1e6/number(row["verified"]))
			}
			values = append(values, lab.Median(trials))
		}
		lines = append(lines, fmt.Sprintf("| %s | %s | %.2f | %.2f |", key[0], key[1], values[0], values[1]))
	}
	return lines
}

// profiles preserves per-trial profiling and optional forced-GC snapshots.
func profiles(rows, baseline []Sample) []string {
	lead, rule := "", ""
	runs := [][]Sample{rows}
	prefixes := []string{""}
	if len(baseline) > 0 {
		lead = "| Run "
		rule = "|---"
		runs = [][]Sample{baseline, rows}
		prefixes = []string{"| Baseline ", "| Current "}
	}
	lines := []string{
		"", "## Go proxy profiles", "",
		"Counters cover the timed interval after warmup, including profiling overhead. Linux syscr and syscw count read and write calls and omit some socket operations. Only Go runs with CPU sampling, so use an unprofiled run for throughput comparisons.",
		"",
		lead + "| Case | Trial | Allocs/op | B/op | GC cycles | GC CPU ms | Pause ms | syscr/op | syscw/op |",
		rule + "|---|---:|---:|---:|---:|---:|---:|---:|---:|",
	}
	for i, samples := range runs {
		for _, row := range samples {
			if row["engine"] != "go" {
				continue
			}
			prefix := prefixes[i]
			count := number(row["verified"])
			if count == 0 {
				lines = append(lines, fmt.Sprintf("%s| %s | %s | FAIL | | | | | | |", prefix, text(row["mode"]), text(row["trial"])))
				continue
			}
			lines = append(
				lines,
				fmt.Sprintf(
					"%s| %s | %s | %.5f | %.2f | %s | %.2f | %.3f | %.2f | %.2f |", prefix, text(row["mode"]),
					text(row["trial"]), number(row["proxy_allocs"])/count, number(row["proxy_bytes"])/count,
					text(row["gc_cycles"]), number(row["gc_cpu_seconds"])*1000, number(row["pause_ns"])/1e6,
					number(row["syscr"])/count, number(row["syscw"])/count,
				),
			)
		}
	}
	heap := false
	for _, row := range rows {
		_, ok := row["heap_alloc"]
		heap = heap || ok
	}
	if heap {
		lines = append(
			lines, "", "### Go memory snapshot", "",
			"The probe forces a GC about 250 ms into the run. Values are MiB and include profiling overhead. Heap spans include live objects. The runtime total includes heap spans, stacks and other Go memory (Sys minus HeapReleased). These numbers overlap and differ from container peak memory.",
			"", lead+"| Case | Trial | Live heap | Heap spans | Stacks | Runtime total |",
			rule+"|---|---:|---:|---:|---:|---:|",
		)
		for i, samples := range runs {
			for _, row := range samples {
				if row["engine"] != "go" {
					continue
				}
				values := []string{}
				for _, field := range []string{"heap_alloc", "heap_inuse", "stack_inuse", "runtime_bytes"} {
					values = append(values, fmt.Sprintf("%.2f", number(row[field])/1048576))
				}
				lines = append(lines, fmt.Sprintf("%s| %s | %s | %s |", prefixes[i], text(row["mode"]), text(row["trial"]), strings.Join(values, " | ")))
			}
		}
	}
	return lines
}

// csvValue preserves scalar formatting and the spelling of recorded JSON numbers.
func csvValue(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case bool:
		if v {
			return "True"
		}
		return "False"
	case float64:
		return strconv.FormatFloat(v, 'g', -1, 64)
	default:
		return text(value)
	}
}

// Render validates inputs and writes stable CSV, Markdown and optional console tables.
func Render(folder, baseline string, display io.Writer) (bool, error) {
	r, err := Load(folder)
	if err != nil {
		return false, err
	}
	var prev *Run
	if baseline != "" {
		prev, err = Load(baseline)
		if err != nil {
			return false, err
		}
		if err = CheckPlan(r.Plan, prev.Plan); err != nil {
			return false, err
		}
		if !reflect.DeepEqual(r.Host, prev.Host) {
			return false, fmt.Errorf("Use matching host metadata")
		}
		if !allPassed(prev.Samples) {
			return false, fmt.Errorf("Baseline contains failed samples")
		}
	}
	var buffer bytes.Buffer
	writer := csv.NewWriter(&buffer)
	writer.Write(r.fields)
	for _, row := range r.Samples {
		values := make([]string, len(r.fields))
		for i, field := range r.fields {
			values[i] = csvValue(row[field])
		}
		writer.Write(values)
	}
	writer.Flush()
	if err = writer.Error(); err != nil {
		return false, err
	}
	if err = writeFile(folder, "results.csv", buffer.String()); err != nil {
		return false, err
	}
	p := r.Plan
	suffix := "."
	if p.Dirty {
		suffix = " with local changes."
	}
	lines := []string{
		"# Ingress benchmark", "", fmt.Sprintf("Run %s at `%s`%s", p.Started, p.Commit, suffix),
		fmt.Sprintf(
			"%s, %s host CPUs, Docker %s. Each proxy uses two CPUs.", text(r.Host["arch"]),
			text(r.Host["cpus"]), text(r.Host["docker"]),
		),
		fmt.Sprintf(
			"Trials per proxy: %d. Timed workloads run for %d s. Churn uses 15,000 fresh TLS connections. Values are medians across trials, with total errors and maximum sampled memory.",
			p.Repeat, p.Seconds,
		),
		"",
	}
	if p.Schema == 2 {
		lines = append(lines, r.matrix()...)
		if display != nil {
			if err = r.PrintTables(display); err != nil {
				return false, err
			}
		}
	} else if p.Native {
		variant := "standard"
		if p.Pooled {
			variant = "pooled"
		}
		lines = append(
			lines,
			fmt.Sprintf(
				"Native Go image (%s) `%s` against the pinned NGINX lab configuration. HTTP measures verified redirects to HTTPS.",
				variant, p.NativeImage,
			),
			"",
		)
	}
	if p.Schema == 1 {
		lines = append(lines, r.summary()...)
	}
	columns, rule := "", ""
	if prev != nil {
		lines = append(lines, fmt.Sprintf("Changes compare each proxy to its own results from %s. Lower p99 and peak memory are better.", prev.Plan.Started), "")
		columns = " Rate change | p99 change | Peak change |"
		rule = "---:|---:|---:|"
	}
	lines = append(
		lines,
		"| Workload | Proxy | Clients | Verified/s | p50 ms | p99 ms | First event p99 ms | Peak MiB | Errors |"+columns,
		"|---|---|---:|---:|---:|---:|---:|---:|---:|"+rule,
	)
	for _, key := range r.groupKeys() {
		var prior []Sample
		if prev != nil {
			prior = prev.Group(key[0], key[1])
		}
		lines = append(lines, detail(key, r.Group(key[0], key[1]), prior))
	}
	lines = append(lines, r.cpuBreakdown()...)
	if p.Profile {
		var data []Sample
		if prev != nil {
			data = prev.Samples
		}
		lines = append(lines, profiles(r.Samples, data)...)
	}
	name := "report.md"
	if prev != nil {
		name = "comparison.md"
	}
	if err = writeFile(folder, filepath.Base(name), strings.Join(lines, "\n")+"\n"); err != nil {
		return false, err
	}
	return allPassed(r.Samples), nil
}
