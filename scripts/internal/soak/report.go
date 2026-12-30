// Package soak runs bounded ingress traffic and replays complete minute samples.
package soak

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/goforj/ingress/scripts/internal/lab"
	"goforj.dev/command"
)

// interval matches the driver's five-minute route cycle.
const interval = 5

// historical preserves the original five-image archive ordering.
var historical = []string{"native", "pooled", "traefik", "caddy", "nginx"}

// current preserves the unified four-image ordering.
var current = []string{"go", "traefik", "caddy", "nginx"}

// plan retains the environment evidence needed by offline replay.
type plan struct {
	Start    int64             `json:"start"`
	Minutes  int               `json:"minutes"`
	Images   map[string]string `json:"images"`
	ImageIDs map[string]string `json:"image_ids"`
	Arch     string            `json:"arch"`
	Docker   string            `json:"docker"`
}

// counter records successful workload verification separately from client errors.
type counter struct {
	Verified int64   `json:"verified"`
	Errors   int64   `json:"errors"`
	P99      float64 `json:"p99_us"`
	Max      float64 `json:"max_us"`
}

// sample keeps optional socket counters distinct from absent measurements.
type sample struct {
	Engine           string             `json:"engine"`
	Minute           int                `json:"minute"`
	Time             int64              `json:"time"`
	CPU              int64              `json:"cpu_us"`
	Anon             float64            `json:"anon_bytes"`
	Memory           float64            `json:"memory_bytes"`
	Kills            int64              `json:"oom_kills"`
	TCP              *int               `json:"tcp_sockets"`
	UDP              *int               `json:"udp_sockets"`
	Expires          string             `json:"expires"`
	CertificateError bool               `json:"certificate_error"`
	Traffic          map[string]counter `json:"traffic"`
}

// names selects the image layout saved by the original runner.
func names(p plan) []string {
	if _, ok := p.Images["go"]; ok {
		return current
	}
	return historical
}

// isGo identifies proxies with mutable routes and live certificate checks.
func isGo(engine string) bool { return engine == "go" || engine == "native" || engine == "pooled" }

// label retains the published names of historical runtimes.
func label(engine string) string {
	return map[string]string{"go": "GoForj", "native": "GoForj native", "pooled": "GoForj pooled", "traefik": "Traefik", "caddy": "Caddy", "nginx": "NGINX"}[engine]
}

// samples reads original JSONL preferentially and validates gzip trailers otherwise.
func samples(folder string) ([]byte, error) {
	data, e := os.ReadFile(filepath.Join(folder, "samples.jsonl"))
	if !os.IsNotExist(e) {
		return data, e
	}
	f, e := os.Open(filepath.Join(folder, "samples.jsonl.gz"))
	if e != nil {
		return nil, e
	}
	defer f.Close()
	r, e := gzip.NewReader(f)
	if e != nil {
		return nil, e
	}
	defer r.Close()
	return io.ReadAll(r)
}

// load permits incomplete trailing minutes only for explicit progress previews.
func load(folder string, progress bool) (plan, map[string][]sample, error) {
	var p plan
	data, e := os.ReadFile(filepath.Join(folder, "plan.json"))
	if e != nil {
		return p, nil, e
	}
	if e = json.Unmarshal(data, &p); e != nil {
		return p, nil, e
	}
	ns := names(p)
	ids := map[string]bool{}
	valid := p.Minutes >= 1 && p.Minutes <= 1440 && len(p.Images) == len(ns) && len(p.ImageIDs) == len(ns)
	for _, n := range ns {
		id, ok := p.ImageIDs[n]
		_, image := p.Images[n]
		valid = valid && ok && image && !ids[id]
		ids[id] = true
	}
	if !valid {
		return p, nil, fmt.Errorf("Expected distinct proxy images and 1 to 1440 minutes")
	}
	data, e = samples(folder)
	if e != nil {
		return p, nil, e
	}
	if progress {
		data = data[:bytes.LastIndexByte(data, '\n')+1]
	}
	lines := bytes.Split(bytes.TrimSuffix(data, []byte("\n")), []byte("\n"))
	if len(data) == 0 {
		lines = nil
	}
	n := len(ns)
	if progress && len(lines) < (p.Minutes+1)*n {
		lines = lines[:len(lines)/n*n]
	}
	if len(lines) < 2*n || len(lines) > (p.Minutes+1)*n || (!progress && len(lines) != (p.Minutes+1)*n) {
		return p, nil, fmt.Errorf("Expected startup plus %d complete minutes for all proxies", p.Minutes)
	}
	series := map[string][]sample{}
	for i, line := range lines {
		var row sample
		if e = requiredJSON(line, "engine", "minute", "time", "cpu_us", "anon_bytes", "memory_bytes", "oom_kills"); e != nil {
			return p, nil, e
		}
		if e = json.Unmarshal(line, &row); e != nil {
			return p, nil, e
		}
		minute, engine := i/n, ns[i%n]
		offset := row.Time - (p.Start + int64(minute)*60)
		previous := series[engine]
		if row.Engine != engine || row.Minute != minute || offset < 0 || offset >= 60 || (minute > 0 && row.CPU < previous[len(previous)-1].CPU) || (len(row.Traffic) > 0) != (minute > 0) {
			return p, nil, fmt.Errorf("Missing or inconsistent %s sample at minute %d", engine, minute)
		}
		series[engine] = append(previous, row)
	}
	return p, series, nil
}

// schedule matches steady traffic, bursts and backend handover observations.
func schedule(engine string, minute int) map[string]int64 {
	m := map[string]int64{"api": 2400, "fresh": 30, "events": 30}
	if engine == "traefik" {
		m["redirect301"] = 300
	} else {
		m["redirect"] = 300
	}
	if engine != "caddy" {
		m["tcp"] = 300
		m["udp"] = 300
	}
	cycle, offset := (minute-1)/interval, (minute-1)%interval
	if offset == 0 {
		m["burst"] = 3200
	}
	if isGo(engine) {
		old, next := "h2_blue", "h2_green"
		if cycle%2 != 0 {
			old, next = next, old
		}
		if offset == 0 {
			m[old] = 25
			m[next] = 35
		} else {
			m[next] = 60
		}
	}
	return m
}

// memoryWindow avoids overlapping summary windows for short runs.
func memoryWindow(minutes int) int { return min(60, max(1, minutes/2)) }

// memoryValues uses identical medians for the report and compact chart.
func memoryValues(v []float64, w int) [3]string {
	return [3]string{fmt.Sprintf("%.2f", lab.Median(v[:w])), fmt.Sprintf("%.2f", lab.Median(v[len(v)-w:])), fmt.Sprintf("%.2f", slices.Max(v))}
}

// metric preserves deterministic row order without relying on map iteration.
type metric struct{ name, value string }

// summarize rejects incomplete schedules, invalid counters and certificate failures.
func summarize(engine string, rows []sample) ([]metric, []string, bool, error) {
	var errors, checks, switches, renewals, verified, scheduled, kills int64
	var previous int64
	problems := []int{}
	for _, row := range rows {
		kills = max(kills, row.Kills)
		if isGo(engine) {
			if row.CertificateError || row.Expires == "" {
				checks++
			} else {
				expiry, e := time.Parse(time.RFC3339, row.Expires)
				if e != nil {
					return nil, nil, false, e
				}
				expires := expiry.Unix()
				if expires <= row.Time || expires < previous {
					checks++
				}
				if previous != 0 && expires > previous {
					renewals++
				}
				previous = expires
			}
		}
		if row.Minute == 0 {
			continue
		}
		observed := map[string]bool{}
		for mode, entry := range row.Traffic {
			if entry.Verified < 0 || entry.Errors < 0 || entry.P99 < 0 || entry.P99 > entry.Max {
				return nil, nil, false, fmt.Errorf("Invalid %s %s counters at minute %d", engine, mode, row.Minute)
			}
			errors += entry.Errors
			verified += entry.Verified
			if entry.Verified != 0 {
				observed[mode] = true
			}
		}
		target := schedule(engine, row.Minute)
		same := len(target) == len(observed)
		for k, v := range target {
			scheduled += v
			same = same && observed[k]
		}
		if !same {
			problems = append(problems, row.Minute)
		}
		if (row.Minute-1)%interval == 0 && observed["h2_blue"] && observed["h2_green"] {
			switches++
		}
	}
	ss := rows[1:]
	minutes := len(ss)
	w := memoryWindow(minutes)
	anon, memory, p99 := []float64{}, []float64{}, []float64{}
	tcp, udp := -1, -1
	for _, r := range ss {
		anon = append(anon, r.Anon/1048576)
		memory = append(memory, r.Memory/1048576)
		if c := r.Traffic["api"]; c.Verified != 0 {
			p99 = append(p99, c.P99/1000)
		}
		if r.TCP != nil {
			tcp = max(tcp, *r.TCP)
		}
		if r.UDP != nil {
			udp = max(udp, *r.UDP)
		}
	}
	mv := memoryValues(anon, w)
	goValue := func(v int64) string {
		if isGo(engine) {
			return lab.Number(float64(v), 0)
		}
		return "N/A"
	}
	socket := func(v int) string {
		if v < 0 {
			return "N/A"
		}
		return fmt.Sprint(v)
	}
	latency := func(worst bool) string {
		if len(p99) == 0 {
			return "N/A"
		}
		v := lab.Median(p99)
		if worst {
			v = slices.Max(p99)
		}
		return fmt.Sprintf("%.2f", v)
	}
	first, last := rows[0], rows[len(rows)-1]
	if last.Time <= first.Time {
		return nil, nil, false, fmt.Errorf("invalid sample duration")
	}
	cpu := float64(last.CPU-first.CPU) / float64(last.Time-first.Time) / 10000
	m := []metric{
		{"Verified exchanges", lab.Number(float64(verified), 0)},
		{"Verified share of schedule (%)", fmt.Sprintf("%.3f", 100*float64(verified)/float64(scheduled))},
		{"Traffic errors", lab.Number(float64(errors), 0)},
		{"Minutes with unexpected traffic", lab.Number(float64(len(problems)), 0)},
		{"Failed certificate checks", goValue(checks)},
		{"Switches with both backends observed", goValue(switches)},
		{"Certificate expiry advances", goValue(renewals)},
		{"Out-of-memory kills", fmt.Sprint(kills)},
		{"API p99, median minute (ms)", latency(false)},
		{"API p99, worst minute (ms)", latency(true)},
		{"CPU use (% of one core)", fmt.Sprintf("%.2f", cpu)},
		{fmt.Sprintf("Anonymous memory, first %d min (MiB)", w), mv[0]},
		{fmt.Sprintf("Anonymous memory, last %d min (MiB)", w), mv[1]},
		{"Highest anonymous memory sample (MiB)", mv[2]},
		{"Highest total memory sample (MiB)", fmt.Sprintf("%.2f", slices.Max(memory))},
		{"Most open TCP connections", socket(tcp)},
		{"Most UDP sockets", socket(udp)},
	}
	notes := []string{}
	if len(problems) > 0 {
		notes = append(notes, fmt.Sprintf("%s first missed a workload or served the wrong backend in minute %d.", engine, problems[0]))
	}
	if isGo(engine) && minutes >= 15 && renewals == 0 {
		notes = append(notes, engine+" never served a renewed certificate.")
	}
	return m, notes, errors == 0 && checks == 0 && len(notes) == 0 && kills == 0, nil
}

// trafficErrors reports error windows without reproducing raw socket addresses.
func trafficErrors(ns []string, series map[string][]sample) []string {
	lines := []string{}
	for _, engine := range ns {
		type failure struct {
			total       int64
			first, last int
		}
		failures := map[string]failure{}
		for _, r := range series[engine][1:] {
			for mode, c := range r.Traffic {
				if c.Errors == 0 {
					continue
				}
				f := failures[mode]
				if f.total == 0 {
					f.first = r.Minute
				}
				f.last = r.Minute
				f.total += c.Errors
				failures[mode] = f
			}
		}
		keys := []string{}
		for k := range failures {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			f := failures[k]
			lines = append(lines, fmt.Sprintf("| %s | `%s` | %s | %d | %d |", label(engine), k, lab.Number(float64(f.total), 0), f.first, f.last))
		}
	}
	if len(lines) == 0 {
		return nil
	}
	return []string{
		"## Traffic errors",
		"The load client recorded these errors. Check `first_error` in the minute samples before attributing a failure to a proxy.",
		"| Target | Workload | Errors | First minute | Last minute |\n|---|---|---:|---:|---:|\n" + strings.Join(lines, "\n"),
	}
}

// report preserves the saved report wording and table layout.
func report(p plan, series map[string][]sample) (string, bool, error) {
	ns := names(p)
	minutes := len(series[ns[0]]) - 1
	live := minutes != p.Minutes
	cols := [][]metric{}
	notes := []string{}
	passed := true
	labels := []string{}
	for _, engine := range ns {
		m, n, ok, e := summarize(engine, series[engine])
		if e != nil {
			return "", false, e
		}
		cols = append(cols, m)
		notes = append(notes, n...)
		passed = passed && ok
		labels = append(labels, label(engine))
	}
	table := []string{"| Metric | " + strings.Join(labels, " | ") + " |", "|---|" + strings.Repeat("---:|", len(ns))}
	for i, m := range cols[0] {
		values := []string{}
		for _, col := range cols {
			values = append(values, col[i].value)
		}
		table = append(table, "| "+m.name+" | "+strings.Join(values, " | ")+" |")
	}
	state := "Completed with all checks passing"
	if live {
		state = "In progress"
	}
	if !passed {
		state = "Issues detected"
	}
	duration := "1 minute"
	if p.Minutes != 1 {
		duration = lab.Number(float64(minutes), 0) + " of " + lab.Number(float64(p.Minutes), 0) + " minutes"
	}
	count, liveProxy, switchTarget := "five", "the Go images", "both Go images"
	if _, ok := p.Images["go"]; ok {
		count, liveProxy, switchTarget = "four", "GoForj", "GoForj"
	}
	text := []string{
		"# Ingress soak test",
		fmt.Sprintf(
			"**%s.** %s from %s UTC on Linux %s, Docker %s.", state, duration,
			time.Unix(p.Start, 0).UTC().Format("2006-01-02 15:04"), p.Arch, p.Docker,
		),
		fmt.Sprintf(
			"These clients sent traffic at fixed rates. All %s proxies ran concurrently, each with one CPU and 256 MiB. Stock Caddy skipped the raw TCP and UDP checks. Only %s exercised HTTP/2 route switches and short-lived ACME certificates. Totals reflect those differences.",
			count, liveProxy,
		),
		strings.Join(table, "\n"),
	}
	text = append(text, notes...)
	text = append(
		text,
		fmt.Sprintf(
			"Each five-minute cycle included a ten-second burst and an upstream switch on %s. A switch window must include both backend names. Each later minute must show only the selected name. A certificate renewal counts when the live certificate has a later expiry.",
			switchTarget,
		),
		"Memory and socket figures are minute samples. The opening and closing memory figures are medians. CPU includes management requests. API latency is the p99 of successful requests in each minute. The driver skips missed ticks when a reply runs late.",
	)
	text = append(text, trafficErrors(ns, series)...)
	return strings.Join(text, "\n\n") + "\n", passed && !live, nil
}

// Artifacts recreates the Markdown report and both memory views from complete samples.
func Artifacts(folder string) (map[string]string, bool, error) {
	p, series, e := load(folder, false)
	if e != nil {
		return nil, false, e
	}
	text, passed, e := report(p, series)
	if e != nil {
		return nil, false, e
	}
	memory := []memorySeries{}
	for _, engine := range names(p) {
		values := []float64{}
		for _, r := range series[engine][1:] {
			values = append(values, r.Anon/1048576)
		}
		memory = append(memory, memorySeries{label(engine), values})
	}
	raw := "samples.jsonl.gz"
	if _, e = os.Stat(filepath.Join(folder, "samples.jsonl")); e == nil {
		raw = "samples.jsonl"
	}
	count := "five"
	if _, ok := series["go"]; ok {
		count = "four"
	}
	text += "\n## Memory over time\n\n<picture>\n  <source media=\"(max-width: 600px)\" srcset=\"memory-compact.svg\">\n  <img src=\"memory.svg\" alt=\"Anonymous memory in MiB for all " + count + " proxies, sampled once per minute.\">\n</picture>\n\n[Full timeline](memory.svg) · [Images and driver](plan.json) · [Minute samples](" + raw + ")\n"
	return map[string]string{"report.md": text, "memory.svg": memoryChart(memory), "memory-compact.svg": memoryTable(memory, memoryWindow(p.Minutes))}, passed, nil
}

// save writes all derived artifacts only after replay succeeds.
func save(folder string) (string, bool, error) {
	files, passed, e := Artifacts(folder)
	if e != nil {
		return "", false, e
	}
	for name, data := range files {
		if e = os.WriteFile(filepath.Join(folder, name), []byte(data), 0644); e != nil {
			return "", false, e
		}
	}
	return files["report.md"], passed, nil
}

// record removes a partially written archive if validation or writing fails.
func record(folder, root, name string, failed bool) (text string, err error) {
	dest, e := lab.RecordPath(root, name)
	if e != nil {
		return "", e
	}
	if e = os.MkdirAll(filepath.Dir(dest), 0755); e != nil {
		return "", e
	}
	if e = os.Mkdir(dest, 0755); e != nil {
		return "", e
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(dest)
		}
	}()
	data, e := os.ReadFile(filepath.Join(folder, "plan.json"))
	if e != nil {
		return "", e
	}
	if e = os.WriteFile(filepath.Join(dest, "plan.json"), data, 0644); e != nil {
		return "", e
	}
	data, e = samples(folder)
	if e != nil {
		return "", e
	}
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	if _, e = z.Write(data); e != nil {
		return "", e
	}
	if e = z.Close(); e != nil {
		return "", e
	}
	if e = os.WriteFile(filepath.Join(dest, "samples.jsonl.gz"), b.Bytes(), 0644); e != nil {
		return "", e
	}
	text, passed, e := save(dest)
	if e != nil {
		return "", e
	}
	if !passed && !failed {
		return "", fmt.Errorf("Cannot record a failed soak")
	}
	if passed && failed {
		return "", fmt.Errorf("Use --record for a passing soak")
	}
	return text, nil
}

// ReportCommand replays an existing run or archives a complete result.
type ReportCommand struct {
	Folder     string
	Progress   bool
	Record     string
	SaveFailed string
}

// Define retains the original replay and recording modes.
func (c *ReportCommand) Define(cmd *command.Command) {
	cmd.Name("soak-report").Summary("Replay a paced ingress soak from saved minute samples")
	cmd.Example("Read a saved soak", "./bench/run soak-report bench/soaks/unified-15m")
	cmd.Example("Check a running soak", "./bench/run soak-report DIR --progress")
	cmd.Arg(&c.Folder).Required().Validate(lab.NonEmpty).Help("Directory with plan.json and minute samples")
	cmd.Flag(&c.Progress).Help("Show completed minutes from an ongoing run")
	cmd.Flag(&c.Record).Placeholder("name").Help("Save a passing run under bench/soaks/NAME")
	cmd.Flag(&c.SaveFailed).Placeholder("name").Help("Save a complete failed run under bench/observations/NAME and exit 1")
}

// Run validates mutually exclusive modes before replaying or archiving inputs.
func (c *ReportCommand) Run(cmd *command.Command) error {
	recordRequested := cmd.Provided(&c.Record) || c.Record != ""
	failedRequested := cmd.Provided(&c.SaveFailed) || c.SaveFailed != ""
	if recordRequested && c.Record == "" {
		return lab.Usagef("--record requires a nonempty name")
	}
	if failedRequested && c.SaveFailed == "" {
		return lab.Usagef("--save-failed requires a nonempty name")
	}
	modes := 0
	for _, v := range []bool{cmd.Provided(&c.Progress) || c.Progress, recordRequested, failedRequested} {
		if v {
			modes++
		}
	}
	if modes > 1 {
		return lab.Usagef("--progress, --record and --save-failed are mutually exclusive")
	}
	var text string
	var passed bool
	var e error
	if c.Record != "" {
		text, e = record(c.Folder, filepath.Join(lab.Bench(), "soaks"), c.Record, false)
		passed = true
	} else if c.SaveFailed != "" {
		text, e = record(c.Folder, filepath.Join(lab.Bench(), "observations"), c.SaveFailed, true)
	} else {
		var p plan
		var s map[string][]sample
		p, s, e = load(c.Folder, c.Progress)
		if e == nil {
			text, passed, e = report(p, s)
		}
	}
	if e != nil {
		return lab.Usagef("%s", e)
	}
	if _, e = io.WriteString(cmd.Stdout(), text); e != nil {
		return e
	}
	if !passed {
		return lab.ErrFailed
	}
	return nil
}

// requiredJSON rejects omitted and null counters instead of treating them as zero.
func requiredJSON(data []byte, keys ...string) error {
	var fields map[string]json.RawMessage
	if e := json.Unmarshal(data, &fields); e != nil {
		return e
	}
	for _, key := range keys {
		value, ok := fields[key]
		if !ok || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("missing %s", key)
		}
	}
	return nil
}

// UnmarshalJSON preserves the original reader's required workload counter fields.
func (c *counter) UnmarshalJSON(data []byte) error {
	if e := requiredJSON(data, "verified", "errors", "p99_us", "max_us"); e != nil {
		return e
	}
	type plain counter
	var value plain
	if e := json.Unmarshal(data, &value); e != nil {
		return e
	}
	*c = counter(value)
	return nil
}
