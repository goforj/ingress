package deploy

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/goforj/ingress/scripts/internal/lab"
)

var plans = map[string]string{
	"smoke":          "smoke:5:800:200:0,mixed:5:800:200:60",
	"ramp":           "warm:5:800:200:0,r1:20:800:200:0,r5:25:4000:1000:0,r10:25:8000:2000:0,r20:25:16000:4000:0,return:15:4000:1000:0",
	"switch":         "warm:5:800:200:0,deploy:210:3900:1000:100",
	"drain":          "warm:5:500:500:0,deploy:175:500:500:0",
	"rollback-drain": "warm:5:500:500:0,deploy:175:500:500:0",
	"pressure":       "warm:5:800:200:0,baseline:20:1000:4000:0,slow:30:1000:4000:1000,pressure:30:1000:4000:3200,recovery:30:1000:4000:0",
	"burst":          "warm:5:800:200:0,r1:20:800:200:0,r5:25:4000:1000:0,r10:25:8000:2000:0,r20:25:16000:4000:0,return:15:4000:1000:0",
	"sqlite":         receiptPlan, "postgres": receiptPlan, "sqlite-drain": receiptPlan, "postgres-drain": receiptPlan,
}
var controls = []string{"traefik", "caddy", "nginx"}

// sample retains both aggregate and per-second driver observations.
type sample struct {
	Phase   string         `json:"phase"`
	Stream  string         `json:"stream"`
	Second  int            `json:"second"`
	Offered int            `json:"offered"`
	Post    int            `json:"post"`
	HTTP2   int            `json:"http2"`
	Retries int            `json:"retries"`
	Counts  map[string]int `json:"counts"`
	Details map[string]int `json:"details,omitempty"`
	US      []float64      `json:"us"`
}

// runInfo stores ordered event JSON because recovery order is part of the evidence.
type runInfo struct {
	Plan     string                   `json:"plan"`
	Start    string                   `json:"start,omitempty"`
	HTTP2    int                      `json:"http2"`
	States   []string                 `json:"states"`
	Events   json.RawMessage          `json:"events"`
	Receipts map[string]receiptRecord `json:"receipts,omitempty"`
}

// database identifies the fixture database for standalone and draining cases.
func database(name string) string {
	for _, db := range []string{"sqlite", "postgres"} {
		if name == db || name == db+"-drain" {
			return db
		}
	}
	return ""
}

// isDrain identifies cases which require uninterrupted old-release streams.
func isDrain(name string) bool {
	return name == "drain" || name == "rollback-drain" || strings.HasSuffix(name, "-drain") && database(name) != ""
}

// eventNames reads object keys in their recorded order.
func eventNames(raw json.RawMessage) ([]string, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	t, e := d.Token()
	if e != nil {
		return nil, e
	}
	if t != json.Delim('{') {
		return nil, fmt.Errorf("events must be an object")
	}
	keys := []string{}
	for d.More() {
		t, e = d.Token()
		if e != nil {
			return nil, e
		}
		keys = append(keys, t.(string))
		var v any
		if e = d.Decode(&v); e != nil {
			return nil, e
		}
	}
	_, e = d.Token()
	return keys, e
}

// readJSON reports file and decoding errors without accepting partial input.
func readJSON(path string, dest any) error {
	b, e := os.ReadFile(path)
	if e != nil {
		return e
	}
	if e = json.Unmarshal(b, dest); e != nil {
		return fmt.Errorf("%s: %w", path, e)
	}
	return nil
}

// readSamples rejects malformed traffic rows before reconciliation.
func readSamples(path string) ([]sample, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	rows := []sample{}
	s := bufio.NewScanner(f)
	s.Buffer(make([]byte, 4096), 16*1024*1024)
	for s.Scan() {
		var fields map[string]json.RawMessage
		if e = json.Unmarshal(s.Bytes(), &fields); e != nil {
			return nil, e
		}
		for _, key := range []string{"phase", "stream", "second", "offered", "post", "http2", "retries", "counts", "us"} {
			if _, ok := fields[key]; !ok {
				return nil, fmt.Errorf("%s: missing sample field %s", path, key)
			}
		}
		var row sample
		if e = json.Unmarshal(s.Bytes(), &row); e != nil {
			return nil, fmt.Errorf("%s: %w", path, e)
		}
		rows = append(rows, row)
	}
	return rows, s.Err()
}

// verifyStream accepts archived gzip fixtures while preserving final SSE blank lines.
func verifyStream(result string) error {
	data, e := os.ReadFile(filepath.Join(result, "stream.txt"))
	if os.IsNotExist(e) {
		f, err := os.Open(filepath.Join(result, "stream.txt.gz"))
		if err != nil {
			return err
		}
		defer f.Close()
		z, err := gzip.NewReader(f)
		if err != nil {
			return err
		}
		defer z.Close()
		data, e = io.ReadAll(z)
	}
	if e != nil {
		return e
	}
	version := 1
	if filepath.Base(result) == "rollback-drain" {
		version = 2
	}
	var expected strings.Builder
	for i := 0; i < 75; i++ {
		fmt.Fprintf(&expected, "data: shop-v%d %d\n\n", version, i)
	}
	if string(data) != expected.String() {
		return fmt.Errorf("truncated or mixed event stream")
	}
	return nil
}

// sumCounts includes zero-valued keys when comparing driver Counter totals.
func sumCounts(counts map[string]int) int {
	sum := 0
	for _, n := range counts {
		sum += n
	}
	return sum
}

// summarize reconciles every scheduled second before reporting a passing trial.
func summarize(result string, allowOOM bool, out io.Writer) (bool, error) {
	var meta runInfo
	if e := readJSON(filepath.Join(result, "run.json"), &meta); e != nil {
		return false, e
	}
	oom := allowOOM && slices.Equal(meta.States, []string{"exited 137 true 0", "exited 0 false 0"})
	if !oom && !slices.Equal(meta.States, []string{"running 0 false 0", "exited 0 false 0"}) {
		return false, fmt.Errorf("proxy or client failed")
	}
	if oom {
		fmt.Fprintf(out, "%s exceeded its memory limit. This trial failed.\n", filepath.Base(filepath.Dir(result)))
	}
	rows, e := readSamples(filepath.Join(result, "samples.jsonl"))
	if e != nil {
		return false, e
	}
	type key struct {
		phase, stream string
		second        int
	}
	byKey := map[key]sample{}
	for _, r := range rows {
		k := key{r.Phase, r.Stream, r.Second}
		if _, ok := byKey[k]; ok {
			return false, fmt.Errorf("duplicate traffic sample")
		}
		byKey[k] = r
	}
	events, e := eventNames(meta.Events)
	if e != nil {
		return false, e
	}
	name := filepath.Base(result)
	passed := !oom
	if isDrain(name) || meta.Plan == plans["drain"] {
		plan := plans["drain"]
		recovery := "rollback"
		if database(name) != "" {
			plan = receiptPlan
			recovery = "redeploy"
		}
		if meta.Plan != plan {
			return false, fmt.Errorf("unexpected drain workload")
		}
		expected := []string{"upgrade", "stream", "deadline", "retry", "upgraded", recovery, "verified"}
		if name == "rollback-drain" {
			expected = []string{"upgrade", "upgraded", "rollback", "stream", "deadline", "resume", "retry", "verified"}
		}
		if !slices.Equal(events, expected) {
			return false, fmt.Errorf("incomplete stream recovery")
		}
		if e = verifyStream(result); e != nil {
			return false, e
		}
	}
	if database(name) != "" || meta.Plan == receiptPlan {
		if meta.Plan != receiptPlan || meta.Receipts == nil {
			return false, fmt.Errorf("missing database verification")
		}
		for _, phase := range []string{"deployed", "recreated"} {
			r, ok := meta.Receipts[phase]
			if ok {
				fmt.Fprintf(out, "%s: %s of %s writes recorded\n", phase, lab.Number(float64(r.Received), 0), lab.Number(float64(r.Expected), 0))
			}
		}
		passed = passed && verified(meta.Receipts)
	}
	cursor := 0
	for _, part := range strings.Split(meta.Plan, ",") {
		fields := strings.Split(part, ":")
		if len(fields) != 5 {
			return false, fmt.Errorf("invalid workload plan %q", part)
		}
		seconds, e := strconv.Atoi(fields[1])
		if e != nil || seconds <= 0 {
			return false, fmt.Errorf("invalid workload duration")
		}
		end := cursor + seconds
		for index, stream := range []string{"shop", "ledger", "slow"} {
			rate, e := strconv.Atoi(fields[index+2])
			if e != nil || rate < 0 {
				return false, fmt.Errorf("invalid workload rate")
			}
			if rate == 0 {
				continue
			}
			phase := fields[0]
			take := func(second int) (sample, error) {
				k := key{phase, stream, second}
				r, ok := byKey[k]
				if !ok {
					return r, fmt.Errorf("missing sample (%s, %s, %d)", phase, stream, second)
				}
				delete(byKey, k)
				return r, nil
			}
			total, e := take(-1)
			if e != nil {
				return false, e
			}
			counts, details := map[string]int{}, map[string]int{}
			offered, post, h2, retries := 0, 0, 0, 0
			v1, v2 := []int{}, []int{}
			for i := cursor; i < end; i++ {
				r, e := take(i)
				if e != nil {
					return false, e
				}
				if r.Offered != rate || sumCounts(r.Counts) != rate {
					return false, fmt.Errorf("wrong request count")
				}
				offered += r.Offered
				post += r.Post
				h2 += r.HTTP2
				retries += r.Retries
				for k, n := range r.Counts {
					counts[k] += n
				}
				for k, n := range r.Details {
					details[k] += n
				}
				if r.Counts["shop-v1"] != 0 {
					v1 = append(v1, i)
				}
				if r.Counts["shop-v2"] != 0 {
					v2 = append(v2, i)
				}
			}
			for _, v := range []struct {
				name             string
				actual, expected int
			}{{"offered", total.Offered, offered}, {"post", total.Post, post}, {"http2", total.HTTP2, h2}, {"retries", total.Retries, retries}} {
				if v.actual != v.expected {
					return false, fmt.Errorf("wrong %s total", v.name)
				}
			}
			if !maps.Equal(counts, total.Counts) {
				return false, fmt.Errorf("wrong outcome totals")
			}
			if !maps.Equal(details, total.Details) {
				return false, fmt.Errorf("wrong transport details")
			}
			if len(details) > 0 && sumCounts(details) != counts["read"]+counts["connection"]+counts["timeout"] {
				return false, fmt.Errorf("unmatched transport failures")
			}
			allowed := map[string]bool{"shop-v1": true}
			if stream == "ledger" {
				allowed = map[string]bool{"ledger-v1": true}
			}
			if phase == "deploy" && stream != "ledger" {
				allowed["shop-v2"] = true
				if len(v1) == 0 || len(v2) == 0 || !(v1[0] < v2[0] && v2[0] < v2[len(v2)-1] && v2[len(v2)-1] < v1[len(v1)-1]) {
					return false, fmt.Errorf("wrong release order")
				}
				for _, i := range v1 {
					if v2[0] < i && i < v2[len(v2)-1] {
						return false, fmt.Errorf("wrong release order")
					}
				}
				if !slices.Contains(events, "verified") {
					return false, fmt.Errorf("incomplete rollback or redeployment")
				}
			}
			failures := map[string]int{}
			for k, n := range counts {
				if !allowed[k] {
					failures[k] = n
				}
			}
			passed = passed && len(failures) == 0
			latency := "n/a"
			if len(total.US) > 0 {
				if len(total.US) < 3 {
					return false, fmt.Errorf("invalid latency sample")
				}
				latency = fmt.Sprintf("%.3f ms", total.US[2]/1000)
			}
			failureText := ""
			if len(failures) > 0 {
				failureText = fmt.Sprint(failures)
			}
			fmt.Fprintf(
				out, "%-10s %-6s %8s scheduled   p99 %12s   %d retries  %s\n", phase, stream,
				lab.Number(float64(total.Offered), 0), latency, total.Retries, failureText,
			)
			if len(details) > 0 {
				fmt.Fprintln(out, "  ", details)
			}
		}
		cursor = end
	}
	if len(byKey) != 0 {
		return false, fmt.Errorf("unexpected samples")
	}
	return passed, nil
}
