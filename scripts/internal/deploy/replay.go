package deploy

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/goforj/ingress/scripts/internal/lab"
	"goforj.dev/command"
)

// ReplayCommand prints reconciled deployment comparison tables from saved runs.
type ReplayCommand struct{ Runs []string }

// Define preserves the report entry point and positional run directories.
func (c *ReplayCommand) Define(cmd *command.Command) {
	cmd.Name("deploy-report").Summary("Compare the default deployment suite across proxies")
	cmd.Description("Use the output of deploy --controls with the default ramp, switch and pressure cases.")
	cmd.Example("Compare archived runs", "./bench/run deploy-report /tmp/deploy-go")
	cmd.Arg(&c.Runs).Required().Help("Deployment output directories with matching environment metadata")
}

// Run validates all inputs before printing side-by-side report tables.
func (c *ReplayCommand) Run(cmd *command.Command) error {
	text, e := tables(c.Runs)
	if e != nil {
		return e
	}
	_, e = fmt.Fprintln(cmd.Stdout(), text)
	return e
}

// columns retains historical comparison layouts without relabeling archived engines.
func columns(current bool) ([]string, []string) {
	if current {
		return []string{"go", "traefik", "caddy", "nginx"}, []string{"GoForj", "Traefik", "Caddy", "NGINX"}
	}
	return []string{"native", "pooled", "traefik", "caddy", "release"}, []string{"Go native", "Go pooled", "Traefik", "Caddy", "NGINX"}
}

// readCase verifies the recorded workload before deriving aggregate metrics.
func readCase(directory, name string) ([]sample, bool, error) {
	path := filepath.Join(directory, name)
	var meta runInfo
	if e := readJSON(filepath.Join(path, "run.json"), &meta); e != nil {
		return nil, false, e
	}
	if meta.Plan != plans[name] || meta.HTTP2 != 25 {
		return nil, false, fmt.Errorf("unexpected workload in %s", path)
	}
	if _, e := summarize(path, slices.Contains(controls, filepath.Base(directory)), io.Discard); e != nil {
		return nil, false, e
	}
	rows, e := readSamples(filepath.Join(path, "samples.jsonl"))
	if e != nil {
		return nil, false, e
	}
	totals := []sample{}
	for _, r := range rows {
		if r.Second == -1 {
			totals = append(totals, r)
		}
	}
	return totals, len(meta.States) > 0 && strings.Contains(meta.States[0], "137 true"), nil
}

// misses counts every offered operation that failed to reach an allowed revision.
func misses(row sample) int {
	if row.Stream == "ledger" {
		return row.Offered - row.Counts["ledger-v1"]
	}
	n := row.Offered - row.Counts["shop-v1"]
	if row.Phase == "deploy" {
		n -= row.Counts["shop-v2"]
	}
	return n
}

// peak converts Docker resource units to MiB and preserves the published rounding.
func peak(path string) (string, string, error) {
	var resources map[string][][2]string
	if e := readJSON(filepath.Join(path, "resources.json"), &resources); e != nil {
		return "", "", e
	}
	cpu, memory := -1.0, -1.0
	for _, pair := range resources["proxy"] {
		n, e := strconv.ParseFloat(strings.TrimSuffix(pair[0], "%"), 64)
		if e != nil {
			return "", "", e
		}
		cpu = max(cpu, n)
		size := pair[1]
		if size == "0B" {
			continue
		}
		if len(size) < 4 {
			return "", "", fmt.Errorf("invalid memory sample %q", size)
		}
		factor, ok := map[string]float64{"KiB": 1.0 / 1024, "MiB": 1, "GiB": 1024}[size[len(size)-3:]]
		if !ok {
			return "", "", fmt.Errorf("invalid memory unit %q", size)
		}
		n, e = strconv.ParseFloat(size[:len(size)-3], 64)
		if e != nil {
			return "", "", e
		}
		memory = max(memory, n*factor)
	}
	if cpu < 0 || memory < 0 {
		return "", "", fmt.Errorf("no Docker resource samples")
	}
	return fmt.Sprintf("%.0f%%", cpu), fmt.Sprintf("%.1f", memory), nil
}

// metrics excludes partial latency observations after an OOM failure.
func metrics(root string) (map[string]string, error) {
	data := map[string]string{}
	for _, name := range []string{"ramp", "switch", "pressure"} {
		if name == "switch" && slices.Contains(controls, filepath.Base(root)) {
			continue
		}
		rows, oom, e := readCase(root, name)
		if e != nil {
			return nil, e
		}
		result := "Pass"
		skips, missed, retries := 0, 0, 0
		for _, row := range rows {
			skips += row.Counts["skipped"]
			missed += misses(row)
			retries += row.Retries
		}
		if missed != 0 {
			result = "Misses"
		}
		if oom {
			result = "OOM"
		}
		data[name+"/result"] = result
		data[name+"/skips"] = lab.Number(float64(skips), 0)
		data[name+"/misses"] = lab.Number(float64(missed), 0)
		data[name+"/retries"] = lab.Number(float64(retries), 0)
		cpu, memory, e := peak(filepath.Join(root, name))
		if e != nil {
			return nil, e
		}
		data[name+"/cpu"] = cpu
		data[name+"/memory"] = memory
		for _, row := range rows {
			key := row.Phase + "/" + row.Stream + "/"
			data[key+"misses"] = lab.Number(float64(misses(row)), 0)
			if !oom && len(row.US) > 0 {
				if len(row.US) < 3 {
					return nil, fmt.Errorf("invalid latency sample")
				}
				data[key+"p99"] = lab.Number(row.US[2]/1000, 2)
			}
		}
	}
	return data, nil
}

// loadRuns requires matching driver and environment evidence across all compared runs.
func loadRuns(directories []string) (map[string]string, error) {
	runs := map[string]string{}
	var baseline map[string]any
	for _, path := range directories {
		var meta map[string]any
		if e := readJSON(filepath.Join(path, "environment.json"), &meta); e != nil {
			return nil, e
		}
		shared := map[string]any{}
		for _, k := range []string{"docker", "cli", "go", "source", "dirty", "driver"} {
			v, ok := meta[k]
			if !ok {
				return nil, fmt.Errorf("missing %s in %s", k, path)
			}
			shared[k] = v
		}
		if baseline == nil {
			baseline = shared
		}
		if !reflect.DeepEqual(shared, baseline) {
			return nil, fmt.Errorf("mismatched run environment in %s", path)
		}
		variant, _ := meta["variant"].(string)
		if !slices.Contains([]string{"go", "native", "pooled", "release"}, variant) {
			return nil, fmt.Errorf("invalid variant in %s", path)
		}
		engines := []string{variant, "traefik", "caddy"}
		if variant == "go" {
			engines = append([]string{variant}, controls...)
		}
		for _, engine := range engines {
			dir := filepath.Join(path, engine)
			if slices.Contains(controls, engine) {
				s, e := os.Stat(dir)
				if os.IsNotExist(e) {
					continue
				}
				if e != nil {
					return nil, e
				}
				if !s.IsDir() {
					continue
				}
			}
			if _, ok := runs[engine]; ok {
				return nil, fmt.Errorf("duplicate run for %s", engine)
			}
			runs[engine] = dir
		}
	}
	_, current := runs["go"]
	names, _ := columns(current)
	if len(runs) != len(names) {
		return nil, fmt.Errorf("need %s", strings.Join(names, ", "))
	}
	for _, name := range names {
		if runs[name] == "" {
			return nil, fmt.Errorf("need %s", strings.Join(names, ", "))
		}
	}
	return runs, nil
}

// tables renders only metrics whose complete workload evidence reconciles.
func tables(directories []string) (string, error) {
	runs, e := loadRuns(directories)
	if e != nil {
		return "", e
	}
	_, current := runs["go"]
	names, labels := columns(current)
	data := []map[string]string{}
	for _, name := range names {
		m, e := metrics(runs[name])
		if e != nil {
			return "", e
		}
		data = append(data, m)
	}
	type detail struct{ label, key string }
	sections := []struct {
		title, name string
		details     []detail
	}{
		{
			"Fast routes",
			"ramp",
			[]detail{
				{"Shop p99 at 5k/s", "r5/shop/p99"},
				{"Shop p99 at 10k/s", "r10/shop/p99"},
				{"Shop p99 at 20k/s", "r20/shop/p99"},
				{"Ledger p99 at 20k/s", "r20/ledger/p99"},
			},
		},
		{
			"Upgrade, rejected startup and rollback",
			"switch",
			[]detail{{"Shop p99", "deploy/shop/p99"}, {"Ledger p99", "deploy/ledger/p99"}, {"Shop slow p99", "deploy/slow/p99"}},
		},
		{
			"Slow requests on Shop",
			"pressure",
			[]detail{
				{"Shop fast misses", "pressure/shop/misses"},
				{"Shop slow misses", "pressure/slow/misses"},
				{"Ledger misses", "pressure/ledger/misses"},
				{"Shop fast p99", "pressure/shop/p99"},
				{"Ledger p99", "pressure/ledger/p99"},
				{"Ledger recovery p99", "recovery/ledger/p99"},
			},
		},
	}
	var b strings.Builder
	for _, section := range sections {
		fmt.Fprintf(&b, "### %s\n\n| Metric | %s |\n| --- |%s\n", section.title, strings.Join(labels, " | "), strings.Repeat(" ---: |", len(names)))
		details := append([]detail{{"Result", section.name + "/result"}}, section.details...)
		details = append(
			details,
			detail{"All misses", section.name + "/misses"},
			detail{"Of which skipped", section.name + "/skips"},
			detail{"Client retries", section.name + "/retries"},
			detail{"Peak CPU", section.name + "/cpu"},
			detail{"Peak MiB", section.name + "/memory"},
		)
		for _, d := range details {
			fmt.Fprintf(&b, "| %s |", d.label)
			for _, m := range data {
				v, ok := m[d.key]
				if !ok {
					v = "N/A"
				}
				fmt.Fprintf(&b, " %s |", v)
			}
			b.WriteByte('\n')
		}
		b.WriteByte('\n')
	}
	return strings.TrimSuffix(b.String(), "\n"), nil
}
