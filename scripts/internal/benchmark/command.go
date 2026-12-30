// Package benchmark runs and replays the fixed four-proxy benchmark laboratory.
package benchmark

import (
	"fmt"
	"path/filepath"
	"slices"

	"github.com/goforj/ingress/scripts/internal/lab"
	"github.com/goforj/ingress/scripts/internal/report"
	"goforj.dev/command"
)

// defaults excludes the two opt-in capacity workloads.
var defaults = []string{"tls", "http", "api", "upload", "download", "events", "churn", "tcp", "udp", "hold"}

// cases preserves the established default concurrency for each workload.
var cases = map[string]int{
	"tls": 512, "http": 64, "api": 128, "upload": 16, "download": 16, "events": 32, "churn": 16,
	"tcp": 1000, "udp": 256, "hold": 10000, "tls2k": 2000, "hold50k": 50000,
}

// scalable lists workloads whose concurrency may be overridden.
var scalable = []string{"http", "tls", "api", "tcp", "udp"}

// Command holds the stable benchmark launcher flags.
type Command struct {
	Host    string
	Cases   []string
	Clients *int
	Seconds *int
	Repeat  *int
	Report  string
	Compare string
	Record  *string
	Profile bool
	Heap    bool
}

// Define binds the benchmark flags without starting containers during replay.
func (c *Command) Define(cmd *command.Command) {
	cmd.Name("benchmark").Summary("Compare GoForj, Traefik, Caddy and NGINX or replay a saved report")
	cmd.Example("Run on a Linux Docker host", "./bench/run --host docker@lab --cases tls api --seconds 5 --repeat 2")
	cmd.Example("Replay a saved run", "./bench/run --report bench/records/unified")
	cmd.Flag(&c.Host).Placeholder("user@host").Validate(lab.NonEmpty).Help("Run on a Linux Docker host over SSH")
	cmd.Flag(&c.Cases).Placeholder("case...").Help("Default workloads are tls, http, api, upload, download, events, churn, tcp, udp and hold. Add tls2k or hold50k for capacity tests")
	cmd.Flag(&c.Clients).Placeholder("n").Help("Set 1 to 2048 clients for one http, tls, api, tcp or udp case")
	cmd.Flag(&c.Seconds).Placeholder("n").Help("Seconds per proxy and case (default 10)")
	cmd.Flag(&c.Repeat).Placeholder("n").Help("Trials, alternating proxy order (default 2)")
	cmd.Flag(&c.Report).Placeholder("dir").Validate(lab.NonEmpty).Help("Read a saved run without starting containers")
	cmd.Flag(&c.Compare).Placeholder("dir").Validate(lab.NonEmpty).Help("Compare with a saved run")
	cmd.Flag(&c.Record).Placeholder("name").Help("Save a passing run under bench/records/NAME for Git")
	cmd.Flag(&c.Profile).Help("Collect Go proxy CPU profiles and runtime counters")
	cmd.Flag(&c.Heap).Help("Sample live Go heap and stack usage. Implies --profile")
}

// Run validates settings before building or invoking the worker.
func (c *Command) Run(cmd *command.Command) error {
	c.Profile = c.Profile || c.Heap
	if c.Report != "" && (c.Profile || c.Host != "" || len(c.Cases) > 0 || c.Clients != nil || c.Seconds != nil || c.Repeat != nil) {
		return lab.Usagef("--report reads saved settings. Omit --profile, --heap, --host, --cases, --clients, --seconds and --repeat.")
	}
	seen := map[string]bool{}
	for _, name := range c.Cases {
		if seen[name] {
			return lab.Usagef("Use --repeat to repeat workloads")
		}
		seen[name] = true
		if _, ok := cases[name]; !ok {
			return lab.Usagef("Unknown workload %s", name)
		}
	}
	if c.Record != nil {
		if _, err := lab.RecordPath(filepath.Join(lab.Bench(), "records"), *c.Record); err != nil {
			return err
		}
	}
	var baseline *report.Plan
	if c.Compare != "" && c.Report == "" {
		previous, err := report.Load(c.Compare)
		if err != nil {
			return err
		}
		baseline = &previous.Plan
		c.Heap = c.Heap || baseline.Heap
		c.Profile = c.Profile || baseline.Profile
		for _, sample := range previous.Samples {
			if !report.Passed(sample) {
				return lab.Usagef("Baseline contains failed samples")
			}
		}
		if len(c.Cases) == 0 {
			c.Cases = slices.Clone(baseline.Order)
		}
		for _, name := range c.Cases {
			if _, ok := cases[name]; !ok {
				return lab.Usagef("Baseline contains unknown workloads")
			}
		}
		if c.Seconds == nil {
			v := baseline.Seconds
			c.Seconds = &v
		}
		if c.Repeat == nil {
			v := baseline.Repeat
			c.Repeat = &v
		}
	}
	if c.Seconds == nil {
		v := 10
		c.Seconds = &v
	}
	if c.Repeat == nil {
		v := 2
		c.Repeat = &v
	}
	if *c.Seconds < 1 || *c.Seconds > 300 || *c.Repeat < 1 || *c.Repeat > 10 {
		return lab.Usagef("Use 1 to 300 seconds and 1 to 10 trials")
	}
	selected, order, err := workloadClients(c.Cases, c.Clients, baseline)
	if err != nil {
		return lab.Usagef("%s", err)
	}
	dest := c.Report
	if dest == "" {
		dest, err = c.execute(cmd.Context(), selected, order, baseline, cmd.Stdout(), cmd.Stderr())
		if err != nil {
			return err
		}
	}
	ok, err := report.Render(dest, "", cmd.Stdout())
	if err != nil {
		return err
	}
	name := "report.md"
	if c.Compare != "" {
		ok, err = report.Render(dest, c.Compare, nil)
		if err != nil {
			return err
		}
		name = "comparison.md"
	}
	fmt.Fprintln(cmd.Stdout(), "Report", filepath.Join(dest, name))
	if ok && c.Record != nil {
		record, err := report.Record(dest, filepath.Join(lab.Bench(), "records"), *c.Record, c.Compare)
		if err != nil {
			return err
		}
		fmt.Fprintln(cmd.Stdout(), "Recorded", record)
	}
	if !ok {
		return lab.ErrFailed
	}
	return nil
}

// workloadClients inherits a single scalable baseline without changing default workloads.
func workloadClients(names []string, clients *int, baseline *report.Plan) (map[string]int, []string, error) {
	if clients == nil && baseline != nil && len(baseline.Cases) == 1 && len(names) == 1 && slices.Contains(scalable, names[0]) {
		if value, ok := baseline.Cases[names[0]]; ok {
			clients = &value
		}
	}
	if clients != nil {
		if len(names) != 1 || !slices.Contains(scalable, names[0]) {
			return nil, nil, fmt.Errorf("Use --clients with one case (http, tls, api, tcp, udp)")
		}
		if *clients < 1 || *clients > 2048 {
			return nil, nil, fmt.Errorf("Use 1 to 2048 clients")
		}
		return map[string]int{names[0]: *clients}, slices.Clone(names), nil
	}
	if len(names) == 0 {
		names = defaults
	}
	selected := map[string]int{}
	for _, name := range names {
		n, ok := cases[name]
		if !ok {
			return nil, nil, fmt.Errorf("Unknown workload %s", name)
		}
		selected[name] = n
	}
	return selected, slices.Clone(names), nil
}
