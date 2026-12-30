package readme

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/goforj/ingress/scripts/internal/chart"
	"github.com/goforj/ingress/scripts/internal/lab"
	"github.com/goforj/ingress/scripts/internal/report"
	"github.com/goforj/ingress/scripts/internal/soak"
	"goforj.dev/command"
)

// Command refreshes the published comparisons without invoking any live workload.
type Command struct {
	Check bool
}

// Define exposes a read-only check for CI and local review.
func (c *Command) Define(cmd *command.Command) {
	cmd.Name("charts").Summary("Refresh benchmark tables and SVGs from saved trials")
	cmd.Flag(&c.Check).Help("Show stale outputs and exit 1 without writing files")
	cmd.Example("Check the published results", "./bench/run charts --check")
}

// Run verifies all inputs before updating any file in the checkout.
func (c *Command) Run(cmd *command.Command) error {
	outputs, err := artifacts(lab.Root())
	if err != nil {
		return err
	}
	stale := false
	for _, name := range slices.Sorted(maps.Keys(outputs)) {
		data := outputs[name]
		path := filepath.Join(lab.Root(), name)
		previous, err := os.ReadFile(path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if string(previous) == data {
			continue
		}
		if c.Check {
			fmt.Fprintln(cmd.Stderr(), "Stale", name)
			stale = true
			continue
		}
		if err := os.WriteFile(path, []byte(data), 0644); err != nil {
			return err
		}
		fmt.Fprintln(cmd.Stdout(), "Updated", name)
	}
	if stale {
		return errors.New("run ./bench/run charts to refresh the published results")
	}
	return nil
}

// section protects hand-written text by requiring one unambiguous marker pair.
func section(path, name, body string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	text := string(data)
	start, end := "<!-- "+name+":start -->", "<!-- "+name+":end -->"
	before, rest, _ := strings.Cut(text, start)
	_, after, ok := strings.Cut(rest, end)
	if !ok || strings.Count(text, start) != 1 || strings.Count(text, end) != 1 {
		return "", fmt.Errorf("%s needs one ordered pair of %s markers", path, name)
	}
	return before + start + "\n\n" + body + "\n\n" + end + after, nil
}

// transportTable links each TCP and UDP rate to a matching archived trial.
func transportTable(bench string) (string, error) {
	base, err := report.Load(filepath.Join(bench, transports))
	if err != nil {
		return "", err
	}
	var rows []chart.RateRow
	for _, mode := range []string{"tcp", "udp"} {
		for _, source := range []string{"records/pooled-" + mode + "-4", "records/pooled-" + mode + "-64", transports} {
			r, err := report.Load(filepath.Join(bench, source))
			if err != nil {
				return "", err
			}
			p, prev := r.Plan, base.Plan
			if p.Dirty || p.Cases[mode] <= 0 || p.NativeImage != prev.NativeImage || !maps.Equal(p.Controls, prev.Controls) ||
				p.Workload != prev.Workload || p.Repeat != prev.Repeat || p.Seconds != prev.Seconds || !reflect.DeepEqual(r.Host, base.Host) {
				return "", fmt.Errorf("incompatible %s transport record at %s", mode, source)
			}
			count := lab.Number(float64(p.Cases[mode]), 0)
			label := fmt.Sprintf("[%s, %s](%s/report.md)", strings.ToUpper(mode), count, source)
			rows = append(rows, row(r, label, mode, "rate"))
		}
	}
	return table("Clients", rows), nil
}

// memoryCharts rebuilds each archived timeline and reuses the verified long
// run for the public charts. An observed failure stays in its own archive.
func memoryCharts(bench string, outputs, images map[string]string) error {
	for _, collection := range []string{"soaks", "observations"} {
		entries, err := os.ReadDir(filepath.Join(bench, collection))
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			name := collection + "/" + entry.Name()
			dir := filepath.Join(bench, name)
			if collection == "observations" {
				if _, err := os.Stat(filepath.Join(dir, "memory.svg")); errors.Is(err, os.ErrNotExist) {
					continue
				}
			}
			files, passed, err := soak.Artifacts(dir)
			if err != nil {
				return err
			}
			if (collection == "soaks") != passed {
				return fmt.Errorf("unexpected soak result in %s", name)
			}
			for _, image := range []string{"memory.svg", "memory-compact.svg"} {
				outputs["bench/"+name+"/"+image] = files[image]
				if name == memory {
					images[image] = files[image]
				}
			}
		}
	}
	if images["memory.svg"] == "" {
		return fmt.Errorf("missing published soak at %s", memory)
	}
	return nil
}

// artifacts derives all Markdown sections and both SVG layouts from raw records.
func artifacts(root string) (map[string]string, error) {
	bench := filepath.Join(root, "bench")
	r, err := report.Load(filepath.Join(bench, featured))
	if err != nil {
		return nil, err
	}
	before, err := report.Load(filepath.Join(bench, baseline))
	if err != nil {
		return nil, err
	}
	started, err := os.ReadFile(filepath.Join(bench, featured, "baseline.txt"))
	if err != nil {
		return nil, err
	}
	if err := match(r, before, string(started)); err != nil {
		return nil, err
	}
	full, err := report.Load(filepath.Join(bench, sweep))
	if err != nil {
		return nil, err
	}
	images := map[string]string{}
	if err := figures(r, images); err != nil {
		return nil, err
	}
	body, err := snapshot(r, full, images)
	if err != nil {
		return nil, err
	}
	results, err := section(filepath.Join(root, "BENCHMARKS.md"), "benchmarks", body)
	if err != nil {
		return nil, err
	}
	rows, err := transportTable(bench)
	if err != nil {
		return nil, err
	}
	guide, err := section(filepath.Join(bench, "README.md"), "transports", rows)
	if err != nil {
		return nil, err
	}
	outputs := map[string]string{"BENCHMARKS.md": results, "bench/README.md": guide}
	if err := memoryCharts(bench, outputs, images); err != nil {
		return nil, err
	}
	for file, data := range images {
		outputs["docs/images/"+file] = data
	}
	return outputs, nil
}
