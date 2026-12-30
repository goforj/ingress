package deploy

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/goforj/ingress/scripts/internal/lab"
)

// fixtureEvidence creates synthetic traffic with internally consistent aggregate counters.
func fixtureEvidence(t *testing.T, root string, meta runInfo, sequence []string, edit func([]sample)) {
	t.Helper()
	rows := []sample{}
	counts := map[string]int{}
	phase := strings.Split(meta.Plan, ":")[0]
	for i, version := range sequence {
		counts[version]++
		rows = append(rows, sample{Phase: phase, Stream: "shop", Second: i, Offered: 1, Counts: map[string]int{version: 1}, US: []float64{100, 100, 100, 100, 100}})
	}
	rows = append(rows, sample{Phase: phase, Stream: "shop", Second: -1, Offered: len(sequence), Counts: counts, US: []float64{100, 100, 100, 100, 100}})
	if edit != nil {
		edit(rows)
	}
	if e := writeJSON(filepath.Join(root, "run.json"), meta); e != nil {
		t.Fatal(e)
	}
	var b strings.Builder
	for _, row := range rows {
		text, e := json.Marshal(row)
		if e != nil {
			t.Fatal(e)
		}
		b.Write(text)
		b.WriteByte('\n')
	}
	if e := write(filepath.Join(root, "samples.jsonl"), b.String()); e != nil {
		t.Fatal(e)
	}
}

// standardMeta supplies successful process states without relaxing workload checks.
func standardMeta() runInfo {
	return runInfo{Plan: "deploy:4:1:0:0", States: []string{"running 0 false 0", "exited 0 false 0"}, Events: json.RawMessage(`{"verified":"fixture"}`)}
}

// TestSummarizeFailures prevents totals, drops, misroutes, or OOM from passing silently.
func TestSummarizeFailures(t *testing.T) {
	good := []string{"shop-v1", "shop-v2", "shop-v2", "shop-v1"}
	tests := []struct {
		name     string
		sequence []string
		edit     func([]sample)
		meta     func(*runInfo)
		allow    bool
		want     string
		pass     bool
	}{
		{name: "switch", sequence: good, pass: true},
		{name: "one release", sequence: []string{"shop-v1", "shop-v1", "shop-v1", "shop-v1"}, want: "release order"},
		{name: "no rollback", sequence: []string{"shop-v1", "shop-v2", "shop-v2", "shop-v2"}, want: "release order"},
		{name: "no verified", sequence: good, meta: func(m *runInfo) { m.Events = json.RawMessage(`{}`) }, want: "incomplete rollback"},
		{name: "wrong retries", sequence: good, edit: func(r []sample) { r[4].Retries = 1 }, want: "wrong retries total"},
		{name: "wrong post", sequence: good, edit: func(r []sample) { r[4].Post = 1 }, want: "wrong post total"},
		{name: "wrong h2", sequence: good, edit: func(r []sample) { r[4].HTTP2 = 1 }, want: "wrong http2 total"},
		{name: "wrong offered", sequence: good, edit: func(r []sample) { r[4].Offered = 1 }, want: "wrong offered total"},
		{name: "wrong outcome", sequence: good, edit: func(r []sample) { r[4].Counts = map[string]int{"shop-v1": 4} }, want: "wrong outcome"},
		{
			name: "different zero-valued outcomes", sequence: good, want: "wrong outcome",
			edit: func(r []sample) {
				r[0].Counts["skipped"] = 0
				r[4].Counts["timeout"] = 0
			},
		},
		{name: "wrong scheduled", sequence: good, edit: func(r []sample) { r[0].Offered = 2 }, want: "wrong request count"},
		{name: "restart", sequence: good, meta: func(m *runInfo) { m.States[0] = "running 0 false 1" }, want: "proxy or client failed"},
		{name: "oom forbidden", sequence: good, meta: func(m *runInfo) { m.States[0] = "exited 137 true 0" }, want: "proxy or client failed"},
		{name: "oom failed", sequence: good, meta: func(m *runInfo) { m.States[0] = "exited 137 true 0" }, allow: true},
		{
			name:     "oom client failed",
			sequence: good,
			meta:     func(m *runInfo) { m.States = []string{"exited 137 true 0", "exited 1 false 0"} },
			allow:    true,
			want:     "proxy or client failed",
		},
		{name: "missing", sequence: good, edit: func(r []sample) { r[0].Second = 9 }, want: "missing sample"},
		{name: "duplicate", sequence: good, edit: func(r []sample) { r[0].Second = 1 }, want: "duplicate traffic sample"},
		{name: "details mismatch", sequence: good, edit: func(r []sample) { r[0].Details = map[string]int{"EOF": 1} }, want: "wrong transport details"},
		{
			name:     "unmatched details",
			sequence: good,
			edit:     func(r []sample) { r[0].Details = map[string]int{"EOF": 1}; r[4].Details = map[string]int{"EOF": 1} },
			want:     "unmatched transport failures",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			meta := standardMeta()
			if tt.meta != nil {
				tt.meta(&meta)
			}
			fixtureEvidence(t, root, meta, tt.sequence, tt.edit)
			pass, e := summarize(root, tt.allow, io.Discard)
			if tt.want != "" {
				if e == nil || !strings.Contains(e.Error(), tt.want) {
					t.Fatalf("got %v, want %s", e, tt.want)
				}
				return
			}
			if e != nil || pass != tt.pass {
				t.Fatalf("got %v %v, want pass=%v", pass, e, tt.pass)
			}
		})
	}
	for _, failure := range []string{"skipped", "ledger-v1", "shop-v2", "http_502", "connection", "timeout"} {
		t.Run(failure, func(t *testing.T) {
			root := t.TempDir()
			meta := standardMeta()
			meta.Plan = "normal:4:1:0:0"
			fixtureEvidence(t, root, meta, []string{"shop-v1", "shop-v1", "shop-v1", failure}, nil)
			pass, e := summarize(root, false, io.Discard)
			if e != nil || pass {
				t.Fatalf("got %v %v", pass, e)
			}
		})
	}
}

// TestReceiptAudit detects dropped, unexpected, duplicate, and unverified persisted requests.
func TestReceiptAudit(t *testing.T) {
	ids := []string{}
	for id := range expectedIDs() {
		ids = append(ids, id)
	}
	if len(ids) != 1800 || !expectedIDs()["0-179-46"] {
		t.Fatal("wrong receipt schedule")
	}
	good := reconcile(ids)
	if !verified(map[string]receiptRecord{"deployed": good, "recreated": good}) {
		t.Fatal("valid audit rejected")
	}
	bad := reconcile(append(append([]string{}, ids[1:]...), ids[1], "other"))
	if bad.Duplicates != 1 || !reflect.DeepEqual(bad.Missing, []string{ids[0]}) || !reflect.DeepEqual(bad.Unexpected, []string{"other"}) {
		t.Fatalf("damaged audit: %+v", bad)
	}
	for _, phase := range []string{"deployed", "recreated"} {
		records := map[string]receiptRecord{"deployed": good, "recreated": good}
		records[phase] = bad
		if verified(records) {
			t.Fatal("damaged audit passed")
		}
		delete(records, phase)
		if verified(records) {
			t.Fatal("missing audit passed")
		}
	}
}

// TestStreamRecovery checks raw and compressed event content and ordered recovery marks.
func TestStreamRecovery(t *testing.T) {
	for _, name := range []string{"drain", "rollback-drain", "sqlite-drain", "postgres-drain"} {
		t.Run(name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), name)
			if e := os.Mkdir(root, 0700); e != nil {
				t.Fatal(e)
			}
			version := 1
			if name == "rollback-drain" {
				version = 2
			}
			var b strings.Builder
			for i := 0; i < 75; i++ {
				fmt.Fprintf(&b, "data: shop-v%d %d\n\n", version, i)
			}
			if e := write(filepath.Join(root, "stream.txt"), b.String()); e != nil {
				t.Fatal(e)
			}
			if e := verifyStream(root); e != nil {
				t.Fatal(e)
			}
			for _, bad := range []string{b.String()[:len(b.String())-1], b.String() + b.String(), strings.ReplaceAll(b.String(), "42", "99")} {
				if e := write(filepath.Join(root, "stream.txt"), bad); e != nil {
					t.Fatal(e)
				}
				if e := verifyStream(root); e == nil {
					t.Fatal("corrupt stream accepted")
				}
			}
		})
	}
}

// TestAllRecordedEvidence replays every deployment run including failed control observations.
func TestAllRecordedEvidence(t *testing.T) {
	count := 0
	for _, root := range []string{filepath.Join(lab.Bench(), "deploy/records"), filepath.Join(lab.Bench(), "observations")} {
		e := filepath.WalkDir(root, func(path string, d os.DirEntry, e error) error {
			if e != nil {
				return e
			}
			if d.IsDir() || d.Name() != "run.json" {
				return nil
			}
			var raw map[string]json.RawMessage
			if e = readJSON(path, &raw); e != nil {
				return e
			}
			if raw["plan"] == nil || raw["states"] == nil {
				return nil
			}
			count++
			t.Run(strings.TrimPrefix(filepath.Dir(path), lab.Bench()+"/"), func(t *testing.T) {
				directory := filepath.Dir(path)
				allow := slices.Contains(controls, filepath.Base(filepath.Dir(directory)))
				if _, e := summarize(directory, allow, io.Discard); e != nil {
					t.Fatal(e)
				}
				var meta runInfo
				if e := readJSON(path, &meta); e != nil {
					t.Fatal(e)
				}
				name := filepath.Base(directory)
				if meta.Plan == plans[name] && meta.HTTP2 == 25 {
					rows, _, e := readCase(filepath.Dir(directory), name)
					if e != nil {
						t.Fatal(e)
					}
					if len(rows) == 0 {
						t.Fatal("missing totals")
					}
				}
			})
			return nil
		})
		if e != nil {
			t.Fatal(e)
		}
	}
	if count < 10 {
		t.Fatalf("only %d saved deployment runs discovered", count)
	}
}

// TestResourceSamples checks terminal prefixes, irrelevant IDs, and unsupported readings.
func TestResourceSamples(t *testing.T) {
	path := filepath.Join(t.TempDir(), "resources.json")
	raw := `\u001b[H{"ID":"edge","CPUPerc":"32%","MemUsage":"12MiB / 256MiB"}
{"ID":"other","CPUPerc":"30%","MemUsage":"10MiB / 256MiB"}
{"ID":"client","CPUPerc":"10%","MemUsage":"16MiB / 512MiB"}
{"ID":"edge","CPUPerc":"--","MemUsage":"-- / --"}`
	if e := saveSamples(raw, "edge", "client", path); e != nil {
		t.Fatal(e)
	}
	var got map[string][][2]string
	if e := readJSON(path, &got); e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(got, map[string][][2]string{"proxy": {{"32%", "12MiB"}}, "client": {{"10%", "16MiB"}}}) {
		t.Fatal(got)
	}
	if e := saveSamples("", "edge", "client", path); e == nil {
		t.Fatal("empty resource observations accepted")
	}
}

// databaseEvidence builds a full database workload with independently accumulated totals.
func databaseEvidence(t *testing.T, root string, meta runInfo) {
	t.Helper()
	if e := writeJSON(filepath.Join(root, "run.json"), meta); e != nil {
		t.Fatal(e)
	}
	var b strings.Builder
	cursor := 0
	for _, stage := range []struct {
		phase   string
		seconds int
	}{{"warm", 5}, {"deploy", 175}} {
		for _, stream := range []string{"shop", "ledger"} {
			counts := map[string]int{}
			total := sample{Phase: stage.phase, Stream: stream, Second: -1, Counts: counts, US: []float64{1, 2, 3}}
			for second := cursor; second < cursor+stage.seconds; second++ {
				version := "shop-v1"
				if stream == "ledger" {
					version = "ledger-v1"
				} else if second >= 10 && second < 100 {
					version = "shop-v2"
				}
				row := sample{Phase: stage.phase, Stream: stream, Second: second, Offered: 50, Counts: map[string]int{version: 50}, US: []float64{1, 2, 3}}
				counts[version] += 50
				total.Offered += 50
				text, e := json.Marshal(row)
				if e != nil {
					t.Fatal(e)
				}
				b.Write(text)
				b.WriteByte('\n')
			}
			text, e := json.Marshal(total)
			if e != nil {
				t.Fatal(e)
			}
			b.Write(text)
			b.WriteByte('\n')
		}
		cursor += stage.seconds
	}
	if e := write(filepath.Join(root, "samples.jsonl"), b.String()); e != nil {
		t.Fatal(e)
	}
}

// TestDatabaseDrainRecovery requires ordered safe retry events and both persistence audits.
func TestDatabaseDrainRecovery(t *testing.T) {
	for _, name := range []string{"sqlite-drain", "postgres-drain"} {
		t.Run(name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), name)
			if e := os.Mkdir(root, 0700); e != nil {
				t.Fatal(e)
			}
			var stream strings.Builder
			for i := 0; i < 75; i++ {
				fmt.Fprintf(&stream, "data: shop-v1 %d\n\n", i)
			}
			if e := write(filepath.Join(root, "stream.txt"), stream.String()); e != nil {
				t.Fatal(e)
			}
			ids := []string{}
			for id := range expectedIDs() {
				ids = append(ids, id)
			}
			audit := reconcile(ids)
			meta := standardMeta()
			meta.Plan = receiptPlan
			meta.Events = json.RawMessage(`{"upgrade":"x","stream":"x","deadline":"x","retry":"x","upgraded":"x","redeploy":"x","verified":"x"}`)
			meta.Receipts = map[string]receiptRecord{"deployed": audit, "recreated": audit}
			databaseEvidence(t, root, meta)
			if pass, e := summarize(root, false, io.Discard); e != nil || !pass {
				t.Fatal(pass, e)
			}
			meta.Receipts["recreated"] = reconcile(nil)
			databaseEvidence(t, root, meta)
			if pass, e := summarize(root, false, io.Discard); e != nil || pass {
				t.Fatal(pass, e)
			}
			meta.Receipts = nil
			databaseEvidence(t, root, meta)
			if _, e := summarize(root, false, io.Discard); e == nil || !strings.Contains(e.Error(), "missing database verification") {
				t.Fatal(e)
			}
			meta.Events = json.RawMessage(`{"stream":"x","upgrade":"x","deadline":"x","retry":"x","upgraded":"x","redeploy":"x","verified":"x"}`)
			databaseEvidence(t, root, meta)
			if _, e := summarize(root, false, io.Discard); e == nil || !strings.Contains(e.Error(), "incomplete stream recovery") {
				t.Fatal(e)
			}
			meta.Plan = "normal:4:1:0:0"
			fixtureEvidence(t, root, meta, []string{"shop-v1", "shop-v1", "shop-v1", "shop-v1"}, nil)
			if _, e := summarize(root, false, io.Discard); e == nil || !strings.Contains(e.Error(), "unexpected drain workload") {
				t.Fatal(e)
			}
		})
	}
}

// TestMalformedEvidenceFails returns useful errors for truncated or structurally incomplete data.
func TestMalformedEvidenceFails(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "samples.jsonl")
	for _, text := range []string{
		"{", `{"phase":"warm"}`,
		`{"phase":"warm","stream":"shop","second":0,"offered":1,"post":0,"http2":0,"retries":0,"counts":"bad","us":[]}`,
	} {
		if e := write(path, text+"\n"); e != nil {
			t.Fatal(e)
		}
		if _, e := readSamples(path); e == nil {
			t.Fatal("malformed samples accepted")
		}
	}
	if _, e := eventNames(json.RawMessage(`[]`)); e == nil {
		t.Fatal("non-object events accepted")
	}
	if _, e := eventNames(json.RawMessage(`{"upgrade":`)); e == nil {
		t.Fatal("truncated events accepted")
	}
	audit := reconcile(nil)
	audit.Expected = 1800
	audit.Received = 1800
	audit.Missing = nil
	audit.Unexpected = []string{}
	if verified(map[string]receiptRecord{"deployed": audit, "recreated": audit}) {
		t.Fatal("null missing IDs accepted")
	}
}
