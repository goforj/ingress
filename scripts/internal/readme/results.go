// Package readme builds copyable tables and standalone SVGs from the same trials.
package readme

import (
	_ "embed"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"text/template"

	"github.com/goforj/ingress/scripts/internal/chart"
	"github.com/goforj/ingress/scripts/internal/lab"
	"github.com/goforj/ingress/scripts/internal/report"
)

const (
	featured   = "records/unified"
	baseline   = "records/before-unified"
	sweep      = "observations/unified-workloads"
	transports = "observations/pooled-sweep-486fcca"
	memory     = "soaks/validated-22h"
)

// templateText owns the generated section of BENCHMARKS.md.
//
//go:embed benchmarks.md.tmpl
var templateText string

// results keeps the public explanation separate from the measurement logic.
var results = template.Must(template.New("benchmarks").Option("missingkey=error").Parse(templateText))

// workload fixes the display order independently of the order of execution.
type workload struct{ mode, short, label string }

var workloads = []workload{
	{"tls", "HTTPS", "HTTPS, 1 KiB"},
	{"api", "API", "Mixed API"},
	{"upload", "Upload", "Upload, 1 MiB"},
	{"download", "Download", "Download, 1 MiB"},
	{"events", "Events", "Event streams"},
	{"churn", "Fresh TLS", "Fresh TLS connections"},
	{"http", "Redirect", "HTTP redirects"},
	{"tcp", "TCP", "TCP relay"},
	{"udp", "UDP", "UDP echoes"},
	{"hold", "Idle", "Idle connections (count)"},
}

// clean excludes instrumented builds, local changes and historical variants.
func clean(p report.Plan) bool {
	return p.Schema == 2 && p.Runtime == "go" && !p.Pooled && !p.Dirty && !p.Profile && !p.Heap && p.NativeImage != ""
}

// verified rejects a whole result if even one of its trials failed.
func verified(samples []report.Sample) bool {
	return len(samples) > 0 && !slices.ContainsFunc(samples, func(s report.Sample) bool { return !report.Passed(s) })
}

// match refuses to publish a baseline taken from a different machine or workload.
func match(current, before *report.Run, started string) error {
	for _, r := range []*report.Run{current, before} {
		cases := r.Plan.Cases
		if !clean(r.Plan) || len(cases) != 3 || cases["api"] == 0 || cases["http"] == 0 || cases["tls"] == 0 || !verified(r.Samples) {
			return fmt.Errorf("use a clean, verified release build for the README")
		}
	}
	if err := report.CheckPlan(current.Plan, before.Plan); err != nil {
		return err
	}
	if !reflect.DeepEqual(before.Host, current.Host) || before.Plan.Started != strings.TrimSpace(started) || before.Plan.Started == "" {
		return fmt.Errorf("use the recorded baseline on the same host")
	}
	return nil
}

// column computes the scale before rounding and requires a complete comparison.
func column(r *report.Run, label, unit, mode, field string) (chart.Column, error) {
	col := chart.Column{Label: label, Unit: unit}
	for i, engine := range lab.Engines("") {
		samples := r.Group(mode, engine)
		if !verified(samples) {
			return chart.Column{}, fmt.Errorf("unverified results for %s on %s", mode, engine)
		}
		col.Values[i] = report.Cell(samples, field)
		col.Fractions[i] = report.Measurement(samples, field)
	}
	if high := slices.Max(col.Fractions[:]); high > 0 {
		for i := range col.Fractions {
			col.Fractions[i] /= high
		}
	}
	return col, nil
}

// figures pairs each desktop plot with an equally detailed narrow layout.
func figures(r *report.Run, images map[string]string) error {
	clients := func(mode string) string { return fmt.Sprintf("%d clients", r.Plan.Cases[mode]) }
	type metric struct{ label, unit, mode, field string }
	for _, spec := range []struct {
		name, title, heading, direction string
		metrics                         [3]metric
	}{
		{"throughput", "Verified requests per second with two CPUs per proxy", "Requests/s", "Higher is better", [3]metric{
			{"HTTP redirects", clients("http"), "http", "rate"},
			{"Mixed API", clients("api"), "api", "rate"},
			{"HTTPS · 1 KiB", clients("tls"), "tls", "rate"},
		}},
		{"mixed-api", "Mixed API latency and resource use with " + clients("api"), "Mixed API", "Lower is better", [3]metric{
			{"p99 latency", "Milliseconds", "api", "p99_us"},
			{"CPU / request", "Microseconds", "api", "cpu_seconds"},
			{"Peak memory", "MiB", "api", "peak_bytes"},
		}},
	} {
		var cols [3]chart.Column
		for i, m := range spec.metrics {
			col, err := column(r, m.label, m.unit, m.mode, m.field)
			if err != nil {
				return err
			}
			cols[i] = col
		}
		for _, suffix := range []string{"", "-compact"} {
			images[spec.name+suffix+".svg"] = chart.Comparison(spec.title, spec.heading, spec.direction, cols, suffix != "")
		}
	}
	return nil
}

// row uses the same failure and unsupported markers as the individual report.
func row(r *report.Run, label, mode, field string) chart.RateRow {
	out := chart.RateRow{Label: label, Clients: r.Plan.Cases[mode]}
	for i, engine := range lab.Engines("") {
		out.Values[i] = report.Cell(r.Group(mode, engine), field)
	}
	return out
}

// table keeps four comparable columns, even when a proxy lacks a protocol.
func table(heading string, rows []chart.RateRow) string {
	headers := []string{heading}
	for _, key := range lab.Engines("") {
		headers = append(headers, lab.Label(key))
	}
	lines := []string{"| " + strings.Join(headers, " | ") + " |", "|---|---:|---:|---:|---:|"}
	for _, r := range rows {
		lines = append(lines, "| "+r.Label+" | "+strings.Join(r.Values[:], " | ")+" |")
	}
	return strings.Join(lines, "\n")
}

// snapshot accepts failed control trials in the full sweep and shows them as
// FAIL. The headline figures require a separate verified comparison.
func snapshot(r, full *report.Run, images map[string]string) (string, error) {
	p, all := r.Plan, full.Plan
	if !clean(all) || !maps.Equal(all.Controls, p.Controls) || all.NativeImage != p.NativeImage || all.Workload != p.Workload || len(all.Cases) != len(workloads) {
		return "", fmt.Errorf("select a clean sweep of the same image and all ten workloads")
	}
	var wide, narrow []chart.RateRow
	passed := 0
	for _, w := range workloads {
		if all.Cases[w.mode] <= 0 {
			return "", fmt.Errorf("sweep missing %s", w.mode)
		}
		if verified(full.Group(w.mode, "go")) {
			passed++
		}
		item := row(full, w.label, w.mode, "rate")
		wide = append(wide, item)
		item.Label = w.short
		narrow = append(narrow, item)
	}
	const title = "Operations per second and idle connection counts"
	images["workloads.svg"] = chart.Rates(title, "Operations/s", wide, true)
	images["workloads-compact.svg"] = chart.Rates(title, "Ops/s", narrow, false)
	var requests []chart.RateRow
	cases := []workload{{"http", "Redirect", "Redirects"}, {"api", "API", "Mixed API"}, {"tls", "HTTPS", "HTTPS"}}
	for _, w := range cases {
		requests = append(requests, row(r, w.short, w.mode, "rate"))
	}
	images["requests.svg"] = chart.Rates("Requests per second", "Req/s", requests, false)
	metric := func(heading, field string) string {
		var rows []chart.RateRow
		for _, w := range cases {
			label := fmt.Sprintf("%s, %d clients", w.label, p.Cases[w.mode])
			rows = append(rows, row(r, label, w.mode, field))
		}
		return table(heading, rows)
	}
	var text strings.Builder
	err := results.Execute(&text, map[string]any{
		"Featured": featured, "Sweep": sweep, "API": p.Cases["api"], "TLS": p.Cases["tls"],
		"Repeat": p.Repeat, "Seconds": p.Seconds, "Commit": all.Commit, "Trials": all.Repeat,
		"Passed": passed, "Total": len(workloads), "Operations": table("Operations/s", wide),
		"Rates": metric("Requests/s", "rate"), "Latency": metric("p99 latency (ms)", "p99_us"),
		"CPU": metric("CPU per request (µs)", "cpu_seconds"), "Memory": metric("Peak memory (MiB)", "peak_bytes"),
	})
	return strings.TrimSpace(text.String()), err
}
